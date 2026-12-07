import 'dart:async';
import 'package:flutter/material.dart';
import 'package:pinput/pinput.dart';
import 'package:provider/provider.dart';
import 'package:sms_autofill/sms_autofill.dart';
import '../providers/auth_provider.dart';

class OtpVerificationScreen extends StatefulWidget {
  final String? title;
  final String? subtitle;
  final Future<bool> Function(String code, bool trustDevice)? onVerify;

  const OtpVerificationScreen({
    super.key,
    this.title,
    this.subtitle,
    this.onVerify,
  });

  @override
  State<OtpVerificationScreen> createState() => _OtpVerificationScreenState();
}

class _OtpVerificationScreenState extends State<OtpVerificationScreen>
    with CodeAutoFill {
  final TextEditingController _pinController = TextEditingController();
  final FocusNode _focusNode = FocusNode();
  bool _trustDevice = true;
  int _secondsRemaining = 30;
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    listenForCode();
    _startTimer();
  }

  void _startTimer() {
    _timer?.cancel();
    _secondsRemaining = 30;
    _timer = Timer.periodic(const Duration(seconds: 1), (timer) {
      if (_secondsRemaining > 0) {
        setState(() => _secondsRemaining--);
      } else {
        timer.cancel();
      }
    });
  }

  @override
  void codeUpdated() {
    // Auto-detected from incoming SMS via TextSMS
    if (code != null && code!.isNotEmpty) {
      final clean = RegExp(r'\d{6}').stringMatch(code!) ?? code!;
      _pinController.text = clean;
      _handleVerification(clean);
    }
  }

  @override
  void dispose() {
    cancel();
    unregisterListener();
    _timer?.cancel();
    _pinController.dispose();
    _focusNode.dispose();
    super.dispose();
  }

  Future<void> _handleVerification(String pin) async {
    if (pin.length != 6) return;
    final auth = Provider.of<AuthProvider>(context, listen: false);

    bool success = false;
    if (widget.onVerify != null) {
      success = await widget.onVerify!(pin, _trustDevice);
    } else {
      success = await auth.verifyMfa(pin, trustDevice: _trustDevice);
    }

    if (!mounted) return;
    if (success) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('Device verified and trusted successfully!'),
          backgroundColor: Colors.green,
        ),
      );
    } else if (auth.errorMessage != null) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(auth.errorMessage!),
          backgroundColor: Colors.redAccent,
        ),
      );
      _pinController.clear();
    }
  }

  @override
  Widget build(BuildContext context) {
    final auth = Provider.of<AuthProvider>(context);
    final maskedPhone = auth.maskedPhone ?? 'your phone or email';
    final isEmail = maskedPhone.contains('@');

    final defaultPinTheme = PinTheme(
      width: 50,
      height: 58,
      textStyle: const TextStyle(
        fontSize: 22,
        fontWeight: FontWeight.bold,
        color: Colors.white,
      ),
      decoration: BoxDecoration(
        color: const Color(0xFF20382E),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: const Color(0xFF385B4C)),
      ),
    );

    final focusedPinTheme = defaultPinTheme.copyWith(
      decoration: BoxDecoration(
        color: const Color(0xFF20382E),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: const Color(0xFF6BC3A4), width: 2),
        boxShadow: [
          BoxShadow(
            color: const Color(0xFF6BC3A4).withValues(alpha: 0.25),
            blurRadius: 10,
            spreadRadius: 1,
          ),
        ],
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
          onPressed: () => auth.logout(),
        ),
      ),
      body: SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.center,
            children: [
              const SizedBox(height: 20),
              Container(
                width: 72,
                height: 72,
                decoration: BoxDecoration(
                  color: const Color(0xFF6BC3A4).withValues(alpha: 0.1),
                  shape: BoxShape.circle,
                  border: Border.all(
                    color: const Color(0xFF6BC3A4).withValues(alpha: 0.3),
                  ),
                ),
                child: Icon(
                  isEmail ? Icons.mark_email_read_outlined : Icons.security,
                  color: const Color(0xFF6BC3A4),
                  size: 36,
                ),
              ),
              const SizedBox(height: 24),
              Text(
                widget.title ?? 'Security Verification',
                style: const TextStyle(
                  fontSize: 24,
                  fontWeight: FontWeight.bold,
                  color: Colors.white,
                ),
              ),
              const SizedBox(height: 10),
              Text(
                widget.subtitle ??
                    (isEmail
                        ? 'A sign-in verification code was sent to your email at $maskedPhone.'
                        : 'A new device was detected. We sent a 6-digit verification code to $maskedPhone via TextSMS.'),
                textAlign: TextAlign.center,
                style: const TextStyle(
                  fontSize: 14,
                  color: Colors.white70,
                  height: 1.4,
                ),
              ),
              const SizedBox(height: 12),
              Container(
                padding: const EdgeInsets.symmetric(
                  horizontal: 12,
                  vertical: 6,
                ),
                decoration: BoxDecoration(
                  color: const Color(0xFF6BC3A4).withValues(alpha: 0.12),
                  borderRadius: BorderRadius.circular(20),
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(
                      isEmail ? Icons.email_outlined : Icons.auto_awesome,
                      color: const Color(0xFF6BC3A4),
                      size: 14,
                    ),
                    const SizedBox(width: 6),
                    Text(
                      isEmail
                          ? 'Email Delivery (SMS Fallback)'
                          : 'TextSMS Auto-Detection Enabled',
                      style: const TextStyle(
                        fontSize: 12,
                        color: Color(0xFF6BC3A4),
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ],
                ),
              ),
              const SizedBox(height: 36),
              Pinput(
                length: 6,
                controller: _pinController,
                focusNode: _focusNode,
                autofocus: true,
                defaultPinTheme: defaultPinTheme,
                focusedPinTheme: focusedPinTheme,
                onCompleted: (pin) => _handleVerification(pin),
              ),
              const SizedBox(height: 24),
              Row(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Checkbox(
                    value: _trustDevice,
                    activeColor: const Color(0xFF6BC3A4),
                    checkColor: Colors.black,
                    onChanged: (val) {
                      setState(() => _trustDevice = val ?? true);
                    },
                  ),
                  const Text(
                    'Trust this device for future logins',
                    style: TextStyle(color: Colors.white70, fontSize: 13),
                  ),
                ],
              ),
              const SizedBox(height: 24),
              ElevatedButton(
                onPressed: auth.isLoading
                    ? null
                    : () => _handleVerification(_pinController.text),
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
                        'Verify & Proceed',
                        style: TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.bold,
                        ),
                      ),
              ),
              const SizedBox(height: 24),
              Row(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Text(
                    _secondsRemaining > 0
                        ? 'Resend code in ${_secondsRemaining}s'
                        : 'Did not receive the code?',
                    style: const TextStyle(color: Colors.white60, fontSize: 13),
                  ),
                  if (_secondsRemaining == 0) ...[
                    const SizedBox(width: 8),
                    TextButton(
                      onPressed: () async {
                        _startTimer();
                        final auth = Provider.of<AuthProvider>(
                          context,
                          listen: false,
                        );
                        final ok = await auth.resendMfa();
                        if (context.mounted) {
                          ScaffoldMessenger.of(context).showSnackBar(
                            SnackBar(
                              content: Text(
                                ok
                                    ? 'A fresh verification code has been sent.'
                                    : (auth.errorMessage ??
                                          'Failed to resend code.'),
                              ),
                            ),
                          );
                        }
                      },
                      child: const Text(
                        'Resend code',
                        style: TextStyle(
                          color: Color(0xFF6BC3A4),
                          fontWeight: FontWeight.bold,
                        ),
                      ),
                    ),
                  ],
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}
