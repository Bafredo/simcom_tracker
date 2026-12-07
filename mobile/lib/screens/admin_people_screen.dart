import 'dart:convert';
import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import '../providers/auth_provider.dart';
import '../services/api_client.dart';

class AdminPeopleScreen extends StatefulWidget {
  const AdminPeopleScreen({super.key});
  @override
  State<AdminPeopleScreen> createState() => _AdminPeopleScreenState();
}

class _AdminPeopleScreenState extends State<AdminPeopleScreen> {
  List<Map<String, dynamic>> _users = [];
  bool _loading = false;
  String? _error;
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _load());
  }

  Future<dynamic> _request(
    String method,
    String path, [
    Map<String, dynamic>? body,
  ]) => ApiClient.instance.sendRequest(
    method,
    path,
    context.read<AuthProvider>().token!,
    body,
  );
  Future<void> _load() async {
    if (!mounted) return;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final data = await _request('GET', '/users');
      if (mounted) {
        setState(
          () => _users = List<Map<String, dynamic>>.from(
            (data as List).map((e) => Map<String, dynamic>.from(e)),
          ),
        );
      }
    } catch (_) {
      if (mounted) {
        setState(
          () => _error =
              'Unable to load people. Check your connection and try again.',
        );
      }
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _edit([
    Map<String, dynamic>? user,
    bool passwordOnly = false,
  ]) async {
    final changed = await showDialog<bool>(
      context: context,
      builder: (_) => _PersonDialog(user: user, passwordOnly: passwordOnly),
    );
    if (changed == true && mounted) _load();
  }

  Future<void> _action(Map<String, dynamic> user, bool deleting) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (dialog) => AlertDialog(
        title: Text(deleting ? 'Delete this account?' : 'Revoke all sessions?'),
        content: Text(
          deleting
              ? '${user['fullName']} will lose access and their devices will return to inventory.'
              : '${user['fullName']} will need to sign in again on every device.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dialog, false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(dialog, true),
            child: Text(deleting ? 'Delete account' : 'Revoke sessions'),
          ),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    try {
      await _request(
        deleting ? 'DELETE' : 'POST',
        '/admin/users/${user['id']}${deleting ? '' : '/sessions/revoke'}',
      );
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text(deleting ? 'Account deleted.' : 'Sessions revoked.'),
          ),
        );
        _load();
      }
    } catch (_) {
      if (mounted) {
        setState(
          () => _error =
              'Unable to complete this operation. Please refresh and try again.',
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final auth = context.watch<AuthProvider>();
    return Scaffold(
      appBar: AppBar(
        title: const Text('People & access'),
        actions: [
          IconButton(
            tooltip: 'Refresh people',
            onPressed: _loading ? null : _load,
            icon: const Icon(Icons.refresh),
          ),
        ],
      ),
      floatingActionButton: auth.isAdmin
          ? FloatingActionButton.extended(
              onPressed: () => _edit(),
              icon: const Icon(Icons.person_add_outlined),
              label: const Text('Add person'),
            )
          : null,
      body: !auth.isAdmin
          ? const Center(child: Text('Administrator access is required.'))
          : RefreshIndicator(
              onRefresh: _load,
              child: ListView(
                padding: const EdgeInsets.fromLTRB(20, 16, 20, 100),
                children: [
                  if (_loading) const LinearProgressIndicator(),
                  if (_error != null)
                    Padding(
                      padding: const EdgeInsets.all(16),
                      child: Text(
                        _error!,
                        style: TextStyle(
                          color: Theme.of(context).colorScheme.error,
                        ),
                      ),
                    ),
                  if (!_loading && _users.isEmpty)
                    const Padding(
                      padding: EdgeInsets.all(24),
                      child: Text('No accounts to display.'),
                    ),
                  for (final user in _users)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 12),
                      child: Card(
                        child: Padding(
                          padding: const EdgeInsets.all(16),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                user['fullName'],
                                style: Theme.of(context).textTheme.titleMedium,
                              ),
                              const SizedBox(height: 6),
                              Text(user['email']),
                              Text(
                                '${user['role']}${user['id'] == auth.userId ? ' · Your account' : ''}',
                              ),
                              Wrap(
                                spacing: 12,
                                children: [
                                  TextButton(
                                    onPressed: () => _edit(user),
                                    child: const Text('Edit account'),
                                  ),
                                  TextButton(
                                    onPressed: () => _edit(user, true),
                                    child: const Text('Reset password'),
                                  ),
                                  if (user['id'] != auth.userId) ...[
                                    TextButton(
                                      onPressed: () => _action(user, false),
                                      child: const Text('Revoke sessions'),
                                    ),
                                    TextButton(
                                      onPressed: () => _action(user, true),
                                      child: const Text('Delete account'),
                                    ),
                                  ],
                                ],
                              ),
                            ],
                          ),
                        ),
                      ),
                    ),
                ],
              ),
            ),
    );
  }
}

class _PersonDialog extends StatefulWidget {
  final Map<String, dynamic>? user;
  final bool passwordOnly;
  const _PersonDialog({this.user, this.passwordOnly = false});
  @override
  State<_PersonDialog> createState() => _PersonDialogState();
}

class _PersonDialogState extends State<_PersonDialog> {
  final _form = GlobalKey<FormState>();
  late final name = TextEditingController(text: widget.user?['fullName'] ?? '');
  late final email = TextEditingController(text: widget.user?['email'] ?? '');
  late final phone = TextEditingController(
    text: widget.user?['phoneNumber'] ?? '',
  );
  final password = TextEditingController();
  late String role = widget.user?['role'] ?? 'user';
  bool busy = false;
  String? error;
  @override
  void dispose() {
    name.dispose();
    email.dispose();
    phone.dispose();
    password.dispose();
    super.dispose();
  }

  Future<void> _save() async {
    if (!_form.currentState!.validate()) return;
    final auth = context.read<AuthProvider>();
    setState(() {
      busy = true;
      error = null;
    });
    try {
      final id = widget.user?['id'];
      final path = widget.passwordOnly
          ? '/admin/users/$id/password'
          : id == null
          ? '/admin/users'
          : '/admin/users/$id';
      await ApiClient.instance.sendRequest(
        widget.passwordOnly || id == null ? 'POST' : 'PUT',
        path,
        auth.token!,
        widget.passwordOnly
            ? {'password': password.text}
            : {
                'fullName': name.text.trim(),
                'email': email.text.trim(),
                'phoneNumber': phone.text.trim(),
                'role': role,
                if (id == null) 'password': password.text,
              },
      );
      if (mounted) Navigator.pop(context, true);
    } catch (e) {
      if (mounted) {
        setState(() => error = e.toString().replaceFirst('Exception: ', ''));
      }
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  @override
  Widget build(BuildContext context) => PopScope(
    canPop: !busy,
    child: AlertDialog(
      title: Text(
        widget.passwordOnly
            ? 'Reset password'
            : widget.user == null
            ? 'Add person'
            : 'Edit account',
      ),
      content: SingleChildScrollView(
        child: Form(
          key: _form,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              if (!widget.passwordOnly) ...[
                TextFormField(
                  controller: name,
                  maxLength: 100,
                  decoration: const InputDecoration(labelText: 'Full name'),
                  validator: (v) =>
                      v?.trim().isNotEmpty == true ? null : 'Enter a name.',
                ),
                const SizedBox(height: 12),
                TextFormField(
                  controller: email,
                  keyboardType: TextInputType.emailAddress,
                  decoration: const InputDecoration(labelText: 'Email address'),
                  validator: (v) =>
                      v != null &&
                          RegExp(
                            r'^[^\s@]+@[^\s@]+\.[^\s@]+$',
                          ).hasMatch(v.trim())
                      ? null
                      : 'Enter a valid email address.',
                ),
                const SizedBox(height: 12),
                TextFormField(
                  controller: phone,
                  keyboardType: TextInputType.phone,
                  decoration: const InputDecoration(
                    labelText: 'Recovery phone (optional)',
                  ),
                ),
                const SizedBox(height: 12),
                DropdownButtonFormField<String>(
                  initialValue: role,
                  decoration: const InputDecoration(labelText: 'Account role'),
                  items: const [
                    DropdownMenuItem(
                      value: 'user',
                      child: Text('Personal account'),
                    ),
                    DropdownMenuItem(
                      value: 'admin',
                      child: Text('Administrator'),
                    ),
                  ],
                  onChanged: (v) => role = v ?? 'user',
                ),
              ],
              if (widget.passwordOnly || widget.user == null) ...[
                const SizedBox(height: 12),
                TextFormField(
                  controller: password,
                  obscureText: true,
                  decoration: const InputDecoration(labelText: 'New password'),
                  validator: (v) =>
                      v != null &&
                          utf8.encode(v).length >= 10 &&
                          utf8.encode(v).length <= 72
                      ? null
                      : 'Use a password of 10–72 bytes.',
                ),
              ],
              if (widget.passwordOnly)
                const Padding(
                  padding: EdgeInsets.only(top: 12),
                  child: Text(
                    'This invalidates outstanding verification codes and signs the person out on all devices.',
                  ),
                ),
              if (error != null)
                Padding(
                  padding: const EdgeInsets.only(top: 12),
                  child: Text(
                    error!,
                    style: TextStyle(
                      color: Theme.of(context).colorScheme.error,
                    ),
                  ),
                ),
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: busy ? null : () => Navigator.pop(context, false),
          child: const Text('Cancel'),
        ),
        FilledButton(
          onPressed: busy ? null : _save,
          child: Text(busy ? 'Saving…' : 'Save'),
        ),
      ],
    ),
  );
}
