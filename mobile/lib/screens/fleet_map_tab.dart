import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:latlong2/latlong.dart';
import 'package:provider/provider.dart';
import '../config/api_config.dart';
import '../providers/tracking_provider.dart';
import '../theme/glass_theme.dart';
import '../models/device.dart';
import 'history_replay_screen.dart';

enum FleetMapLayer { satellite, darkMatter, voyager, osm }

class FleetMapTab extends StatefulWidget {
  final Function(int tabIndex, TrackerDevice? device) onFocusDevice;

  const FleetMapTab({super.key, required this.onFocusDevice});

  @override
  State<FleetMapTab> createState() => _FleetMapTabState();
}

class _FleetMapTabState extends State<FleetMapTab> {
  final MapController _mapController = MapController();
  FleetMapLayer _mapLayer = FleetMapLayer.satellite;
  bool _tileFailed = false;
  int _tileGeneration = 0;

  @override
  void dispose() {
    _mapController.dispose();
    super.dispose();
  }

  void _onTileError() {
    if (_tileFailed) return;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted && !_tileFailed) setState(() => _tileFailed = true);
    });
  }

  void _showDevicePicker(TrackingProvider tracking) {
    showModalBottomSheet(
      context: context,
      backgroundColor: Colors.transparent,
      isScrollControlled: true,
      builder: (ctx) => SafeArea(
        child: ConstrainedBox(
          constraints: BoxConstraints(
            maxHeight: MediaQuery.of(ctx).size.height * 0.65,
          ),
          child: GlassContainer(
            borderRadius: 24,
            padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 20),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    const Icon(Icons.devices_outlined, size: 20),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Text(
                        'Devices (${tracking.devices.length})',
                        style: TextStyle(
                          color: GlassTheme.textColor(ctx),
                          fontSize: 16,
                          fontWeight: FontWeight.bold,
                        ),
                      ),
                    ),
                    IconButton(
                      tooltip: 'Close device list',
                      icon: const Icon(Icons.close),
                      onPressed: () => Navigator.pop(ctx),
                    ),
                  ],
                ),
                const Divider(),
                if (tracking.devices.isEmpty)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 24),
                    child: Center(
                      child: Text(
                        'No devices connected yet.',
                        style: TextStyle(color: GlassTheme.subtitleColor(ctx)),
                      ),
                    ),
                  )
                else
                  Flexible(
                    child: ListView.separated(
                      shrinkWrap: true,
                      itemCount: tracking.devices.length,
                      separatorBuilder: (_, _) => const Divider(height: 1),
                      itemBuilder: (c, idx) {
                        final dev = tracking.devices[idx];
                        final isSelected = dev.id == tracking.selectedDevice?.id;
                        return ListTile(
                          contentPadding: EdgeInsets.zero,
                          leading: Icon(
                            Icons.laptop_mac,
                            color: dev.isOnline
                                ? GlassTheme.statusGreen(ctx)
                                : GlassTheme.subtitleColor(ctx),
                          ),
                          title: Text(
                            dev.name,
                            style: TextStyle(
                              color: GlassTheme.textColor(ctx),
                              fontWeight: isSelected
                                  ? FontWeight.bold
                                  : FontWeight.w500,
                            ),
                          ),
                          subtitle: Text(
                            dev.hasLocation
                                ? '${dev.connectionStatus} • ${dev.lastSeenDisplay} • ${dev.boundUserDisplay}'
                                : 'Awaiting GPS fix • ${dev.boundUserDisplay}',
                            style: TextStyle(
                              color: GlassTheme.subtitleColor(ctx),
                              fontSize: 12,
                            ),
                          ),
                          trailing: isSelected
                              ? Icon(
                                  Icons.check_circle,
                                  color: GlassTheme.primaryAccent(ctx),
                                )
                              : null,
                          onTap: () {
                            tracking.selectDevice(dev);
                            Navigator.pop(ctx);
                            if (dev.hasLocation) {
                              _mapController.move(
                                LatLng(dev.latitude, dev.longitude),
                                14.5,
                              );
                            } else {
                              widget.onFocusDevice(2, dev);
                            }
                          },
                        );
                      },
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  void _showLayerPicker() {
    showModalBottomSheet(
      context: context,
      backgroundColor: Colors.transparent,
      builder: (ctx) => GlassContainer(
        borderRadius: 24,
        padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                const Icon(Icons.layers_outlined, size: 20),
                const SizedBox(width: 10),
                Text(
                  'Select Map Layer',
                  style: TextStyle(
                    color: GlassTheme.textColor(ctx),
                    fontSize: 16,
                    fontWeight: FontWeight.bold,
                  ),
                ),
              ],
            ),
            const SizedBox(height: 16),
            _layerOption(
              ctx,
              FleetMapLayer.satellite,
              'Esri World Imagery (Satellite)',
              'Default aerial view with boundary & road labels',
              Icons.satellite_alt_outlined,
            ),
            _layerOption(
              ctx,
              FleetMapLayer.darkMatter,
              'CARTO Dark Matter',
              'High-contrast dark vector basemap with API key',
              Icons.dark_mode_outlined,
            ),
            _layerOption(
              ctx,
              FleetMapLayer.voyager,
              'CARTO Voyager (Street)',
              'Detailed street map with building outlines',
              Icons.map_outlined,
            ),
            _layerOption(
              ctx,
              FleetMapLayer.osm,
              'Standard OpenStreetMap',
              'Community-sourced base tile layer fallback',
              Icons.public,
            ),
          ],
        ),
      ),
    );
  }

  Widget _layerOption(
    BuildContext ctx,
    FleetMapLayer layer,
    String title,
    String desc,
    IconData icon,
  ) {
    final isSelected = _mapLayer == layer;
    return ListTile(
      contentPadding: EdgeInsets.zero,
      leading: Container(
        width: 38,
        height: 38,
        decoration: BoxDecoration(
          color: isSelected
              ? GlassTheme.textColor(ctx).withAlpha(30)
              : Colors.transparent,
          borderRadius: BorderRadius.circular(8),
        ),
        child: Icon(
          icon,
          color: isSelected
              ? const Color(0xFF0284C7)
              : GlassTheme.subtitleColor(ctx),
        ),
      ),
      title: Text(
        title,
        style: TextStyle(
          color: GlassTheme.textColor(ctx),
          fontWeight: isSelected ? FontWeight.bold : FontWeight.w500,
          fontSize: 14,
        ),
      ),
      subtitle: Text(
        desc,
        style: TextStyle(
          color: GlassTheme.subtitleColor(ctx),
          fontSize: 11,
        ),
      ),
      trailing: isSelected
          ? const Icon(Icons.check_circle, color: Color(0xFF0284C7), size: 20)
          : null,
      onTap: () {
        setState(() {
          _mapLayer = layer;
          _tileGeneration++;
          _tileFailed = false;
        });
        Navigator.pop(ctx);
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    final tracking = Provider.of<TrackingProvider>(context);
    final selectedDev = tracking.selectedDevice;

    return Stack(
      children: [
        // Map View with Layer Switching
        RepaintBoundary(
          child: FlutterMap(
            mapController: _mapController,
            options: MapOptions(
              initialCenter: selectedDev?.hasLocation == true
                  ? LatLng(selectedDev!.latitude, selectedDev.longitude)
                  : const LatLng(-1.286389, 36.817223),
              initialZoom: 13.0,
            ),
            children: [
              if (_mapLayer == FleetMapLayer.satellite) ...[
                TileLayer(
                  key: ValueKey('sat_img_$_tileGeneration'),
                  errorTileCallback: (_, error, stackTrace) => _onTileError(),
                  urlTemplate:
                      'https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}',
                  userAgentPackageName: 'io.simcomtrack.app',
                ),
                TileLayer(
                  key: ValueKey('sat_lbl_$_tileGeneration'),
                  urlTemplate:
                      'https://server.arcgisonline.com/ArcGIS/rest/services/Reference/World_Boundaries_and_Places/MapServer/tile/{z}/{y}/{x}',
                  userAgentPackageName: 'io.simcomtrack.app',
                ),
              ] else if (_mapLayer == FleetMapLayer.darkMatter) ...[
                TileLayer(
                  key: ValueKey('carto_dark_$_tileGeneration'),
                  errorTileCallback: (_, error, stackTrace) => _onTileError(),
                  urlTemplate:
                      'https://basemaps.cartocdn.com/rastertiles/dark_all/{z}/{x}/{y}.png?key=${ApiConfig.cartoApiKey}',
                  userAgentPackageName: 'io.simcomtrack.app',
                ),
              ] else if (_mapLayer == FleetMapLayer.voyager) ...[
                TileLayer(
                  key: ValueKey('carto_voyager_$_tileGeneration'),
                  errorTileCallback: (_, error, stackTrace) => _onTileError(),
                  urlTemplate:
                      'https://basemaps.cartocdn.com/rastertiles/voyager/{z}/{x}/{y}.png?key=${ApiConfig.cartoApiKey}',
                  userAgentPackageName: 'io.simcomtrack.app',
                ),
              ] else ...[
                TileLayer(
                  key: ValueKey('osm_$_tileGeneration'),
                  errorTileCallback: (_, error, stackTrace) => _onTileError(),
                  urlTemplate: 'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
                  userAgentPackageName: 'io.simcomtrack.app',
                ),
              ],
              MarkerLayer(
                markers: tracking.devices.where((d) => d.hasLocation).map((d) {
                  final isSelected = d.id == selectedDev?.id;
                  return Marker(
                    point: LatLng(d.latitude, d.longitude),
                    width: isSelected ? 56 : 44,
                    height: isSelected ? 56 : 44,
                    child: GestureDetector(
                      onTap: () {
                        tracking.selectDevice(d);
                        _mapController.move(
                          LatLng(d.latitude, d.longitude),
                          14.5,
                        );
                      },
                      child: Container(
                        decoration: BoxDecoration(
                          color: isSelected
                              ? GlassTheme.textColor(context)
                              : GlassTheme.cardBg(context),
                          shape: BoxShape.circle,
                          border: Border.all(
                            color: isSelected
                                ? (GlassTheme.isDark(context)
                                      ? Colors.black
                                      : Colors.white)
                                : (d.isBound
                                      ? GlassTheme.statusGreen(context)
                                      : GlassTheme.statusAmber(context)),
                            width: isSelected ? 3 : 2,
                          ),
                          boxShadow: [
                            BoxShadow(
                              color: GlassTheme.isDark(context)
                                  ? Colors.black45
                                  : Colors.black12,
                              blurRadius: 8,
                            ),
                          ],
                        ),
                        child: Icon(
                          Icons.laptop_mac,
                          color: isSelected
                              ? (GlassTheme.isDark(context)
                                    ? Colors.black
                                    : Colors.white)
                              : GlassTheme.textColor(context),
                          size: isSelected ? 24 : 18,
                        ),
                      ),
                    ),
                  );
                }).toList(),
              ),
            ],
          ),
        ),

        if (_tileFailed)
          Positioned(
            left: 16,
            right: 16,
            bottom: 16,
            child: Material(
              color: Theme.of(context).colorScheme.surface,
              child: ListTile(
                title: const Text(
                  'Map tiles unavailable. Device details are still available.',
                ),
                trailing: TextButton(
                  onPressed: () => setState(() {
                    _tileFailed = false;
                    _tileGeneration++;
                  }),
                  child: const Text('Retry'),
                ),
              ),
            ),
          ),
        // Floating Glass Search & Device Filter Header
        Positioned(
          top: MediaQuery.of(context).padding.top + 8,
          left: 16,
          right: 16,
          child: GlassContainer(
            borderRadius: 20,
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
            child: Row(
              children: [
                Expanded(
                  child: InkWell(
                    borderRadius: BorderRadius.circular(12),
                    onTap: () => _showDevicePicker(tracking),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(vertical: 4),
                      child: Row(
                        children: [
                          Icon(
                            Icons.laptop,
                            color: GlassTheme.subtitleColor(context),
                          ),
                          const SizedBox(width: 10),
                          Expanded(
                            child: Text(
                              selectedDev != null
                                  ? '${selectedDev.name} (${tracking.devices.length})'
                                  : 'Laptop Locations (${tracking.devices.length} Tracked)',
                              style: TextStyle(
                                color: GlassTheme.textColor(context),
                                fontSize: 13,
                                fontWeight: FontWeight.w600,
                              ),
                              overflow: TextOverflow.ellipsis,
                            ),
                          ),
                          Icon(
                            Icons.expand_more,
                            color: GlassTheme.subtitleColor(context),
                            size: 20,
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
                const SizedBox(width: 6),
                IconButton(
                  tooltip: 'Browse all devices',
                  icon: Icon(
                    Icons.list_alt,
                    color: GlassTheme.textColor(context),
                    size: 20,
                  ),
                  onPressed: () => _showDevicePicker(tracking),
                ),
                GestureDetector(
                  onTap: () {
                    if (selectedDev?.hasLocation == true) {
                      _mapController.move(
                        LatLng(selectedDev!.latitude, selectedDev.longitude),
                        14.0,
                      );
                    } else if (tracking.devices.any((d) => d.hasLocation)) {
                      final first = tracking.devices.firstWhere(
                        (d) => d.hasLocation,
                      );
                      _mapController.move(
                        LatLng(first.latitude, first.longitude),
                        12.0,
                      );
                    }
                  },
                  child: Container(
                    padding: const EdgeInsets.all(6),
                    decoration: BoxDecoration(
                      color: GlassTheme.textColor(
                        context,
                      ).withValues(alpha: 0.1),
                      shape: BoxShape.circle,
                    ),
                    child: Icon(
                      Icons.center_focus_strong,
                      color: GlassTheme.textColor(context),
                      size: 18,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),

        // Bottom Selected Laptop Preview Card (both with GPS fix and awaiting fix)
        if (selectedDev != null)
          Positioned(
            left: 16,
            right: 16,
            bottom: 24,
            child: GlassContainer(
              borderRadius: 20,
              padding: const EdgeInsets.all(16),
              child: Row(
                children: [
                  Container(
                    padding: const EdgeInsets.all(12),
                    decoration: BoxDecoration(
                      color: selectedDev.isBound
                          ? GlassTheme.statusGreenBg(context)
                          : GlassTheme.textColor(
                              context,
                            ).withValues(alpha: 0.1),
                      shape: BoxShape.circle,
                    ),
                    child: Icon(
                      Icons.laptop_chromebook,
                      color: selectedDev.isBound
                          ? GlassTheme.statusGreen(context)
                          : GlassTheme.textColor(context),
                      size: 22,
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        Row(
                          children: [
                            Container(
                              width: 8,
                              height: 8,
                              decoration: BoxDecoration(
                                color: selectedDev.isOnline
                                    ? const Color(0xFF00FFCC)
                                    : Colors.grey,
                                shape: BoxShape.circle,
                              ),
                            ),
                            const SizedBox(width: 6),
                            Expanded(
                              child: Text(
                                selectedDev.name,
                                style: TextStyle(
                                  color: GlassTheme.textColor(context),
                                  fontWeight: FontWeight.bold,
                                  fontSize: 15,
                                ),
                                overflow: TextOverflow.ellipsis,
                              ),
                            ),
                          ],
                        ),
                        if (selectedDev.laptopModel.isNotEmpty)
                          Text(
                            selectedDev.laptopModel,
                            style: TextStyle(
                              color: GlassTheme.subtitleColor(context),
                              fontSize: 11,
                            ),
                            overflow: TextOverflow.ellipsis,
                          ),
                        const SizedBox(height: 2),
                        Text(
                          selectedDev.hasLocation
                              ? '${selectedDev.connectionStatus} (${selectedDev.lastSeenDisplay}) • ${selectedDev.battery}% • ${selectedDev.liveSpeedDisplay}'
                              : 'Awaiting GPS fix • ${selectedDev.boundUserDisplay}',
                          style: TextStyle(
                            color: selectedDev.isOnline
                                ? const Color(0xFF00FFCC)
                                : GlassTheme.subtitleColor(context),
                            fontSize: 11,
                            fontWeight: FontWeight.w600,
                          ),
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                      ],
                    ),
                  ),
                  Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      IconButton(
                        icon: Icon(
                          Icons.play_circle_fill_rounded,
                          color: GlassTheme.secondaryAccent(context),
                          size: 28,
                        ),
                        tooltip: 'Replay Movement Trail',
                        onPressed: () {
                          Navigator.push(
                            context,
                            MaterialPageRoute(
                              builder: (_) =>
                                  HistoryReplayScreen(device: selectedDev),
                            ),
                          );
                        },
                      ),
                      const SizedBox(width: 4),
                      ElevatedButton(
                        onPressed: () => widget.onFocusDevice(2, selectedDev),
                        style: ElevatedButton.styleFrom(
                          backgroundColor: GlassTheme.textColor(context),
                          foregroundColor: GlassTheme.isDark(context)
                              ? Colors.black
                              : Colors.white,
                          padding: const EdgeInsets.symmetric(
                            horizontal: 12,
                            vertical: 10,
                          ),
                          shape: RoundedRectangleBorder(
                            borderRadius: BorderRadius.circular(12),
                          ),
                        ),
                        child: const Text(
                          'DETAILS',
                          style: TextStyle(
                            fontSize: 11,
                            fontWeight: FontWeight.bold,
                          ),
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
        Positioned(
          top: MediaQuery.of(context).padding.top + 78,
          right: 16,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              FloatingActionButton.small(
                heroTag: 'fleet_map_layer_toggle',
                backgroundColor: GlassTheme.cardBg(context),
                foregroundColor: GlassTheme.textColor(context),
                tooltip: 'Switch Map Layer (Satellite / CARTO)',
                onPressed: _showLayerPicker,
                child: const Icon(Icons.layers_outlined, size: 20),
              ),
              const SizedBox(height: 8),
              FloatingActionButton.small(
                heroTag: 'fleet_map_recenter',
                backgroundColor: GlassTheme.cardBg(context),
                foregroundColor: GlassTheme.textColor(context),
                tooltip: 'Recenter on Selected Device',
                onPressed: () {
                  if (selectedDev?.hasLocation == true) {
                    _mapController.move(
                      LatLng(selectedDev!.latitude, selectedDev.longitude),
                      14.5,
                    );
                  }
                },
                child: const Icon(Icons.my_location, size: 18),
              ),
            ],
          ),
        ),
      ],
    );
  }
}
