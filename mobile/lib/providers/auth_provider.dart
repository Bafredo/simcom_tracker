import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:google_sign_in/google_sign_in.dart';
import '../services/api_client.dart';
import '../config/api_config.dart';
import '../services/device_security_service.dart';

enum AuthStatus {
  restoreUnavailable,
  unauthenticated,
  activationRequired,
  mfaRequired,
  pinSetupRequired,
  authenticated,
  sessionTerminated,
}

class AuthProvider with ChangeNotifier {
  static String get baseUrl => ApiConfig.baseUrl;

  final DeviceSecurityService _securityService = DeviceSecurityService();
  final GoogleSignIn _googleSignIn = GoogleSignIn(
    serverClientId: ApiConfig.googleClientId.isEmpty
        ? null
        : ApiConfig.googleClientId,
    scopes: ['email', 'profile'],
  );

  AuthStatus _status = AuthStatus.unauthenticated;
  String? _token;
  String? _sessionId;
  String? _userId;
  String? _userEmail;
  String? _userName;
  String? _userPhone;
  String _userRole = 'user';
  bool _hasPin = false;

  bool _isLoading = false;
  String? _errorMessage;

  // Activation & MFA State
  String? _activationEmail;
  String? _preAuthToken;
  String? _maskedPhone;

  AuthStatus get status => _status;
  String? get token => _token;
  String? get sessionId => _sessionId;
  String? get userId => _userId;
  String? get userEmail => _userEmail;
  String? get userName => _userName;
  String? get userPhone => _userPhone;
  String? get activationEmail => _activationEmail;
  String get userRole => _userRole;
  bool get hasPin => _hasPin;
  bool get isAdmin => _userRole == 'admin';
  bool get isAuthenticated =>
      _status == AuthStatus.authenticated && _token != null;
  bool get isLoading => _isLoading;
  String? get errorMessage => _errorMessage;
  String? get preAuthToken => _preAuthToken;
  String? get maskedPhone => _maskedPhone;

  bool _initializing = true;
  bool get initializing => _initializing;
  final ApiClient _api;
  AuthProvider({ApiClient? apiClient, bool restoreSession = true})
    : _api = apiClient ?? ApiClient.instance {
    _api.onToken = (value) {
      _token = value;
      notifyListeners();
    };
    _api.onExpired = handleSessionTerminated;
    if (restoreSession) {
      _initAutoLogin();
    } else {
      _initializing = false;
    }
  }

  Future<void> retryRestore() async {
    _initializing = true;
    _errorMessage = null;
    notifyListeners();
    await _initAutoLogin();
  }

  Future<void> _initAutoLogin() async {
    try {
      final data = await _api.restore();
      if (data != null) await _applySuccessfulLogin(data);
    } catch (_) {
      _errorMessage = 'Unable to restore your session. Check your connection.';
      _status = AuthStatus.restoreUnavailable;
    }
    _initializing = false;
    notifyListeners();
  }

  // Standard Email/Password Login
  Future<bool> login(
    String email,
    String password, {
    bool rememberMe = true,
    bool silent = false,
  }) async {
    if (!silent) {
      _isLoading = true;
      _errorMessage = null;
      notifyListeners();
    }

    try {
      final fingerprint = await _securityService.getDeviceFingerprint();
      final deviceInfo = await _securityService.getDeviceInfo();
      final appSignature = await _securityService.getAppSignature();

      final payload = {
        'email': email,
        'password': password,
        'deviceFingerprint': fingerprint,
        'deviceName': deviceInfo['deviceName'],
        'platform': deviceInfo['platform'],
        'osVersion': deviceInfo['osVersion'],
        'appSignature': appSignature,
      };

      final response = await _api.post(
        Uri.parse('$baseUrl/auth/login'),
        headers: {'Content-Type': 'application/json'},
        body: jsonEncode(payload),
      );

      _isLoading = false;
      final data = jsonDecode(response.body);

      if (response.statusCode == 200) {
        // Check if MFA is required (new or untrusted device)
        if (data['requiresMfa'] == true) {
          _preAuthToken = data['preAuthToken'];
          _maskedPhone = data['maskedPhone'];
          _status = AuthStatus.mfaRequired;
          notifyListeners();
          return false;
        }

        // Complete Login
        await _applySuccessfulLogin(data);
        return true;
      } else if (response.statusCode == 403 &&
          (data['requiresActivation'] == true ||
              (data['error'] is String &&
                  data['error'].toString().contains('requiresActivation')))) {
        _activationEmail = email;
        _status = AuthStatus.activationRequired;
        _errorMessage =
            'Account is inactive. Please enter the verification code sent to your email.';
        notifyListeners();
        return false;
      } else {
        _errorMessage = data['message'] ?? data['error'] ?? 'Login failed';
        notifyListeners();
        return false;
      }
    } catch (e) {
      _isLoading = false;
      _errorMessage = 'Unable to connect to SIMCOMTRACK Gateway ($e)';
      notifyListeners();
      return false;
    }
  }

  // Verify SMS MFA Code
  Future<bool> verifyMfa(String otpCode, {bool trustDevice = true}) async {
    if (_preAuthToken == null) {
      _errorMessage = 'No active MFA session';
      notifyListeners();
      return false;
    }

    _isLoading = true;
    _errorMessage = null;
    notifyListeners();

    try {
      final fingerprint = await _securityService.getDeviceFingerprint();
      final deviceInfo = await _securityService.getDeviceInfo();

      final payload = {
        'preAuthToken': _preAuthToken,
        'otpCode': otpCode,
        'deviceFingerprint': fingerprint,
        'deviceName': deviceInfo['deviceName'],
        'platform': deviceInfo['platform'],
        'osVersion': deviceInfo['osVersion'],
        'trustDevice': trustDevice,
      };

      final response = await _api.post(
        Uri.parse('$baseUrl/auth/mfa/verify'),
        headers: {'Content-Type': 'application/json'},
        body: jsonEncode(payload),
      );

      _isLoading = false;
      final data = jsonDecode(response.body);

      if (response.statusCode == 200) {
        _preAuthToken = null;
        _maskedPhone = null;
        await _applySuccessfulLogin(data);
        return true;
      } else {
        _errorMessage =
            data['message'] ?? data['error'] ?? 'Verification failed';
        notifyListeners();
        return false;
      }
    } catch (e) {
      _isLoading = false;
      _errorMessage = 'MFA verification connection error: $e';
      notifyListeners();
      return false;
    }
  }

  // Resend SMS MFA Code
  Future<bool> resendMfa() async {
    if (_preAuthToken == null) {
      _errorMessage = 'No active MFA session';
      notifyListeners();
      return false;
    }

    try {
      final response = await _api.post(
        Uri.parse('$baseUrl/auth/mfa/resend'),
        headers: {'Content-Type': 'application/json'},
        body: jsonEncode({'preAuthToken': _preAuthToken}),
      );

      final data = jsonDecode(response.body);
      if (response.statusCode == 200 && data['success'] == true) {
        if (data['preAuthToken'] != null) {
          _preAuthToken = data['preAuthToken'];
        }
        if (data['maskedPhone'] != null) {
          _maskedPhone = data['maskedPhone'];
        }
        notifyListeners();
        return true;
      } else {
        _errorMessage =
            data['message'] ?? data['error'] ?? 'Failed to resend code';
        notifyListeners();
        return false;
      }
    } catch (e) {
      _errorMessage = 'Unable to resend OTP ($e)';
      notifyListeners();
      return false;
    }
  }

  // Google Sign-In
  Future<bool> loginWithGoogle({bool silent = false}) async {
    if (!silent) {
      _isLoading = true;
      _errorMessage = null;
      notifyListeners();
    }

    try {
      final account = await _googleSignIn.signIn();
      if (account == null) {
        _isLoading = false;
        notifyListeners();
        return false;
      }

      final auth = await account.authentication;
      final idToken = auth.idToken;
      if (idToken == null || idToken.isEmpty) {
        throw Exception(
          'Google did not provide an ID token. Check sign-in configuration.',
        );
      }

      final fingerprint = await _securityService.getDeviceFingerprint();
      final deviceInfo = await _securityService.getDeviceInfo();

      final payload = {
        'idToken': idToken,
        'email': account.email,
        'fullName': account.displayName ?? 'Google User',
        'deviceFingerprint': fingerprint,
        'deviceName': deviceInfo['deviceName'],
        'platform': deviceInfo['platform'],
        'osVersion': deviceInfo['osVersion'],
      };

      final response = await _api.post(
        Uri.parse('$baseUrl/auth/google'),
        headers: {'Content-Type': 'application/json'},
        body: jsonEncode(payload),
      );

      _isLoading = false;
      final data = jsonDecode(response.body);

      if (response.statusCode == 200) {
        await _applySuccessfulLogin(data);

        return true;
      } else if (response.statusCode == 403 &&
          (data['requiresActivation'] == true ||
              (data['error'] is String &&
                  data['error'].toString().contains('requiresActivation')))) {
        _activationEmail = account.email;
        _status = AuthStatus.activationRequired;
        _errorMessage =
            'Account created with Google! Please activate your account using the verification code sent to your email.';
        notifyListeners();
        return false;
      } else {
        _errorMessage =
            data['message'] ?? data['error'] ?? 'Google sign-in failed';
        notifyListeners();
        return false;
      }
    } catch (e) {
      _isLoading = false;
      _errorMessage = 'Google sign-in encountered an error ($e)';
      notifyListeners();
      return false;
    }
  }

  // Register
  Future<bool> register({
    required String email,
    required String password,
    required String fullName,
    String? phoneNumber,
    String? role,
  }) async {
    _isLoading = true;
    _errorMessage = null;
    notifyListeners();

    try {
      final response = await _api.post(
        Uri.parse('$baseUrl/auth/register'),
        headers: {'Content-Type': 'application/json'},
        body: jsonEncode({
          'email': email,
          'password': password,
          'fullName': fullName,
          'phoneNumber': phoneNumber,
          'role': role ?? 'user',
        }),
      );

      _isLoading = false;
      final data = jsonDecode(response.body);

      if (response.statusCode == 201 ||
          (response.statusCode == 200 && data['requiresActivation'] == true)) {
        _activationEmail = email;
        _status = AuthStatus.activationRequired;
        notifyListeners();
        return true;
      } else if (response.statusCode == 200) {
        await _applySuccessfulLogin(data);
        return true;
      } else {
        _errorMessage =
            data['message'] ?? data['error'] ?? 'Registration failed';
        notifyListeners();
        return false;
      }
    } catch (e) {
      _isLoading = false;
      _errorMessage = 'Registration network error: $e';
      notifyListeners();
      return false;
    }
  }

  // Activate Account
  Future<bool> activateAccount({
    required String code,
    String? email,
    String? token,
    String? password,
  }) async {
    _isLoading = true;
    _errorMessage = null;
    notifyListeners();

    try {
      final payload = {
        'code': code.trim(),
        'email': email ?? _activationEmail,
        if (token != null && token.isNotEmpty) 'token': token.trim(),
        if (password != null && password.isNotEmpty) 'password': password,
      };

      final response = await _api.post(
        Uri.parse('$baseUrl/auth/activate'),
        headers: {'Content-Type': 'application/json'},
        body: jsonEncode(payload),
      );

      _isLoading = false;
      final data = jsonDecode(response.body);

      if (response.statusCode == 200 && data['success'] == true) {
        _status = AuthStatus.unauthenticated;
        notifyListeners();
        return true;
      } else {
        _errorMessage =
            data['message'] ??
            data['error'] ??
            'Activation failed. Check your verification code.';
        notifyListeners();
        return false;
      }
    } catch (e) {
      _isLoading = false;
      _errorMessage = 'Activation network error: $e';
      notifyListeners();
      return false;
    }
  }

  // Resend Activation Email
  Future<bool> resendActivation({String? email}) async {
    final targetEmail = email ?? _activationEmail;
    if (targetEmail == null || targetEmail.isEmpty) {
      _errorMessage = 'No email address available to resend activation';
      notifyListeners();
      return false;
    }

    _isLoading = true;
    _errorMessage = null;
    notifyListeners();

    try {
      final response = await _api.post(
        Uri.parse('$baseUrl/auth/resend-activation'),
        headers: {'Content-Type': 'application/json'},
        body: jsonEncode({'email': targetEmail}),
      );

      _isLoading = false;
      final data = jsonDecode(response.body);

      if (response.statusCode == 200) {
        notifyListeners();
        return true;
      } else {
        _errorMessage =
            data['message'] ??
            data['error'] ??
            'Failed to resend activation code';
        notifyListeners();
        return false;
      }
    } catch (e) {
      _isLoading = false;
      _errorMessage = 'Unable to resend activation email ($e)';
      notifyListeners();
      return false;
    }
  }

  // Forgot Password: Request SMS OTP
  Future<Map<String, dynamic>?> requestPasswordReset(String identifier) async {
    _isLoading = true;
    _errorMessage = null;
    notifyListeners();

    try {
      final appSignature = await _securityService.getAppSignature();
      final response = await _api.post(
        Uri.parse('$baseUrl/auth/password/forgot'),
        headers: {'Content-Type': 'application/json'},
        body: jsonEncode({
          'identifier': identifier,
          'appSignature': appSignature,
        }),
      );

      _isLoading = false;
      final data = jsonDecode(response.body);

      if (response.statusCode == 200) {
        notifyListeners();
        return data;
      } else {
        _errorMessage =
            data['message'] ?? data['error'] ?? 'Password reset request failed';
        notifyListeners();
        return null;
      }
    } catch (e) {
      _isLoading = false;
      _errorMessage = 'Connection failed: $e';
      notifyListeners();
      return null;
    }
  }

  // Reset Password with OTP
  Future<bool> resetPassword({
    required String preAuthToken,
    required String otpCode,
    required String newPassword,
  }) async {
    _isLoading = true;
    _errorMessage = null;
    notifyListeners();

    try {
      final response = await _api.post(
        Uri.parse('$baseUrl/auth/password/reset'),
        headers: {'Content-Type': 'application/json'},
        body: jsonEncode({
          'preAuthToken': preAuthToken,
          'otpCode': otpCode,
          'newPassword': newPassword,
        }),
      );

      _isLoading = false;
      final data = jsonDecode(response.body);

      if (response.statusCode == 200) {
        notifyListeners();
        return true;
      } else {
        _errorMessage =
            data['message'] ?? data['error'] ?? 'Password reset failed';
        notifyListeners();
        return false;
      }
    } catch (e) {
      _isLoading = false;
      _errorMessage =
          'Unable to connect. Check your internet connection and try again.';
      notifyListeners();
      return false;
    }
  }

  // Configure App Unlock PIN
  Future<bool> setupPin(String pin) async {
    if (_token == null) return false;
    _isLoading = true;
    notifyListeners();

    try {
      final response = await _api.post(
        Uri.parse('$baseUrl/auth/pin/setup'),
        headers: {
          'Content-Type': 'application/json',
          'Authorization': 'Bearer $_token',
        },
        body: jsonEncode({'pin': pin}),
      );

      _isLoading = false;
      if (response.statusCode == 200) {
        await _securityService.saveAppPin(pin);
        _hasPin = true;
        _status = AuthStatus.authenticated;
        notifyListeners();
        return true;
      } else {
        final data = jsonDecode(response.body);
        _errorMessage = data['message'] ?? data['error'] ?? 'PIN setup failed';
        notifyListeners();
        return false;
      }
    } catch (e) {
      _isLoading = false;
      _errorMessage =
          'Unable to save your PIN. Check your connection and try again.';
      notifyListeners();
      return false;
    }
  }

  Future<void> _applySuccessfulLogin(Map<String, dynamic> data) async {
    await _api.saveSession(data);
    _token = data['token'];
    _sessionId = data['sessionId'];
    final user = data['user'];
    if (user != null) {
      _userId = user['id'];
      _userEmail = user['email'];
      _userName = user['fullName'];
      _userRole = user['role'] ?? 'user';
      _userPhone = user['phoneNumber'];
      _hasPin = user['hasPin'] ?? false;
    }

    await _securityService.setAccount(_userId!);
    // Check if this installation has an account-specific PIN
    final localPinConfigured = await _securityService.hasConfiguredPin();
    if (!localPinConfigured) {
      _status = AuthStatus.pinSetupRequired;
    } else {
      _status = AuthStatus.authenticated;
    }
    notifyListeners();
  }

  void handleSessionTerminated() {
    _status = AuthStatus.sessionTerminated;
    _token = null;
    _sessionId = null;
    _userId = null;
    _userEmail = null;
    _userName = null;
    _userRole = 'user';
    _preAuthToken = null;
    _hasPin = false;
    _errorMessage =
        'Your session expired or was revoked. Please sign in again.';
    _securityService.clearSavedCredentials();
    notifyListeners();
  }

  Future<void> logout() async {
    try {
      if (_token != null) {
        await _api.post(
          Uri.parse('$baseUrl/auth/logout'),
          headers: {'Authorization': 'Bearer $_token'},
        );
      }
    } catch (_) {}
    await _api.clear();
    await _securityService.clearAppPin();
    _userRole = 'user';
    _userPhone = null;
    _hasPin = false;
    _preAuthToken = null;
    _maskedPhone = null;

    _token = null;
    _sessionId = null;
    _userId = null;
    _userEmail = null;
    _userName = null;
    _status = AuthStatus.unauthenticated;
    await _securityService.clearSavedCredentials();
    try {
      await _googleSignIn.signOut();
    } catch (_) {}
    notifyListeners();
  }
}
