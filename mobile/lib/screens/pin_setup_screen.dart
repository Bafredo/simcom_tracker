import 'package:flutter/material.dart';
import 'package:pinput/pinput.dart';
import 'package:provider/provider.dart';
import '../providers/auth_provider.dart';
import '../services/device_security_service.dart';

class PinSetupScreen extends StatefulWidget {
  final VoidCallback? onComplete;

  const PinSetupScreen({super.key, this.onComplete});

  @override
  State<PinSetupScreen> createState() => _PinSetupScreenState();
}

class _PinSetupScreenState extends State<PinSetupScreen> {
  final TextEditingController _pinController = TextEditingController();
  final TextEditingController _confirmController = TextEditingController();
  final FocusNode _pinFocus = FocusNode();
  final FocusNode _confirmFocus = FocusNode();

  bool _isConfirming = false;
  String? _firstPin;
  String? _errorMessage;

  @override
  void dispose() {
    _pinController.dispose();
    _confirmController.dispose();
    _pinFocus.dispose();
    _confirmFocus.dispose();
    super.dispose();
  }

  Future<void> _handleFirstPinComplete(String pin) async {
    if (pin.length != 4) return;
    setState(() {
      _firstPin = pin;
      _isConfirming = true;
      _errorMessage = null;
    });
    _confirmFocus.requestFocus();
  }

  Future<void> _handleConfirmPinComplete(String confirmPin) async {
    if (confirmPin != _firstPin) {
      setState(() {
        _errorMessage = 'PINs do not match. Please try again.';
        _confirmController.clear();
      });
      return;
    }

    final auth = Provider.of<AuthProvider>(context, listen: false);
    final success = await auth.setupPin(confirmPin);

    if (success) {
      // Prompt biometric enrollment if available
      final sec = DeviceSecurityService();
      final hasBiometrics = await sec.canAuthenticateWithBiometrics();
      if (hasBiometrics && mounted) {
        final enabled = await sec.authenticateBiometrics(
          reason: 'Enable biometric unlock for quick and secure access',
        );
        if (enabled) {
          await sec.setBiometricEnabled(true);
        }
      }
      widget.onComplete?.call();

      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            content: Text('App Unlock PIN configured successfully!'),
            backgroundColor: Colors.green,
            duration: Duration(seconds: 2),
          ),
        );
      }
    } else if (auth.errorMessage != null) {
      setState(() => _errorMessage = auth.errorMessage);
    }
  }

  @override
  Widget build(BuildContext context) {
    final auth = Provider.of<AuthProvider>(context);

    final defaultTheme = PinTheme(
      width: 58,
      height: 64,
      textStyle: const TextStyle(
        fontSize: 24,
        fontWeight: FontWeight.bold,
        color: Colors.white,
      ),
      decoration: BoxDecoration(
        color: const Color(0xFF20382E),
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: const Color(0xFF385B4C)),
      ),
    );

    final focusedTheme = defaultTheme.copyWith(
      decoration: BoxDecoration(
        color: const Color(0xFF20382E),
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: const Color(0xFF6BC3A4), width: 2),
      ),
    );

    return Scaffold(
      backgroundColor: const Color(0xFF13241E),
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 24),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.center,
            children: [
              const SizedBox(height: 40),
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
                child: const Icon(
                  Icons.dialpad,
                  color: Color(0xFF6BC3A4),
                  size: 36,
                ),
              ),
              const SizedBox(height: 24),
              Text(
                _isConfirming
                    ? 'Confirm App Unlock PIN'
                    : 'Set Up App Unlock PIN',
                style: const TextStyle(
                  fontSize: 22,
                  fontWeight: FontWeight.bold,
                  color: Colors.white,
                ),
              ),
              const SizedBox(height: 10),
              Text(
                _isConfirming
                    ? 'Re-enter your 4-digit PIN to confirm.'
                    : 'Configure a 4-digit security PIN used to unlock SIMCOMTRACK whenever you open or resume the app.',
                textAlign: TextAlign.center,
                style: const TextStyle(
                  fontSize: 14,
                  color: Colors.white70,
                  height: 1.4,
                ),
              ),
              const SizedBox(height: 36),
              if (!_isConfirming)
                Pinput(
                  length: 4,
                  controller: _pinController,
                  focusNode: _pinFocus,
                  autofocus: true,
                  obscureText: true,
                  defaultPinTheme: defaultTheme,
                  focusedPinTheme: focusedTheme,
                  onCompleted: _handleFirstPinComplete,
                )
              else
                Pinput(
                  length: 4,
                  controller: _confirmController,
                  focusNode: _confirmFocus,
                  autofocus: true,
                  obscureText: true,
                  defaultPinTheme: defaultTheme,
                  focusedPinTheme: focusedTheme,
                  onCompleted: _handleConfirmPinComplete,
                ),
              if (_errorMessage != null) ...[
                const SizedBox(height: 16),
                Text(
                  _errorMessage!,
                  style: const TextStyle(color: Colors.redAccent, fontSize: 13),
                ),
              ],
              const Spacer(),
              if (_isConfirming)
                TextButton(
                  onPressed: () {
                    setState(() {
                      _isConfirming = false;
                      _confirmController.clear();
                      _pinController.clear();
                      _errorMessage = null;
                    });
                    _pinFocus.requestFocus();
                  },
                  child: const Text(
                    'Reset PIN',
                    style: TextStyle(color: Colors.white60),
                  ),
                ),
              const SizedBox(height: 12),
              ElevatedButton(
                onPressed: auth.isLoading
                    ? null
                    : () {
                        if (!_isConfirming) {
                          _handleFirstPinComplete(_pinController.text);
                        } else {
                          _handleConfirmPinComplete(_confirmController.text);
                        }
                      },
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
                    : Text(
                        _isConfirming ? 'Confirm & Activate PIN' : 'Continue',
                        style: const TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.bold,
                        ),
                      ),
              ),
              const SizedBox(height: 20),
            ],
          ),
        ),
      ),
    );
  }
}
