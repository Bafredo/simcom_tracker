import 'dart:async';
import 'package:flutter/material.dart';
import 'package:pinput/pinput.dart';
import 'package:provider/provider.dart';
import '../providers/auth_provider.dart';
import '../theme/glass_theme.dart';

class AccountActivationScreen extends StatefulWidget {
  final String? initialEmail;

  const AccountActivationScreen({super.key, this.initialEmail});

  @override
  State<AccountActivationScreen> createState() =>
      _AccountActivationScreenState();
}

class _AccountActivationScreenState extends State<AccountActivationScreen> {
  final TextEditingController _pinController = TextEditingController();
  final TextEditingController _passwordController = TextEditingController();
  final FocusNode _focusNode = FocusNode();

  bool _showPasswordInput = false;
  bool _obscurePassword = true;
  int _secondsRemaining = 30;
  Timer? _timer;
  bool _isResending = false;
  String? _statusNotice;

  @override
  void initState() {
    super.initState();
    _startCountdown();
  }

  @override
  void dispose() {
    _timer?.cancel();
    _pinController.dispose();
    _passwordController.dispose();
    _focusNode.dispose();
    super.dispose();
  }

  void _startCountdown() {
    _timer?.cancel();
    setState(() => _secondsRemaining = 30);
    _timer = Timer.periodic(const Duration(seconds: 1), (timer) {
      if (_secondsRemaining > 0) {
        if (mounted) setState(() => _secondsRemaining--);
      } else {
        timer.cancel();
      }
    });
  }

  Future<void> _handleActivation() async {
    if (context.read<AuthProvider>().isLoading) return;
    final code = _pinController.text.trim();
    if (!RegExp(r'^\d{6}$').hasMatch(code)) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(
          content: Text('Please enter the 6-digit activation code'),
        ),
      );
      return;
    }

    final auth = Provider.of<AuthProvider>(context, listen: false);
    final password = _showPasswordInput && _passwordController.text.isNotEmpty
        ? _passwordController.text
        : null;

    final success = await auth.activateAccount(
      code: code,
      email: widget.initialEmail ?? auth.activationEmail,
      password: password,
    );

    if (mounted) {
      if (success) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            backgroundColor: Color(0xFF10B981),
            content: Text(
              'Account activated successfully! You may now sign in.',
            ),
          ),
        );
        Navigator.of(context).pop(true);
      } else if (auth.errorMessage != null) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            backgroundColor: Colors.redAccent,
            content: Text(auth.errorMessage!),
          ),
        );
      }
    }
  }

  Future<void> _handleResend() async {
    if (_secondsRemaining > 0 || _isResending) return;
    setState(() {
      _isResending = true;
      _statusNotice = null;
    });

    final auth = Provider.of<AuthProvider>(context, listen: false);
    final email = widget.initialEmail ?? auth.activationEmail;
    final success = await auth.resendActivation(email: email);

    if (mounted) {
      setState(() => _isResending = false);
      if (success) {
        _startCountdown();
        setState(() {
          _statusNotice =
              'A new 6-digit activation code has been sent to your email.';
        });
      } else {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text(auth.errorMessage ?? 'Failed to resend code')),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final auth = Provider.of<AuthProvider>(context);
    final theme = Theme.of(context);
    final email =
        widget.initialEmail ?? auth.activationEmail ?? 'your email address';

    final defaultPinTheme = PinTheme(
      width: ((MediaQuery.sizeOf(context).width - 96) / 6)
          .clamp(28, 48)
          .toDouble(),
      height: 56,
      textStyle: theme.textTheme.headlineMedium?.copyWith(
        fontWeight: FontWeight.w700,
        color: GlassTheme.textColor(context),
      ),
      decoration: BoxDecoration(
        color: GlassTheme.isDark(context)
            ? const Color(0xFF1E293B)
            : const Color(0xFFF1F5F9),
        borderRadius: BorderRadius.circular(10),
        border: Border.all(
          color: GlassTheme.isDark(context)
              ? const Color(0xFF334155)
              : const Color(0xFFCBD5E1),
        ),
      ),
    );

    final focusedPinTheme = defaultPinTheme.copyWith(
      decoration: defaultPinTheme.decoration!.copyWith(
        border: Border.all(color: const Color(0xFF0284C7), width: 2),
      ),
    );

    return Scaffold(
      appBar: AppBar(
        title: const Text('Account Activation'),
        elevation: 0,
        backgroundColor: Colors.transparent,
      ),
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.symmetric(horizontal: 28, vertical: 20),
            child: Column(
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                // Security Badge Icon
                Container(
                  width: 68,
                  height: 68,
                  decoration: BoxDecoration(
                    color: const Color(0xFF0284C7).withAlpha(35),
                    shape: BoxShape.circle,
                    border: Border.all(
                      color: const Color(0xFF0284C7),
                      width: 2,
                    ),
                  ),
                  child: const Icon(
                    Icons.mark_email_read_outlined,
                    color: Color(0xFF0284C7),
                    size: 34,
                  ),
                ),
                const SizedBox(height: 24),

                Text(
                  'Verify Your Email',
                  style: theme.textTheme.headlineSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
                const SizedBox(height: 10),

                Text(
                  'We sent a 6-digit activation code to:\n$email',
                  textAlign: TextAlign.center,
                  style: TextStyle(
                    color: theme.colorScheme.outline,
                    height: 1.4,
                    fontSize: 14,
                  ),
                ),
                const SizedBox(height: 32),

                // Notice / Error
                if (_statusNotice != null)
                  Container(
                    margin: const EdgeInsets.only(bottom: 20),
                    padding: const EdgeInsets.symmetric(
                      horizontal: 14,
                      vertical: 10,
                    ),
                    decoration: BoxDecoration(
                      color: const Color(0xFF10B981).withAlpha(25),
                      borderRadius: BorderRadius.circular(8),
                      border: Border.all(
                        color: const Color(0xFF10B981).withAlpha(100),
                      ),
                    ),
                    child: Text(
                      _statusNotice!,
                      style: const TextStyle(
                        color: Color(0xFF10B981),
                        fontSize: 13,
                      ),
                      textAlign: TextAlign.center,
                    ),
                  ),

                if (auth.errorMessage != null && _statusNotice == null)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 16),
                    child: Text(
                      auth.errorMessage!,
                      style: TextStyle(
                        color: theme.colorScheme.error,
                        fontSize: 13,
                      ),
                      textAlign: TextAlign.center,
                    ),
                  ),

                // 6-Digit Code Input
                Pinput(
                  length: 6,
                  controller: _pinController,
                  focusNode: _focusNode,
                  defaultPinTheme: defaultPinTheme,
                  focusedPinTheme: focusedPinTheme,
                  autofocus: true,
                  onCompleted: (_) {
                    if (!_showPasswordInput) _handleActivation();
                  },
                ),
                const SizedBox(height: 24),

                // Optional Password Setup Toggle
                TextButton.icon(
                  onPressed: () {
                    setState(() => _showPasswordInput = !_showPasswordInput);
                  },
                  icon: Icon(
                    _showPasswordInput
                        ? Icons.keyboard_arrow_up
                        : Icons.lock_outline,
                    size: 18,
                  ),
                  label: Text(
                    _showPasswordInput
                        ? 'Hide password setup'
                        : 'Set or configure password (Optional)',
                    style: const TextStyle(fontSize: 13),
                  ),
                ),

                if (_showPasswordInput) ...[
                  const SizedBox(height: 12),
                  TextFormField(
                    controller: _passwordController,
                    obscureText: _obscurePassword,
                    decoration: InputDecoration(
                      labelText: 'Initial Password',
                      hintText: 'At least 10 characters',
                      suffixIcon: IconButton(
                        icon: Icon(
                          _obscurePassword
                              ? Icons.visibility_outlined
                              : Icons.visibility_off_outlined,
                        ),
                        onPressed: () {
                          setState(() => _obscurePassword = !_obscurePassword);
                        },
                      ),
                    ),
                  ),
                  const SizedBox(height: 6),
                  Text(
                    'Setting a password allows you to sign in with both password and Google OAuth.',
                    style: TextStyle(
                      fontSize: 11,
                      color: theme.colorScheme.outline,
                    ),
                  ),
                ],

                const SizedBox(height: 28),

                // Submit Button
                SizedBox(
                  width: double.infinity,
                  child: FilledButton(
                    style: FilledButton.styleFrom(
                      minimumSize: const Size(0, 50),
                      padding: const EdgeInsets.symmetric(
                        horizontal: 16,
                        vertical: 14,
                      ),
                    ),
                    onPressed: auth.isLoading ? null : _handleActivation,
                    child: auth.isLoading
                        ? const SizedBox(
                            width: 20,
                            height: 20,
                            child: CircularProgressIndicator(
                              strokeWidth: 2,
                              color: Colors.white,
                            ),
                          )
                        : const Text(
                            'Activate Account',
                            style: TextStyle(
                              fontWeight: FontWeight.w600,
                              fontSize: 15,
                            ),
                          ),
                  ),
                ),
                const SizedBox(height: 20),

                // Resend Code Action
                Wrap(
                  alignment: WrapAlignment.center,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    Text(
                      "Didn't receive the email? ",
                      style: TextStyle(
                        color: theme.colorScheme.outline,
                        fontSize: 13,
                      ),
                    ),
                    TextButton(
                      onPressed: (_secondsRemaining == 0 && !_isResending)
                          ? _handleResend
                          : null,
                      child: Text(
                        _secondsRemaining > 0
                            ? 'Resend in ${_secondsRemaining}s'
                            : 'Resend code',
                        style: const TextStyle(
                          fontWeight: FontWeight.w600,
                          fontSize: 13,
                        ),
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
