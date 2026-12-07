import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import '../models/device.dart';
import '../providers/auth_provider.dart';
import '../providers/tracking_provider.dart';
import 'history_replay_screen.dart';
import 'transfer_modal.dart';
import 'device_controls.dart';

class DeviceFocusTab extends StatelessWidget {
  final TrackerDevice? focusedDevice;
  final void Function(int, TrackerDevice?) onNavigate;
  const DeviceFocusTab({
    super.key,
    required this.focusedDevice,
    required this.onNavigate,
  });
  @override
  Widget build(BuildContext context) {
    final tracking = context.watch<TrackingProvider>();
    final auth = context.watch<AuthProvider>();
    final device = tracking.selectedDevice;
    final theme = Theme.of(context);
    if (device == null) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(32),
          child: Text('Connect a device to view its details.'),
        ),
      );
    }
    return ListView(
      padding: const EdgeInsets.all(24),
      children: [
        Text(
          'DEVICE DETAILS',
          style: TextStyle(
            fontSize: 10,
            letterSpacing: 1.8,
            color: theme.colorScheme.outline,
          ),
        ),
        const SizedBox(height: 20),
        Row(
          children: [
            Container(
              padding: const EdgeInsets.all(16),
              decoration: BoxDecoration(
                color: theme.colorScheme.primaryContainer,
                borderRadius: BorderRadius.circular(18),
              ),
              child: Icon(
                Icons.laptop_mac,
                size: 30,
                color: theme.colorScheme.primary,
              ),
            ),
            const SizedBox(width: 16),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(device.name, style: theme.textTheme.headlineSmall),
                  const SizedBox(height: 6),
                  Text(
                    device.laptopModel,
                    style: TextStyle(color: theme.colorScheme.outline),
                  ),
                ],
              ),
            ),
          ],
        ),
        const SizedBox(height: 28),
        Card(
          child: Column(
            children: [
              _row(
                context,
                Icons.sensors,
                'Connection',
                device.isOnline ? 'Online' : 'Offline',
              ),
              _row(
                context,
                Icons.schedule,
                'Last signal',
                device.lastSeenDisplay,
              ),
              _row(
                context,
                Icons.battery_std,
                'Battery',
                device.hasTelemetry ? '${device.battery}%' : 'Unknown',
              ),
              _row(
                context,
                Icons.signal_cellular_alt,
                'Signal',
                device.hasTelemetry ? '${device.signal} dBm' : 'Unknown',
              ),
              _row(
                context,
                Icons.location_on_outlined,
                'Last known position',
                device.hasLocation
                    ? '${device.latitude.toStringAsFixed(5)}, ${device.longitude.toStringAsFixed(5)}'
                    : 'Awaiting a GPS fix',
              ),
              _row(
                context,
                Icons.inventory_2_outlined,
                'Asset status',
                device.status.replaceAll('_', ' '),
              ),
              _row(context, Icons.qr_code, 'Identifier', device.deviceUuid),
              if (auth.isAdmin)
                _row(
                  context,
                  Icons.person_outline,
                  'Assigned to',
                  device.boundUserDisplay,
                ),
            ],
          ),
        ),
        const SizedBox(height: 24),
        DeviceControls(device: device),
        const SizedBox(height: 12),
        FilledButton.icon(
          onPressed: device.hasLocation ? () => onNavigate(1, device) : null,
          icon: const Icon(Icons.map_outlined),
          label: const Text('View on live map'),
        ),
        const SizedBox(height: 12),
        OutlinedButton.icon(
          onPressed: () => Navigator.push(
            context,
            MaterialPageRoute(
              builder: (_) => HistoryReplayScreen(device: device),
            ),
          ),
          icon: const Icon(Icons.history),
          label: const Text('Explore location history'),
        ),
        const SizedBox(height: 12),
        OutlinedButton.icon(
          icon: const Icon(Icons.edit_outlined),
          label: const Text('Edit device details'),
          onPressed: () => showDialog<void>(
            context: context,
            builder: (_) => _EditDeviceDialog(device: device),
          ),
        ),
        const SizedBox(height: 12),
        if (device.isBound)
          OutlinedButton.icon(
            onPressed: () => showModalBottomSheet<void>(
              context: context,
              isScrollControlled: true,
              builder: (_) => DeviceTransferModal(device: device),
            ),
            icon: const Icon(Icons.swap_horiz),
            label: const Text('Transfer ownership'),
          ),
        if (auth.isAdmin)
          OutlinedButton.icon(
            onPressed: () async {
              await tracking.fetchUsers(auth.token!);
              if (!context.mounted) return;
              showDialog<void>(
                context: context,
                builder: (dialog) => SimpleDialog(
                  title: const Text('Assign device'),
                  children: tracking.users
                      .map(
                        (user) => SimpleDialogOption(
                          onPressed: () async {
                            final ok = await tracking.adminAssignDevice(
                              auth.token!,
                              device.id,
                              user['id'],
                            );
                            if (!dialog.mounted) return;
                            Navigator.pop(dialog);
                            if (context.mounted) {
                              ScaffoldMessenger.of(context).showSnackBar(
                                SnackBar(
                                  content: Text(
                                    ok
                                        ? 'Device assigned.'
                                        : 'Unable to assign device.',
                                  ),
                                ),
                              );
                            }
                          },
                          child: Text(user['fullName'] ?? user['email']),
                        ),
                      )
                      .toList(),
                ),
              );
            },
            icon: const Icon(Icons.person_add_outlined),
            label: const Text('Assign to an account'),
          ),
        if (device.isBound)
          TextButton(
            onPressed: () async {
              final confirm = await showDialog<bool>(
                context: context,
                builder: (dialog) => AlertDialog(
                  title: const Text('Remove device from account?'),
                  content: const Text(
                    'This cancels pending transfers. A new pairing code is needed before the device can be claimed again.',
                  ),
                  actions: [
                    TextButton(
                      onPressed: () => Navigator.pop(dialog, false),
                      child: const Text('Keep device'),
                    ),
                    TextButton(
                      onPressed: () => Navigator.pop(dialog, true),
                      child: const Text('Remove'),
                    ),
                  ],
                ),
              );
              if (confirm != true) return;
              final ok = await tracking.unbindDevice(auth.token!, device.id);
              if (context.mounted) {
                ScaffoldMessenger.of(context).showSnackBar(
                  SnackBar(
                    content: Text(
                      ok ? 'Device removed.' : 'Unable to remove device.',
                    ),
                  ),
                );
              }
            },
            child: Text(
              'Remove from account',
              style: TextStyle(color: theme.colorScheme.error),
            ),
          ),
      ],
    );
  }

  Widget _row(
    BuildContext context,
    IconData icon,
    String title,
    String value,
  ) => ListTile(
    leading: Icon(icon, color: Theme.of(context).colorScheme.outline, size: 20),
    title: Text(title, style: const TextStyle(fontSize: 11)),
    subtitle: Text(
      value,
      style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w500),
    ),
  );
}

class _EditDeviceDialog extends StatefulWidget {
  final TrackerDevice device;
  const _EditDeviceDialog({required this.device});
  @override
  State<_EditDeviceDialog> createState() => _EditDeviceDialogState();
}

class _EditDeviceDialogState extends State<_EditDeviceDialog> {
  late final TextEditingController name = TextEditingController(
    text: widget.device.name,
  );
  late final TextEditingController model = TextEditingController(
    text: widget.device.laptopModel,
  );
  late final TextEditingController asset = TextEditingController(
    text: widget.device.assetTag,
  );
  bool busy = false;
  String? error;
  @override
  void dispose() {
    name.dispose();
    model.dispose();
    asset.dispose();
    super.dispose();
  }

  Future<void> save() async {
    if (name.text.trim().isEmpty) {
      setState(() => error = 'Enter a device name.');
      return;
    }
    final tracking = context.read<TrackingProvider>();
    final auth = context.read<AuthProvider>();
    setState(() {
      busy = true;
      error = null;
    });
    final ok = await tracking.updateDevice(
      auth.token!,
      widget.device.id,
      name: name.text.trim(),
      laptopModel: model.text.trim(),
      assetTag: asset.text.trim(),
      status: widget.device.status,
    );
    if (!mounted) return;
    if (ok) {
      Navigator.pop(context);
    } else {
      setState(() {
        busy = false;
        error = 'Unable to save device details.';
      });
    }
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: const Text('Edit device details'),
    content: SingleChildScrollView(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          TextField(
            controller: name,
            maxLength: 100,
            decoration: const InputDecoration(labelText: 'Device name'),
          ),
          const SizedBox(height: 12),
          TextField(
            controller: model,
            maxLength: 100,
            decoration: const InputDecoration(labelText: 'Laptop model'),
          ),
          const SizedBox(height: 12),
          TextField(
            controller: asset,
            maxLength: 100,
            decoration: const InputDecoration(labelText: 'Asset tag'),
          ),
          if (error != null)
            Text(
              error!,
              style: TextStyle(color: Theme.of(context).colorScheme.error),
            ),
        ],
      ),
    ),
    actions: [
      TextButton(
        onPressed: busy ? null : () => Navigator.pop(context),
        child: const Text('Cancel'),
      ),
      FilledButton(
        onPressed: busy ? null : save,
        child: Text(busy ? 'Saving…' : 'Save'),
      ),
    ],
  );
}
