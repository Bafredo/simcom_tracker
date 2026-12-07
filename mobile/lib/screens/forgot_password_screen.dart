import 'package:flutter/material.dart';
import 'package:pinput/pinput.dart';
import 'package:provider/provider.dart';
import 'package:sms_autofill/sms_autofill.dart';
import '../providers/auth_provider.dart';

class ForgotPasswordScreen extends StatefulWidget {
  const ForgotPasswordScreen({super.key});

  @override
  State<ForgotPasswordScreen> createState() => _ForgotPasswordScreenState();
}

class _ForgotPasswordScreenState extends State<ForgotPasswordScreen>
    with CodeAutoFill {
  final TextEditingController _identController = TextEditingController();
  final TextEditingController _otpController = TextEditingController();
  final TextEditingController _passwordController = TextEditingController();
  final TextEditingController _confirmPassController = TextEditingController();

  int _currentStep = 0; // 0: identifier input, 1: OTP & new password
  String? _preAuthToken;
  String? _maskedPhone;
  String? _errorMessage;
  bool _obscurePass = true;

  @override
  void initState() {
    super.initState();
    listenForCode();
  }

  @override
  void codeUpdated() {
    if (code != null && code!.isNotEmpty) {
      final clean = RegExp(r'\d{6}').stringMatch(code!) ?? code!;
      setState(() {
        _otpController.text = clean;
      });
    }
  }

  @override
  void dispose() {
    cancel();
    unregisterListener();
    _identController.dispose();
    _otpController.dispose();
    _passwordController.dispose();
    _confirmPassController.dispose();
    super.dispose();
  }

  Future<void> _requestOtp() async {
    final ident = _identController.text.trim();
    if (ident.isEmpty) {
      setState(() => _errorMessage = 'Please enter your phone number or email');
      return;
    }

    final auth = Provider.of<AuthProvider>(context, listen: false);
    final res = await auth.requestPasswordReset(ident);
    if (!mounted) return;

    if (res != null) {
      setState(() {
        _preAuthToken = res['preAuthToken'];
        _maskedPhone = res['maskedPhone'] ?? ident;
        _currentStep = 1;
        _errorMessage = null;
      });
      listenForCode();
    } else {
      setState(
        () => _errorMessage =
            auth.errorMessage ?? 'Unable to send recovery code',
      );
    }
  }

  Future<void> _submitReset() async {
    final otp = _otpController.text.trim();
    final pass = _passwordController.text.trim();
    final confirm = _confirmPassController.text.trim();

    if (otp.length != 6) {
      setState(
        () => _errorMessage = 'Please enter the 6-digit verification code',
      );
      return;
    }
    if (pass.length < 10) {
      setState(() => _errorMessage = 'Password must be at least 10 characters');
      return;
    }
    if (pass != confirm) {
      setState(() => _errorMessage = 'Passwords do not match');
      return;
    }

    final auth = Provider.of<AuthProvider>(context, listen: false);
    final success = await auth.resetPassword(
      preAuthToken: _preAuthToken!,
      otpCode: otp,
      newPassword: pass,
    );

    if (!mounted) return;
    if (success) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text(
            'Password reset successfully! Please sign in with your new password.',
          ),
          backgroundColor: Colors.green,
        ),
      );
      Navigator.pop(context);
    } else {
      setState(() => _errorMessage = auth.errorMessage ?? 'Reset failed');
    }
  }

  @override
  Widget build(BuildContext context) {
    final auth = Provider.of<AuthProvider>(context);

    final defaultPinTheme = PinTheme(
      width: 48,
      height: 54,
      textStyle: const TextStyle(
        fontSize: 20,
        fontWeight: FontWeight.bold,
        color: Colors.white,
      ),
      decoration: BoxDecoration(
        color: const Color(0xFF20382E),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(color: const Color(0xFF385B4C)),
      ),
    );

    return Scaffold(
      backgroundColor: const Color(0xFF13241E),
      appBar: AppBar(
        backgroundColor: Colors.transparent,
        elevation: 0,
        leading: IconButton(
          tooltip: 'Back to sign in',
          icon: const Icon(Icons.arrow_back, color: Colors.white),
          onPressed: () => Navigator.pop(context),
        ),
      ),
      body: SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Container(
                width: 64,
                height: 64,
                decoration: BoxDecoration(
                  color: const Color(0xFF6BC3A4).withValues(alpha: 0.1),
                  shape: BoxShape.circle,
                  border: Border.all(
                    color: const Color(0xFF6BC3A4).withValues(alpha: 0.3),
                  ),
                ),
                child: const Icon(
                  Icons.lock_reset,
                  color: Color(0xFF6BC3A4),
                  size: 32,
                ),
              ),
              const SizedBox(height: 20),
              const Text(
                'Reset Password',
                style: TextStyle(
                  fontSize: 24,
                  fontWeight: FontWeight.bold,
                  color: Colors.white,
                ),
              ),
              const SizedBox(height: 8),
              Text(
                _currentStep == 0
                    ? 'Enter your registered email address or Kenyan phone number to receive a recovery verification code.'
                    : 'Enter the 6-digit recovery code sent to $_maskedPhone and set your new password.',
                style: const TextStyle(color: Colors.white70, fontSize: 14),
              ),
              const SizedBox(height: 16),
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
                decoration: BoxDecoration(
                  color: const Color(0xFF6BC3A4).withValues(alpha: 0.12),
                  borderRadius: BorderRadius.circular(10),
                  border: Border.all(color: const Color(0xFF6BC3A4).withValues(alpha: 0.3)),
                ),
                child: const Row(
                  children: [
                    Icon(Icons.info_outline, color: Color(0xFF6BC3A4), size: 18),
                    SizedBox(width: 10),
                    Expanded(
                      child: Text(
                        'Dual-Mode Sign-In: If you registered with Google, setting a password enables email sign-in while keeping your Google login.',
                        style: TextStyle(color: Colors.white, fontSize: 12, height: 1.3),
                      ),
                    ),
                  ],
                ),
              ),
              const SizedBox(height: 24),
              if (_currentStep == 0) ...[
                TextField(
                  controller: _identController,
                  style: const TextStyle(color: Colors.white),
                  keyboardType: TextInputType.text,
                  decoration: InputDecoration(
                    labelText: 'Phone Number or Email',
                    hintText: 'user@domain.com or 07XXXXXXXX',
                    prefixIcon: const Icon(
                      Icons.account_circle_outlined,
                      color: Color(0xFF6BC3A4),
                    ),
                    filled: true,
                    fillColor: const Color(0xFF20382E),
                    border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(12),
                    ),
                  ),
                ),
                const SizedBox(height: 24),
                ElevatedButton(
                  onPressed: auth.isLoading ? null : _requestOtp,
                  style: ElevatedButton.styleFrom(
                    backgroundColor: const Color(0xFF6BC3A4),
                    foregroundColor: Colors.black,
                    minimumSize: const Size(double.infinity, 50),
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(12),
                    ),
                  ),
                  child: auth.isLoading
                      ? const SizedBox(
                          height: 20,
                          width: 20,
                          child: CircularProgressIndicator(
                            strokeWidth: 2,
                            color: Colors.black,
                          ),
                        )
                      : const Text(
                          'Send Recovery Code',
                          style: TextStyle(
                            fontSize: 16,
                            fontWeight: FontWeight.bold,
                          ),
                        ),
                ),
              ] else ...[
                const Text(
                  'Auto-detected SMS Recovery Code',
                  style: TextStyle(
                    color: Color(0xFF6BC3A4),
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: 12),
                Center(
                  child: Pinput(
                    length: 6,
                    controller: _otpController,
                    defaultPinTheme: defaultPinTheme,
                  ),
                ),
                const SizedBox(height: 24),
                TextField(
                  controller: _passwordController,
                  obscureText: _obscurePass,
                  style: const TextStyle(color: Colors.white),
                  decoration: InputDecoration(
                    labelText: 'New Password',
                    prefixIcon: const Icon(
                      Icons.lock,
                      color: Color(0xFF6BC3A4),
                    ),
                    suffixIcon: IconButton(
                      tooltip: _obscurePass ? 'Show password' : 'Hide password',
                      icon: Icon(
                        _obscurePass ? Icons.visibility_off : Icons.visibility,
                        color: Colors.white60,
                      ),
                      onPressed: () =>
                          setState(() => _obscurePass = !_obscurePass),
                    ),
                    filled: true,
                    fillColor: const Color(0xFF20382E),
                    border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(12),
                    ),
                  ),
                ),
                const SizedBox(height: 16),
                TextField(
                  controller: _confirmPassController,
                  obscureText: _obscurePass,
                  style: const TextStyle(color: Colors.white),
                  decoration: InputDecoration(
                    labelText: 'Confirm New Password',
                    prefixIcon: const Icon(
                      Icons.lock_outline,
                      color: Color(0xFF6BC3A4),
                    ),
                    suffixIcon: IconButton(
                      tooltip: _obscurePass ? 'Show password' : 'Hide password',
                      icon: Icon(
                        _obscurePass ? Icons.visibility_off : Icons.visibility,
                        color: Colors.white60,
                      ),
                      onPressed: () =>
                          setState(() => _obscurePass = !_obscurePass),
                    ),
                    filled: true,
                    fillColor: const Color(0xFF20382E),
                    border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(12),
                    ),
                  ),
                ),
                const SizedBox(height: 24),
                ElevatedButton(
                  onPressed: auth.isLoading ? null : _submitReset,
                  style: ElevatedButton.styleFrom(
                    backgroundColor: const Color(0xFF6BC3A4),
                    foregroundColor: Colors.black,
                    minimumSize: const Size(double.infinity, 50),
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(12),
                    ),
                  ),
                  child: auth.isLoading
                      ? const SizedBox(
                          height: 20,
                          width: 20,
                          child: CircularProgressIndicator(
                            strokeWidth: 2,
                            color: Colors.black,
                          ),
                        )
                      : const Text(
                          'Update Password',
                          style: TextStyle(
                            fontSize: 16,
                            fontWeight: FontWeight.bold,
                          ),
                        ),
                ),
              ],
              if (_errorMessage != null) ...[
                const SizedBox(height: 16),
                Text(
                  _errorMessage!,
                  style: const TextStyle(color: Colors.redAccent, fontSize: 13),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}
