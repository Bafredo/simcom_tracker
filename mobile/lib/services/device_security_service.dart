import 'dart:convert';
import 'dart:io';
import 'dart:math';
import 'package:crypto/crypto.dart';
import 'package:device_info_plus/device_info_plus.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:local_auth/local_auth.dart';
import 'package:sms_autofill/sms_autofill.dart';

class DeviceSecurityService {
  static final DeviceSecurityService _instance =
      DeviceSecurityService._internal();
  factory DeviceSecurityService() => _instance;
  DeviceSecurityService._internal();

  final FlutterSecureStorage _storage = const FlutterSecureStorage();
  final LocalAuthentication _localAuth = LocalAuthentication();
  final DeviceInfoPlugin _deviceInfo = DeviceInfoPlugin();

  String _account = '';
  String get _keyAppPin => 'simcomtrack_pin_$_account';
  Future<void> setAccount(String userId) async {
    _account = userId;
  }

  Future<void> saveRefreshToken(String token) =>
      _storage.write(key: 'simcomtrack_refresh', value: token);
  Future<String?> readRefreshToken() async {
    for (final key in [
      'simcomtrack_password',
      'simcomtrack_email',
      'simcomtrack_remember_me',
      'simcomtrack_app_pin',
    ]) {
      await _storage.delete(key: key);
    }
    return _storage.read(key: 'simcomtrack_refresh');
  }

  // Compute unique hardware/OS fingerprint for login device binding
  Future<String> getDeviceFingerprint() async {
    var id = await _storage.read(key: 'simcomtrack_installation');
    if (id == null) {
      id = base64Url.encode(
        List.generate(32, (_) => Random.secure().nextInt(256)),
      );
      await _storage.write(key: 'simcomtrack_installation', value: id);
    }
    return id;
  }

  Future<Map<String, String>> getDeviceInfo() async {
    try {
      if (kIsWeb) {
        final web = await _deviceInfo.webBrowserInfo;
        return {
          'deviceName': web.browserName.name,
          'platform': 'web',
          'osVersion': web.platform ?? 'browser',
        };
      }
      if (Platform.isAndroid) {
        final android = await _deviceInfo.androidInfo;
        return {
          'deviceName': '${android.brand} ${android.model}',
          'platform': 'android',
          'osVersion': 'Android ${android.version.release}',
        };
      } else if (Platform.isIOS) {
        final ios = await _deviceInfo.iosInfo;
        return {
          'deviceName': ios.name,
          'platform': 'ios',
          'osVersion': 'iOS ${ios.systemVersion}',
        };
      } else if (Platform.isLinux) {
        final linux = await _deviceInfo.linuxInfo;
        return {
          'deviceName': linux.prettyName,
          'platform': 'linux',
          'osVersion': linux.version ?? 'Linux',
        };
      }
    } catch (_) {}
    return {
      'deviceName': 'Unknown Device',
      'platform': 'mobile',
      'osVersion': '1.0',
    };
  }

  // App Signature for SMS Retriever API
  Future<String> getAppSignature() async {
    try {
      if (!kIsWeb && Platform.isAndroid) {
        final signature = await SmsAutoFill().getAppSignature;
        return signature;
      }
    } catch (e) {
      debugPrint('[Security] Unable to obtain SMS app signature: $e');
    }
    return '';
  }

  // Biometrics
  Future<bool> canAuthenticateWithBiometrics() async {
    try {
      final canCheck = await _localAuth.canCheckBiometrics;
      final isSupported = await _localAuth.isDeviceSupported();
      if (!canCheck || !isSupported) return false;
      final enrolled = await _localAuth.getAvailableBiometrics();
      return enrolled.isNotEmpty;
    } catch (e) {
      return false;
    }
  }

  Future<bool> authenticateBiometrics({
    String reason = 'Authenticate to access SIMCOMTRACK',
  }) async {
    try {
      final available = await canAuthenticateWithBiometrics();
      if (!available) return false;

      // Keep stickyAuth=false and biometricOnly=true so Android's BiometricPrompt
      // does not re-trigger in an onResume loop; cancel falls back to App PIN.
      return await _localAuth.authenticate(
        localizedReason: reason,
        options: const AuthenticationOptions(
          stickyAuth: false,
          biometricOnly: true,
        ),
      );
    } catch (e) {
      debugPrint('[Security] Biometric authentication error: $e');
      return false;
    }
  }

  Future<void> clearSavedCredentials() async {
    for (final key in [
      'simcomtrack_remember_me',
      'simcomtrack_email',
      'simcomtrack_password',
      'simcomtrack_is_google_user',
      'simcomtrack_refresh',
    ]) {
      await _storage.delete(key: key);
    }
  }

  Future<bool> biometricEnabled() async =>
      _account.isNotEmpty &&
      await _storage.read(key: '${_keyAppPin}_biometric') == 'true';
  Future<void> setBiometricEnabled(bool enabled) async {
    if (_account.isEmpty) throw StateError('An account is required');
    await _storage.write(key: '${_keyAppPin}_biometric', value: '$enabled');
  }

  Future<void> saveAppPin(String pin) async {
    if (_account.isEmpty) throw StateError('An account is required');
    final account = _account;
    final key = _keyAppPin;
    final salt = base64Url.encode(
      List.generate(32, (_) => Random.secure().nextInt(256)),
    );
    final hash = await compute(_derivePin, [pin, salt]);
    if (account != _account) throw StateError('Account changed');
    await _storage.write(key: key, value: '$salt:$hash');
    await _storage.delete(key: '${_keyAppPin}_attempts');
    await _storage.delete(key: '${_keyAppPin}_blocked');
  }

  Future<bool> hasConfiguredPin() async =>
      _account.isNotEmpty && await _storage.read(key: _keyAppPin) != null;
  bool _checkingPin = false;
  Future<bool> verifyAppPin(String pin) async {
    if (_checkingPin) return false;
    _checkingPin = true;
    try {
      return await _verifyAppPin(pin);
    } finally {
      _checkingPin = false;
    }
  }

  Future<bool> _verifyAppPin(String pin) async {
    final account = _account;
    final key = _keyAppPin;
    final blocked =
        int.tryParse(await _storage.read(key: '${key}_blocked') ?? '0') ?? 0;
    if (DateTime.now().millisecondsSinceEpoch < blocked) return false;
    final saved = await _storage.read(key: key);
    if (saved == null || !saved.contains(':')) return false;
    final parts = saved.split(':');
    final hash = await compute(_derivePin, [pin, parts[0]]);
    if (account != _account) return false;
    if (hash == parts[1]) {
      await _storage.delete(key: '${key}_attempts');
      return true;
    }
    final attempts =
        (int.tryParse(await _storage.read(key: '${key}_attempts') ?? '0') ??
            0) +
        1;
    await _storage.write(key: '${key}_attempts', value: '$attempts');
    if (attempts >= 5) {
      await _storage.write(
        key: '${key}_blocked',
        value:
            '${DateTime.now().add(const Duration(minutes: 5)).millisecondsSinceEpoch}',
      );
    }
    return false;
  }

  Future<void> clearAppPin() async {
    await _storage.delete(key: _keyAppPin);
    await _storage.delete(key: '${_keyAppPin}_biometric');
    await _storage.delete(key: '${_keyAppPin}_attempts');
    await _storage.delete(key: '${_keyAppPin}_blocked');
  }
}

// PBKDF2-HMAC-SHA256, with a random salt and OS-protected account-specific storage.
String _derivePin(List<String> input) {
  final hmac = Hmac(sha256, utf8.encode(input[0]));
  var u = hmac.convert([...utf8.encode(input[1]), 0, 0, 0, 1]).bytes;
  final out = Uint8List.fromList(u);
  for (var round = 1; round < 60000; round++) {
    u = hmac.convert(u).bytes;
    for (var i = 0; i < out.length; i++) {
      out[i] ^= u[i];
    }
  }
  return base64Url.encode(out);
}
