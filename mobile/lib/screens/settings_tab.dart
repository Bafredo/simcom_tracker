import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import '../models/device.dart';
import '../providers/auth_provider.dart';
import '../providers/tracking_provider.dart';
import '../services/api_client.dart';
import '../config/api_config.dart';
import '../services/device_security_service.dart';
import 'admin_people_screen.dart';

class SettingsTab extends StatefulWidget {
  final TrackerDevice? focusedDevice;
  const SettingsTab({super.key, this.focusedDevice});
  @override
  State<SettingsTab> createState() => _SettingsTabState();
}

class _SettingsTabState extends State<SettingsTab> {
  List<dynamic> _sessions = [];
  String? _error;
  bool _loading = false;
  bool _biometricEnabled = false;
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _load());
  }

  Future<void> _load() async {
    if (!mounted) return;
    setState(() => _loading = true);
    final token = context.read<AuthProvider>().token;
    final enabled = await DeviceSecurityService().biometricEnabled();
    if (mounted) setState(() => _biometricEnabled = enabled);
    try {
      final response = await ApiClient.instance.get(
        Uri.parse('${ApiConfig.baseUrl}/auth/sessions'),
        headers: {'Authorization': 'Bearer $token'},
      );
      if (!mounted) return;
      if (response.statusCode != 200) {
        throw Exception('Unable to load sessions');
      }
      setState(() {
        _sessions = jsonDecode(response.body);
        _error = null;
      });
    } catch (_) {
      if (mounted) {
        setState(
          () => _error = 'Unable to load sessions. Check your connection.',
        );
      }
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _claim() async {
    final code = TextEditingController();
    await showDialog<void>(
      context: context,
      builder: (dialog) => AlertDialog(
        title: const Text('Accept a transfer'),
        content: TextField(
          controller: code,
          autocorrect: false,
          decoration: const InputDecoration(
            labelText: 'Single-use transfer code',
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dialog),
            child: const Text('Cancel'),
          ),
          TextButton(
            onPressed: () async {
              final auth = context.read<AuthProvider>();
              final ok = await context.read<TrackingProvider>().claimDevice(
                auth.token!,
                code.text.trim(),
              );
              if (!dialog.mounted) return;
              Navigator.pop(dialog);
              if (mounted) {
                ScaffoldMessenger.of(context).showSnackBar(
                  SnackBar(
                    content: Text(
                      ok
                          ? 'Device connected to your account.'
                          : 'Invalid, expired, or already used transfer code.',
                    ),
                  ),
                );
              }
            },
            child: const Text('Accept'),
          ),
        ],
      ),
    );
    code.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final auth = context.watch<AuthProvider>();
    final theme = Theme.of(context);
    return ListView(
      padding: const EdgeInsets.all(24),
      children: [
        Text(
          'ACCOUNT & SECURITY',
          style: TextStyle(
            fontSize: 10,
            letterSpacing: 1.7,
            color: theme.colorScheme.outline,
          ),
        ),
        const SizedBox(height: 22),
        Text('Your account,\nprotected.', style: theme.textTheme.headlineLarge),
        const SizedBox(height: 28),
        Card(
          child: Padding(
            padding: const EdgeInsets.all(22),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                CircleAvatar(
                  radius: 26,
                  backgroundColor: theme.colorScheme.primaryContainer,
                  child: Text(
                    auth.userName?.substring(0, 1).toUpperCase() ?? '?',
                    style: theme.textTheme.titleLarge,
                  ),
                ),
                const SizedBox(height: 18),
                Text(
                  auth.userName ?? 'Account',
                  style: theme.textTheme.titleLarge,
                ),
                const SizedBox(height: 6),
                Text(
                  auth.userEmail ?? '',
                  style: TextStyle(color: theme.colorScheme.outline),
                ),
                const SizedBox(height: 18),
                Chip(
                  label: Text(
                    auth.isAdmin ? 'Administrator' : 'Personal account',
                  ),
                  avatar: const Icon(Icons.verified_user_outlined, size: 16),
                ),
                const SizedBox(height: 14),
                const Text(
                  'Web and mobile can stay connected together. Manage access by revoking a session below.',
                  style: TextStyle(fontSize: 12),
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 18),
        SwitchListTile.adaptive(
          title: const Text('Biometric unlock'),
          subtitle: const Text(
            'Use your fingerprint or face after signing in.',
          ),
          value: _biometricEnabled,
          onChanged: (enabled) async {
            final security = DeviceSecurityService();
            if (enabled) {
              if (!await security.canAuthenticateWithBiometrics()) {
                if (mounted) {
                  setState(
                    () =>
                        _error = 'Biometrics are not available on this device.',
                  );
                }
                return;
              }
              if (!await security.authenticateBiometrics(
                reason: 'Enable biometric unlock for this account',
              )) {
                return;
              }
            }
            if (!mounted) return;
            await security.setBiometricEnabled(enabled);
            if (mounted) setState(() => _biometricEnabled = enabled);
          },
        ),
        if (auth.isAdmin)
          OutlinedButton.icon(
            onPressed: () => Navigator.push(
              context,
              MaterialPageRoute(builder: (_) => const AdminPeopleScreen()),
            ),
            icon: const Icon(Icons.people_outline),
            label: const Text('Manage people & access'),
          ),
        const SizedBox(height: 18),
        OutlinedButton.icon(
          onPressed: _claim,
          icon: const Icon(Icons.swap_horiz),
          label: const Text('Accept a device transfer'),
        ),
        const SizedBox(height: 28),
        Row(
          children: [
            Text('Active sessions', style: theme.textTheme.titleMedium),
            const Spacer(),
            IconButton(
              tooltip: 'Refresh sessions',
              onPressed: _loading ? null : _load,
              icon: const Icon(Icons.refresh),
            ),
          ],
        ),
        if (_error != null)
          Text(_error!, style: TextStyle(color: theme.colorScheme.error)),
        if (_loading) const LinearProgressIndicator(),
        for (final session in _sessions)
          Card(
            child: ListTile(
              leading: const Icon(Icons.devices_outlined),
              title: Text(
                session['deviceName']?.toString().isNotEmpty == true
                    ? session['deviceName']
                    : 'Connected device',
                style: const TextStyle(fontSize: 12),
              ),
              subtitle: Text(
                session['id'] == auth.sessionId
                    ? 'This session'
                    : 'Signed in ${DateTime.tryParse(session['createdAt'] ?? '')?.toLocal().toString().split('.').first ?? ''}',
                style: const TextStyle(fontSize: 10),
              ),
              trailing: TextButton(
                onPressed: () async {
                  try {
                    final response = await ApiClient.instance.delete(
                      Uri.parse(
                        '${ApiConfig.baseUrl}/auth/sessions/${session['id']}',
                      ),
                      headers: {'Authorization': 'Bearer ${auth.token}'},
                    );
                    if (response.statusCode != 200) throw Exception();
                    if (session['id'] == auth.sessionId) {
                      await auth.logout();
                    } else {
                      await _load();
                    }
                  } catch (_) {
                    if (mounted) {
                      setState(() => _error = 'Unable to revoke this session.');
                    }
                  }
                },
                child: const Text('Revoke'),
              ),
            ),
          ),
        const SizedBox(height: 28),
        TextButton.icon(
          onPressed: () => auth.logout(),
          icon: const Icon(Icons.logout),
          label: const Text('Sign out'),
        ),
      ],
    );
  }
}
