import 'package:flutter/material.dart';
import 'package:pinput/pinput.dart';
import 'package:provider/provider.dart';
import '../providers/auth_provider.dart';
import '../services/device_security_service.dart';

class AppUnlockScreen extends StatefulWidget {
  final VoidCallback onUnlocked;
  final DeviceSecurityService? securityService;

  const AppUnlockScreen({
    super.key,
    required this.onUnlocked,
    this.securityService,
  });

  @override
  State<AppUnlockScreen> createState() => _AppUnlockScreenState();
}

class _AppUnlockScreenState extends State<AppUnlockScreen> {
  final TextEditingController _pinController = TextEditingController();
  final FocusNode _focusNode = FocusNode();
  late final DeviceSecurityService _securityService =
      widget.securityService ?? DeviceSecurityService();

  bool _isCheckingBiometrics = false;
  bool _unlocked = false;
  String? _errorMessage;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _tryBiometricUnlock();
    });
  }

  @override
  void dispose() {
    _pinController.dispose();
    _focusNode.dispose();
    super.dispose();
  }

  Future<void> _tryBiometricUnlock() async {
    if (_isCheckingBiometrics || _unlocked || !mounted) return;
    setState(() => _isCheckingBiometrics = true);
    var authenticated = false;
    try {
      if (!await _securityService.biometricEnabled()) return;
      final canCheck = await _securityService.canAuthenticateWithBiometrics();
      if (!canCheck || !mounted || _unlocked) return;

      authenticated = await _securityService.authenticateBiometrics(
        reason: 'Scan fingerprint or face to unlock SIMCOMTRACK',
      );
    } finally {
      if (mounted) {
        setState(() => _isCheckingBiometrics = false);
      }
    }
    if (!mounted || _unlocked) return;

    if (authenticated) {
      _unlocked = true;
      widget.onUnlocked();
    } else {
      _focusNode.requestFocus();
    }
  }

  Future<void> _verifyPin(String pin) async {
    if (pin.length != 4 || _unlocked) return;
    final valid = await _securityService.verifyAppPin(pin);
    if (!mounted || _unlocked) return;

    if (valid) {
      _unlocked = true;
      widget.onUnlocked();
    } else {
      setState(() {
        _errorMessage = 'Incorrect PIN. Please try again.';
        _pinController.clear();
      });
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
              const SizedBox(height: 50),
              Container(
                width: 80,
                height: 80,
                decoration: BoxDecoration(
                  color: const Color(0xFF6BC3A4).withValues(alpha: 0.1),
                  shape: BoxShape.circle,
                  border: Border.all(
                    color: const Color(0xFF6BC3A4).withValues(alpha: 0.3),
                  ),
                ),
                child: const Icon(
                  Icons.lock_outline,
                  color: Color(0xFF6BC3A4),
                  size: 40,
                ),
              ),
              const SizedBox(height: 24),
              const Text(
                'SIMCOMTRACK Locked',
                style: TextStyle(
                  fontSize: 24,
                  fontWeight: FontWeight.bold,
                  color: Colors.white,
                ),
              ),
              const SizedBox(height: 10),
              Text(
                'Enter your 4-digit App PIN or use Biometrics to resume access.',
                textAlign: TextAlign.center,
                style: TextStyle(
                  fontSize: 14,
                  color: Colors.white.withValues(alpha: 0.7),
                  height: 1.4,
                ),
              ),
              const SizedBox(height: 40),
              Pinput(
                length: 4,
                controller: _pinController,
                focusNode: _focusNode,
                autofocus: false,
                obscureText: true,
                defaultPinTheme: defaultTheme,
                focusedPinTheme: focusedTheme,
                onCompleted: _verifyPin,
              ),
              if (_errorMessage != null) ...[
                const SizedBox(height: 16),
                Text(
                  _errorMessage!,
                  style: const TextStyle(color: Colors.redAccent, fontSize: 13),
                ),
              ],
              const SizedBox(height: 30),
              IconButton(
                iconSize: 48,
                icon: const Icon(Icons.fingerprint, color: Color(0xFF6BC3A4)),
                onPressed: _isCheckingBiometrics ? null : _tryBiometricUnlock,
              ),
              const Text(
                'Tap for Biometrics',
                style: TextStyle(color: Colors.white60, fontSize: 12),
              ),
              const Spacer(),
              TextButton(
                onPressed: () {
                  auth.logout();
                },
                child: const Text(
                  'Switch Account or Sign Out',
                  style: TextStyle(color: Colors.white54, fontSize: 13),
                ),
              ),
              const SizedBox(height: 10),
            ],
          ),
        ),
      ),
    );
  }
}
