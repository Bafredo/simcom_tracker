import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import '../providers/auth_provider.dart';
import '../providers/tracking_provider.dart';
import '../theme/glass_theme.dart';
import '../models/device.dart';

class DeviceTransferModal extends StatefulWidget {
  final TrackerDevice device;

  const DeviceTransferModal({super.key, required this.device});

  @override
  State<DeviceTransferModal> createState() => _DeviceTransferModalState();
}

class _DeviceTransferModalState extends State<DeviceTransferModal> {
  String? _generatedToken;
  bool _isGenerating = false;

  void _generateToken() async {
    setState(() {
      _isGenerating = true;
    });

    final auth = Provider.of<AuthProvider>(context, listen: false);
    final tracking = Provider.of<TrackingProvider>(context, listen: false);

    final token = await tracking.generateTransferToken(
      auth.token ?? '',
      widget.device.id,
    );

    setState(() {
      _generatedToken = token;
      _isGenerating = false;
    });
  }

  void _factoryRelease() async {
    final confirm = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        backgroundColor: GlassTheme.cardBg(context),
        title: Text(
          'Factory Release Device?',
          style: TextStyle(color: GlassTheme.textColor(context)),
        ),
        content: Text(
          'This will unlock the tracker and reset its status to UNASSIGNED. Anyone with the Device ID can claim ownership.',
          style: TextStyle(color: GlassTheme.subtitleColor(context)),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: Text(
              'CANCEL',
              style: TextStyle(color: GlassTheme.subtitleColor(context)),
            ),
          ),
          ElevatedButton(
            style: ElevatedButton.styleFrom(backgroundColor: Colors.redAccent),
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text(
              'RELEASE DEVICE',
              style: TextStyle(color: Colors.white),
            ),
          ),
        ],
      ),
    );

    if (confirm == true && mounted) {
      final auth = Provider.of<AuthProvider>(context, listen: false);
      final tracking = Provider.of<TrackingProvider>(context, listen: false);

      await tracking.factoryRelease(auth.token ?? '', widget.device.id);
      if (mounted) {
        Navigator.pop(context);
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Device removed from your account.')),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(24),
      decoration: BoxDecoration(
        color: GlassTheme.isDark(context)
            ? const Color(0xFF1C1C1E)
            : Colors.white,
        borderRadius: const BorderRadius.vertical(top: Radius.circular(24)),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Expanded(
                child: Row(
                  children: [
                    Icon(
                      Icons.swap_horiz,
                      color: GlassTheme.textColor(context),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        'Transfer ${widget.device.name}',
                        style: TextStyle(
                          color: GlassTheme.textColor(context),
                          fontSize: 18,
                          fontWeight: FontWeight.bold,
                        ),
                        overflow: TextOverflow.ellipsis,
                      ),
                    ),
                  ],
                ),
              ),
              IconButton(
                tooltip: 'Close transfer',
                icon: Icon(
                  Icons.close,
                  color: GlassTheme.subtitleColor(context),
                ),
                onPressed: () => Navigator.pop(context),
              ),
            ],
          ),
          Divider(color: GlassTheme.borderColor(context)),
          const SizedBox(height: 12),

          // Security Lock Badge
          Container(
            padding: const EdgeInsets.all(12),
            decoration: BoxDecoration(
              color: GlassTheme.cardBg(context),
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: GlassTheme.borderColor(context)),
            ),
            child: Row(
              children: [
                Icon(
                  widget.device.locked ? Icons.lock : Icons.lock_open,
                  color: widget.device.locked
                      ? Colors.amber
                      : Colors.greenAccent,
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        'Ownership: ${widget.device.isBound ? "Assigned" : "Unassigned"}',
                        style: TextStyle(
                          color: GlassTheme.textColor(context),
                          fontWeight: FontWeight.bold,
                          fontSize: 13,
                        ),
                      ),
                      Text(
                        'UUID: ${widget.device.deviceUuid} • Serial: ${widget.device.serialNumber}',
                        style: TextStyle(
                          color: GlassTheme.subtitleColor(context),
                          fontSize: 11,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(height: 20),

          // Generated Token Section
          if (_generatedToken != null) ...[
            Container(
              padding: const EdgeInsets.all(16),
              decoration: BoxDecoration(
                color: GlassTheme.textColor(context).withValues(alpha: 0.1),
                borderRadius: BorderRadius.circular(12),
                border: Border.all(color: GlassTheme.textColor(context)),
              ),
              child: Column(
                children: [
                  Text(
                    '15-MINUTE TRANSFER TOKEN',
                    style: TextStyle(
                      color: GlassTheme.subtitleColor(context),
                      fontSize: 11,
                      fontWeight: FontWeight.bold,
                    ),
                  ),
                  const SizedBox(height: 8),
                  SelectableText(
                    _generatedToken!,
                    style: TextStyle(
                      color: GlassTheme.textColor(context),
                      fontSize: 16,
                      fontWeight: FontWeight.bold,
                      letterSpacing: 1.0,
                    ),
                  ),
                  const SizedBox(height: 4),
                  Text(
                    'Share this token with the new owner to claim this tracker.',
                    style: TextStyle(
                      color: GlassTheme.subtitleColor(context),
                      fontSize: 11,
                    ),
                  ),
                ],
              ),
            ),
            const SizedBox(height: 16),
          ],

          if (_generatedToken == null)
            ElevatedButton.icon(
              onPressed: _isGenerating ? null : _generateToken,
              icon: Icon(
                Icons.key,
                color: GlassTheme.isDark(context) ? Colors.black : Colors.white,
              ),
              label: Text(
                _isGenerating
                    ? 'GENERATING TOKEN...'
                    : 'GENERATE 15-MIN TRANSFER TOKEN',
              ),
              style: ElevatedButton.styleFrom(
                backgroundColor: GlassTheme.textColor(context),
                foregroundColor: GlassTheme.isDark(context)
                    ? Colors.black
                    : Colors.white,
                padding: const EdgeInsets.symmetric(vertical: 14),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(12),
                ),
              ),
            ),
          const SizedBox(height: 12),

          OutlinedButton.icon(
            onPressed: _factoryRelease,
            icon: const Icon(Icons.restart_alt, color: Colors.redAccent),
            label: const Text(
              'REMOVE FROM ACCOUNT',
              style: TextStyle(color: Colors.redAccent),
            ),
            style: OutlinedButton.styleFrom(
              side: const BorderSide(color: Colors.redAccent),
              padding: const EdgeInsets.symmetric(vertical: 14),
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(12),
              ),
            ),
          ),
          const SizedBox(height: 12),
        ],
      ),
    );
  }
}
