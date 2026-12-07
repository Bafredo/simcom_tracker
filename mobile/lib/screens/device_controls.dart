import 'dart:async';
import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import '../models/device.dart';
import '../providers/auth_provider.dart';
import '../providers/tracking_provider.dart';

class DeviceControls extends StatefulWidget {
  final TrackerDevice device;
  const DeviceControls({super.key, required this.device});
  @override
  State<DeviceControls> createState() => _DeviceControlsState();
}

class _DeviceControlsState extends State<DeviceControls> {
  Timer? _poll;
  bool _busy = false;
  @override
  void initState() {
    super.initState();
    _poll = Timer.periodic(const Duration(seconds: 4), (_) {
      if (!mounted || widget.device.latestCommand?.pending != true) return;
      final auth = context.read<AuthProvider>();
      if (auth.token != null) {
        context.read<TrackingProvider>().refreshDeviceCommands(
          auth.token!,
          widget.device,
        );
      }
    });
  }

  @override
  void dispose() {
    _poll?.cancel();
    super.dispose();
  }

  Future<void> _request() async {
    final locked = !widget.device.locked;
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (dialog) => AlertDialog(
        title: Text('Request ${locked ? 'lock' : 'unlock'}?'),
        content: const Text(
          'The device must receive and confirm this request. Its state will only change here after confirmation.',
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(dialog, false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(dialog, true),
            child: const Text('Send request'),
          ),
        ],
      ),
    );
    if (confirmed != true || !mounted) return;
    final auth = context.read<AuthProvider>();
    final tracking = context.read<TrackingProvider>();
    setState(() => _busy = true);
    final error = await tracking.requestLock(
      auth.token!,
      widget.device,
      locked,
    );
    if (!mounted) return;
    setState(() => _busy = false);
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(
          error ?? 'Request queued. Waiting for device confirmation.',
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final d = widget.device;
    if (!d.lockSupported) {
      return const Text(
        'Remote controls are not available for this tracker.',
        style: TextStyle(fontSize: 12),
      );
    }
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(
              d.latestCommand?.status != 'SUCCEEDED'
                  ? 'No hardware state confirmed in the latest request'
                  : d.locked
                  ? 'Device confirmed locked'
                  : 'Device confirmed unlocked',
            ),
            if (d.latestCommand != null)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 12),
                child: Text(d.latestCommand!.description),
              ),
            OutlinedButton.icon(
              onPressed: _busy || d.latestCommand?.pending == true
                  ? null
                  : _request,
              icon: Icon(d.locked ? Icons.lock_open : Icons.lock_outline),
              label: Text('Request ${d.locked ? 'unlock' : 'lock'}'),
            ),
          ],
        ),
      ),
    );
  }
}
