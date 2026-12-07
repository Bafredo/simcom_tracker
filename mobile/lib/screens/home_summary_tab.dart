import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import '../models/device.dart';
import '../providers/auth_provider.dart';
import '../providers/tracking_provider.dart';

class HomeSummaryTab extends StatefulWidget {
  final void Function(int, TrackerDevice?) onNavigate;
  const HomeSummaryTab({super.key, required this.onNavigate});

  @override
  State<HomeSummaryTab> createState() => _HomeSummaryTabState();
}

class _HomeSummaryTabState extends State<HomeSummaryTab> {
  String _filter = 'all';
  String _query = '';
  final TextEditingController _searchController = TextEditingController();

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  Future<void> _connect(BuildContext context) async {
    final auth = context.read<AuthProvider>();
    final tracking = context.read<TrackingProvider>();
    final identifier = TextEditingController();
    final code = TextEditingController();
    final name = TextEditingController();
    bool busy = false;
    String? error;
    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      builder: (sheet) => StatefulBuilder(
        builder: (sheet, setState) => Padding(
          padding: EdgeInsets.fromLTRB(
            24,
            24,
            24,
            24 + MediaQuery.of(sheet).viewInsets.bottom,
          ),
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  auth.isAdmin ? 'Enroll a tracker' : 'Connect your device',
                  style: Theme.of(sheet).textTheme.headlineSmall,
                ),
                const SizedBox(height: 8),
                Text(
                  auth.isAdmin
                      ? 'Provision hardware, then share its separate pairing code.'
                      : 'Use the identifier and one-time pairing code supplied with your tracker.',
                  style: Theme.of(sheet).textTheme.bodyMedium,
                ),
                const SizedBox(height: 24),
                TextField(
                  controller: identifier,
                  decoration: const InputDecoration(
                    labelText: 'Device identifier / IMEI',
                  ),
                ),
                const SizedBox(height: 16),
                if (auth.isAdmin)
                  TextField(
                    controller: name,
                    decoration: const InputDecoration(labelText: 'Device name'),
                  )
                else
                  TextField(
                    controller: code,
                    decoration: const InputDecoration(
                      labelText: 'One-time pairing code',
                    ),
                    autocorrect: false,
                  ),
                if (error != null)
                  Padding(
                    padding: const EdgeInsets.only(top: 14),
                    child: Text(
                      error!,
                      style: TextStyle(
                        color: Theme.of(sheet).colorScheme.error,
                      ),
                    ),
                  ),
                const SizedBox(height: 24),
                SizedBox(
                  width: double.infinity,
                  child: FilledButton.icon(
                    icon: const Icon(Icons.add_link),
                    label: Text(
                      busy
                          ? 'Connecting…'
                          : auth.isAdmin
                          ? 'Enroll tracker'
                          : 'Connect device',
                    ),
                    onPressed: busy
                        ? null
                        : () async {
                            if (identifier.text.trim().isEmpty ||
                                (auth.isAdmin
                                    ? name.text.trim().isEmpty
                                    : code.text.trim().isEmpty)) {
                              setState(() => error = 'Complete all fields.');
                              return;
                            }
                            setState(() {
                              busy = true;
                              error = null;
                            });
                            final result = auth.isAdmin
                                ? await tracking.enrollDevice(
                                    auth.token!,
                                    deviceUuid: identifier.text.trim(),
                                    name: name.text.trim(),
                                  )
                                : await tracking.bindEnrolledDevice(
                                    auth.token!,
                                    identifier: identifier.text.trim(),
                                    secret: code.text.trim(),
                                  );
                            if (!sheet.mounted) return;
                            if (result['success'] == true) {
                              Navigator.pop(sheet);
                              if (auth.isAdmin && context.mounted) {
                                showDialog<void>(
                                  context: context,
                                  builder: (dialog) => AlertDialog(
                                    title: const Text(
                                      'Save connection details',
                                    ),
                                    content: SelectableText(
                                      'Hardware key:\n${result['secret']}\n\nPairing code:\n${result['pairingCode']}',
                                    ),
                                    actions: [
                                      TextButton(
                                        onPressed: () => Navigator.pop(dialog),
                                        child: const Text('Done'),
                                      ),
                                    ],
                                  ),
                                );
                              }
                            } else {
                              setState(() {
                                busy = false;
                                error =
                                    result['error']?.toString() ??
                                    'Unable to connect device.';
                              });
                            }
                          },
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
    identifier.dispose();
    code.dispose();
    name.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final auth = context.watch<AuthProvider>();
    final tracking = context.watch<TrackingProvider>();
    final devices = tracking.devices;
    final filteredDevices = devices.where((d) {
      if (_filter == 'online' && !d.isOnline) return false;
      if (_filter == 'unassigned' && d.isBound) return false;
      final q = _query.trim().toLowerCase();
      if (q.isEmpty) return true;
      return d.name.toLowerCase().contains(q) ||
          d.deviceUuid.toLowerCase().contains(q) ||
          d.assetTag.toLowerCase().contains(q) ||
          d.laptopModel.toLowerCase().contains(q) ||
          d.boundUserDisplay.toLowerCase().contains(q);
    }).toList();
    final scheme = Theme.of(context).colorScheme;
    return RefreshIndicator(
      onRefresh: () =>
          tracking.fetchDevices(auth.token!, isAdmin: auth.isAdmin),
      child: ListView(
        padding: const EdgeInsets.fromLTRB(22, 22, 22, 32),
        children: [
          Row(
            children: [
              Container(
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: scheme.primaryContainer,
                  borderRadius: BorderRadius.circular(12),
                ),
                child: Icon(Icons.layers_outlined, color: scheme.primary),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Text(
                  'simcomtrack',
                  style: Theme.of(context).textTheme.titleLarge,
                ),
              ),
              Icon(
                tracking.isConnectedWS ? Icons.wifi : Icons.wifi_off,
                size: 19,
                color: tracking.isConnectedWS ? scheme.primary : scheme.outline,
              ),
            ],
          ),
          const SizedBox(height: 34),
          Text(
            auth.isAdmin ? 'FLEET WORKSPACE' : 'YOUR CONNECTED WORLD',
            style: TextStyle(
              fontSize: 10,
              fontWeight: FontWeight.w700,
              letterSpacing: 1.7,
              color: scheme.outline,
            ),
          ),
          const SizedBox(height: 10),
          Text(
            'Hello, ${auth.userName?.split(' ').first ?? 'there'}.',
            style: Theme.of(
              context,
            ).textTheme.headlineLarge?.copyWith(fontWeight: FontWeight.w600),
          ),
          const SizedBox(height: 9),
          Text(
            auth.isAdmin
                ? 'One clear view of your fleet and its people.'
                : 'Everything you care about, a little closer.',
            style: TextStyle(color: scheme.outline),
          ),
          const SizedBox(height: 26),
          Row(
            children: [
              Expanded(
                child: _Stat(
                  label: auth.isAdmin ? 'Total inventory' : 'Your devices',
                  value: '${devices.length}',
                  icon: Icons.laptop_mac,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: _Stat(
                  label: 'Online now',
                  value: '${devices.where((d) => d.isOnline).length}',
                  icon: Icons.sensors,
                ),
              ),
            ],
          ),
          const SizedBox(height: 24),
          FilledButton.icon(
            onPressed: () => _connect(context),
            icon: const Icon(Icons.add),
            label: Text(auth.isAdmin ? 'Enroll a device' : 'Connect a device'),
          ),
          const SizedBox(height: 28),
          if (tracking.error != null)
            Card(
              color: scheme.errorContainer,
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Row(
                  children: [
                    Icon(
                      Icons.cloud_off_outlined,
                      color: scheme.onErrorContainer,
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Text(
                        tracking.error!,
                        style: TextStyle(color: scheme.onErrorContainer),
                      ),
                    ),
                    TextButton.icon(
                      onPressed: () => tracking.fetchDevices(
                        auth.token!,
                        isAdmin: auth.isAdmin,
                      ),
                      icon: const Icon(Icons.refresh, size: 18),
                      label: const Text('Retry'),
                    ),
                  ],
                ),
              ),
            ),
          Row(
            children: [
              Expanded(
                child: Text(
                  auth.isAdmin ? 'Device inventory' : 'Your devices',
                  style: Theme.of(context).textTheme.titleMedium,
                ),
              ),
              TextButton(
                onPressed: () => widget.onNavigate(1, null),
                child: const Text('Open map ↗'),
              ),
            ],
          ),
          if (devices.length > 1 || auth.isAdmin) ...[
            const SizedBox(height: 10),
            TextField(
              controller: _searchController,
              onChanged: (v) => setState(() => _query = v),
              decoration: InputDecoration(
                hintText: auth.isAdmin
                    ? 'Search device, tag, or owner…'
                    : 'Search device or tag…',
                prefixIcon: const Icon(Icons.search, size: 20),
                suffixIcon: _query.isNotEmpty
                    ? IconButton(
                        tooltip: 'Clear search',
                        icon: const Icon(Icons.clear, size: 18),
                        onPressed: () {
                          _searchController.clear();
                          setState(() => _query = '');
                        },
                      )
                    : null,
                isDense: true,
              ),
            ),
            const SizedBox(height: 10),
            Wrap(
              spacing: 8,
              runSpacing: 6,
              children: [
                FilterChip(
                  label: Text('All (${devices.length})'),
                  selected: _filter == 'all',
                  onSelected: (_) => setState(() => _filter = 'all'),
                ),
                FilterChip(
                  label: Text(
                    'Online (${devices.where((d) => d.isOnline).length})',
                  ),
                  selected: _filter == 'online',
                  onSelected: (_) => setState(() => _filter = 'online'),
                ),
                if (auth.isAdmin)
                  FilterChip(
                    label: Text(
                      'Unassigned (${devices.where((d) => !d.isBound).length})',
                    ),
                    selected: _filter == 'unassigned',
                    onSelected: (_) => setState(() => _filter = 'unassigned'),
                  ),
              ],
            ),
          ],
          const SizedBox(height: 10),
          if (devices.isEmpty)
            Card(
              child: Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: 26,
                  vertical: 38,
                ),
                child: Column(
                  children: [
                    Icon(
                      Icons.add_location_alt_outlined,
                      size: 40,
                      color: scheme.primary,
                    ),
                    const SizedBox(height: 16),
                    Text(
                      'Your first connection starts here',
                      style: Theme.of(context).textTheme.titleMedium,
                      textAlign: TextAlign.center,
                    ),
                    const SizedBox(height: 10),
                    Text(
                      'Connect a tracker to see its location, check its signal, and explore its journey.',
                      textAlign: TextAlign.center,
                      style: TextStyle(color: scheme.outline),
                    ),
                  ],
                ),
              ),
            )
          else if (filteredDevices.isEmpty)
            Card(
              child: Padding(
                padding: const EdgeInsets.all(24),
                child: Column(
                  children: [
                    Text(
                      'No matching devices',
                      style: Theme.of(context).textTheme.titleMedium,
                      textAlign: TextAlign.center,
                    ),
                    const SizedBox(height: 8),
                    TextButton(
                      onPressed: () {
                        _searchController.clear();
                        setState(() {
                          _filter = 'all';
                          _query = '';
                        });
                      },
                      child: const Text('Clear filters'),
                    ),
                  ],
                ),
              ),
            ),
          for (final device in filteredDevices)
            Padding(
              padding: const EdgeInsets.only(bottom: 12),
              child: Card(
                child: InkWell(
                  borderRadius: BorderRadius.circular(18),
                  onTap: () {
                    tracking.selectDevice(device);
                    widget.onNavigate(2, device);
                  },
                  child: Padding(
                    padding: const EdgeInsets.all(18),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Row(
                          children: [
                            Container(
                              padding: const EdgeInsets.all(11),
                              decoration: BoxDecoration(
                                color: scheme.primaryContainer,
                                borderRadius: BorderRadius.circular(12),
                              ),
                              child: Icon(
                                Icons.laptop_mac,
                                color: scheme.primary,
                              ),
                            ),
                            const SizedBox(width: 14),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(
                                    device.name,
                                    style: Theme.of(
                                      context,
                                    ).textTheme.titleMedium,
                                  ),
                                  const SizedBox(height: 4),
                                  Text(
                                    device.laptopModel.isEmpty
                                        ? device.deviceUuid
                                        : device.laptopModel,
                                    style: TextStyle(
                                      fontSize: 11,
                                      color: scheme.outline,
                                    ),
                                  ),
                                ],
                              ),
                            ),
                            Container(
                              padding: const EdgeInsets.symmetric(
                                horizontal: 8,
                                vertical: 5,
                              ),
                              decoration: BoxDecoration(
                                color: device.isOnline
                                    ? scheme.primaryContainer
                                    : scheme.surfaceContainerHighest,
                                borderRadius: BorderRadius.circular(6),
                              ),
                              child: Text(
                                device.isOnline ? 'Online' : 'Offline',
                                style: TextStyle(
                                  fontSize: 10,
                                  color: device.isOnline
                                      ? scheme.primary
                                      : scheme.outline,
                                ),
                              ),
                            ),
                          ],
                        ),
                        const SizedBox(height: 20),
                        Row(
                          children: [
                            Icon(
                              Icons.battery_std,
                              size: 16,
                              color: scheme.outline,
                            ),
                            const SizedBox(width: 6),
                            Text(
                              device.hasTelemetry ? '${device.battery}%' : '—',
                              style: const TextStyle(fontSize: 12),
                            ),
                            const SizedBox(width: 22),
                            Icon(
                              Icons.signal_cellular_alt,
                              size: 16,
                              color: scheme.outline,
                            ),
                            const SizedBox(width: 6),
                            Text(
                              device.hasTelemetry
                                  ? '${device.signal} dBm'
                                  : '—',
                              style: const TextStyle(fontSize: 12),
                            ),
                            const Spacer(),
                            const Icon(Icons.arrow_outward, size: 18),
                          ],
                        ),
                        const SizedBox(height: 14),
                        if (auth.isAdmin || device.status != 'ACTIVE') ...[
                          Wrap(
                            spacing: 6,
                            runSpacing: 6,
                            children: [
                              if (auth.isAdmin)
                                Container(
                                  padding: const EdgeInsets.symmetric(
                                    horizontal: 8,
                                    vertical: 4,
                                  ),
                                  decoration: BoxDecoration(
                                    color: device.isBound
                                        ? scheme.secondaryContainer
                                        : scheme.tertiaryContainer,
                                    borderRadius: BorderRadius.circular(6),
                                  ),
                                  child: Text(
                                    device.isBound
                                        ? device.boundUserDisplay
                                        : 'Unassigned',
                                    style: TextStyle(
                                      fontSize: 10,
                                      fontWeight: FontWeight.w600,
                                      color: device.isBound
                                          ? scheme.onSecondaryContainer
                                          : scheme.onTertiaryContainer,
                                    ),
                                  ),
                                ),
                              if (device.status != 'ACTIVE' &&
                                  device.status.isNotEmpty)
                                Container(
                                  padding: const EdgeInsets.symmetric(
                                    horizontal: 8,
                                    vertical: 4,
                                  ),
                                  decoration: BoxDecoration(
                                    color: device.status == 'LOST_STOLEN'
                                        ? scheme.errorContainer
                                        : scheme.surfaceContainerHighest,
                                    borderRadius: BorderRadius.circular(6),
                                  ),
                                  child: Text(
                                    device.status.replaceAll('_', ' '),
                                    style: TextStyle(
                                      fontSize: 10,
                                      fontWeight: FontWeight.w600,
                                      color: device.status == 'LOST_STOLEN'
                                          ? scheme.onErrorContainer
                                          : scheme.outline,
                                    ),
                                  ),
                                ),
                            ],
                          ),
                          const SizedBox(height: 10),
                        ],
                        Text(
                          device.hasLocation
                              ? 'Last signal · ${device.lastSeenDisplay}'
                              : '${device.lastSeenDisplay} · Awaiting GPS fix',
                          style: TextStyle(fontSize: 10, color: scheme.outline),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
            ),
          const SizedBox(height: 20),
          Wrap(
            alignment: WrapAlignment.center,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              Icon(
                Icons.verified_user_outlined,
                size: 14,
                color: scheme.outline,
              ),
              const SizedBox(width: 6),
              Text(
                'Your location is private to your account.',
                style: TextStyle(fontSize: 10, color: scheme.outline),
              ),
            ],
          ),
        ],
      ),
    );
  }
}

class _Stat extends StatelessWidget {
  final String label, value;
  final IconData icon;
  const _Stat({required this.label, required this.value, required this.icon});
  @override
  Widget build(BuildContext context) => Card(
    child: Padding(
      padding: const EdgeInsets.all(18),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                icon,
                size: 19,
                color: Theme.of(context).colorScheme.primary,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  label,
                  textAlign: TextAlign.end,
                  style: TextStyle(
                    fontSize: 12,
                    color: Theme.of(context).colorScheme.outline,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 14),
          Text(
            value.padLeft(2, '0'),
            style: Theme.of(context).textTheme.headlineLarge,
          ),
        ],
      ),
    ),
  );
}
