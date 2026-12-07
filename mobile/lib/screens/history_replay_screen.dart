import 'dart:async';
import 'package:flutter/material.dart';
import 'package:flutter_map/flutter_map.dart';
import 'package:latlong2/latlong.dart';
import 'package:intl/intl.dart';
import 'package:provider/provider.dart';
import '../config/api_config.dart';
import '../models/device.dart';
import '../models/location.dart';
import '../providers/auth_provider.dart';
import '../providers/tracking_provider.dart';
import '../theme/glass_theme.dart';
import 'fleet_map_tab.dart';

class HistoryReplayScreen extends StatefulWidget {
  final TrackerDevice device;

  const HistoryReplayScreen({super.key, required this.device});

  @override
  State<HistoryReplayScreen> createState() => _HistoryReplayScreenState();
}

class _HistoryReplayScreenState extends State<HistoryReplayScreen>
    with SingleTickerProviderStateMixin {
  final MapController _mapController = MapController();
  List<LocationFix> _fixes = [];
  bool _isLoading = true;
  int _currentIndex = 0;
  bool _isPlaying = false;
  Timer? _playbackTimer;
  int _days = 1;
  DateTimeRange? _customRange;
  double _playbackSpeed = 1.0; // 0.5x, 1x, 2x, 5x, 10x, 20x
  bool _loopPlayback = true;
  FleetMapLayer _mapLayer = FleetMapLayer.satellite;
  static const List<double> _speedOptions = [0.5, 1.0, 2.0, 5.0, 10.0, 20.0];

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
        });
        Navigator.pop(ctx);
      },
    );
  }

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _loadHistory();
    });
  }

  @override
  void dispose() {
    _playbackTimer?.cancel();
    super.dispose();
  }

  Future<void> _loadHistory({bool append = false}) async {
    _pause();
    setState(() => _isLoading = true);

    final auth = Provider.of<AuthProvider>(context, listen: false);
    final tracking = Provider.of<TrackingProvider>(context, listen: false);

    final DateTime fromTime;
    final DateTime toTime;
    if (_customRange != null) {
      fromTime = DateTime(
        _customRange!.start.year,
        _customRange!.start.month,
        _customRange!.start.day,
      );
      toTime = DateTime(
        _customRange!.end.year,
        _customRange!.end.month,
        _customRange!.end.day,
        23,
        59,
        59,
      );
    } else {
      toTime = DateTime.now();
      fromTime = toTime.subtract(Duration(days: _days));
    }

    await tracking.fetchHistory(
      auth.token ?? '',
      widget.device.id,
      from: fromTime,
      to: toTime,
      append: append,
    );

    if (mounted) {
      final history = tracking.historyFixes;
      // Sort chronologically ascending for realistic replay
      history.sort((a, b) => a.timestamp.compareTo(b.timestamp));

      setState(() {
        _fixes = history;
        _isLoading = false;
        _currentIndex = _fixes.isNotEmpty ? _fixes.length - 1 : 0;
      });

      if (_fixes.isNotEmpty) {
        _fitBounds();
      }
    }
  }

  void _fitBounds() {
    if (_fixes.isEmpty) return;
    if (_fixes.length == 1) {
      _mapController.move(
        LatLng(_fixes.first.latitude, _fixes.first.longitude),
        14.5,
      );
      return;
    }

    double minLat = _fixes.first.latitude;
    double maxLat = _fixes.first.latitude;
    double minLng = _fixes.first.longitude;
    double maxLng = _fixes.first.longitude;

    for (final f in _fixes) {
      if (f.latitude < minLat) minLat = f.latitude;
      if (f.latitude > maxLat) maxLat = f.latitude;
      if (f.longitude < minLng) minLng = f.longitude;
      if (f.longitude > maxLng) maxLng = f.longitude;
    }

    final bounds = LatLngBounds(LatLng(minLat, minLng), LatLng(maxLat, maxLng));
    _mapController.fitCamera(
      CameraFit.bounds(
        bounds: bounds,
        padding: const EdgeInsets.fromLTRB(40, 100, 40, 220),
      ),
    );
  }

  void _play() {
    if (_fixes.isEmpty) return;
    if (_currentIndex >= _fixes.length - 1) {
      _currentIndex = 0;
    }
    setState(() => _isPlaying = true);

    final intervalMs = (600 / _playbackSpeed).round().clamp(35, 2000);
    _playbackTimer?.cancel();
    _playbackTimer = Timer.periodic(Duration(milliseconds: intervalMs), (
      timer,
    ) {
      if (_currentIndex < _fixes.length - 1) {
        setState(() {
          _currentIndex++;
        });
        final current = _fixes[_currentIndex];
        _mapController.move(
          LatLng(current.latitude, current.longitude),
          _mapController.camera.zoom,
        );
      } else if (_loopPlayback && _fixes.length > 1) {
        setState(() {
          _currentIndex = 0;
        });
        final current = _fixes.first;
        _mapController.move(
          LatLng(current.latitude, current.longitude),
          _mapController.camera.zoom,
        );
      } else {
        _pause();
      }
    });
  }

  void _pause() {
    _playbackTimer?.cancel();
    setState(() => _isPlaying = false);
  }

  void _togglePlayPause() {
    if (_isPlaying) {
      _pause();
    } else {
      _play();
    }
  }

  void _seekTo(int index) {
    if (index >= 0 && index < _fixes.length) {
      setState(() => _currentIndex = index);
      final current = _fixes[_currentIndex];
      _mapController.move(
        LatLng(current.latitude, current.longitude),
        _mapController.camera.zoom,
      );
    }
  }

  void _changeSpeed() {
    final idx = _speedOptions.indexOf(_playbackSpeed);
    final next = _speedOptions[(idx + 1) % _speedOptions.length];
    setState(() => _playbackSpeed = next);
    if (_isPlaying) {
      _play(); // re-arm timer with new speed
    }
  }

  String _formatSpeedLabel(double speed) =>
      speed == speed.roundToDouble() ? '${speed.toInt()}x' : '${speed}x';

  Future<void> _pickCustomRange() async {
    final now = DateTime.now();
    final picked = await showDateRangePicker(
      context: context,
      firstDate: now.subtract(const Duration(days: 365)),
      lastDate: now,
      initialDateRange: _customRange ??
          DateTimeRange(
            start: now.subtract(Duration(days: _days)),
            end: now,
          ),
    );
    if (picked != null && mounted) {
      setState(() => _customRange = picked);
      _loadHistory();
    }
  }

  void _showPointsSheet() {
    final timeFmt = DateFormat('yyyy-MM-dd HH:mm:ss');
    showModalBottomSheet(
      context: context,
      backgroundColor: GlassTheme.cardBg(context),
      shape: const RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
      ),
      builder: (ctx) => Container(
        padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Text(
                  'Movement Timeline (${_fixes.length} Fixes)',
                  style: TextStyle(
                    color: GlassTheme.textColor(context),
                    fontWeight: FontWeight.bold,
                    fontSize: 16,
                  ),
                ),
                IconButton(
                  tooltip: 'Close fixes table',
                  icon: const Icon(Icons.close),
                  color: GlassTheme.subtitleColor(context),
                  onPressed: () => Navigator.pop(ctx),
                ),
              ],
            ),
            const Divider(),
            Expanded(
              child: ListView.separated(
                itemCount: _fixes.length,
                separatorBuilder: (_, _) => const Divider(height: 1),
                itemBuilder: (c, idx) {
                  final fix = _fixes[idx];
                  final isCurrent = idx == _currentIndex;

                  return ListTile(
                    dense: true,
                    contentPadding: EdgeInsets.zero,
                    leading: CircleAvatar(
                      radius: 14,
                      backgroundColor: isCurrent
                          ? GlassTheme.primaryAccent(context)
                          : GlassTheme.textColor(
                              context,
                            ).withValues(alpha: 0.1),
                      child: Text(
                        '${idx + 1}',
                        style: TextStyle(
                          color: isCurrent
                              ? Colors.white
                              : GlassTheme.textColor(context),
                          fontSize: 10,
                          fontWeight: FontWeight.bold,
                        ),
                      ),
                    ),
                    title: Text(
                      timeFmt.format(fix.timestamp),
                      style: TextStyle(
                        color: isCurrent
                            ? GlassTheme.secondaryAccent(context)
                            : GlassTheme.textColor(context),
                        fontWeight: isCurrent
                            ? FontWeight.bold
                            : FontWeight.normal,
                        fontSize: 13,
                      ),
                    ),
                    subtitle: Text(
                      '${fix.latitude.toStringAsFixed(5)}, ${fix.longitude.toStringAsFixed(5)} • ${fix.speed.toStringAsFixed(1)} km/h • Bat: ${fix.battery}%',
                      style: TextStyle(
                        color: GlassTheme.subtitleColor(context),
                        fontSize: 11,
                      ),
                    ),
                    trailing: isCurrent
                        ? Icon(
                            Icons.location_on,
                            color: GlassTheme.secondaryAccent(context),
                            size: 18,
                          )
                        : null,
                    onTap: () {
                      Navigator.pop(ctx);
                      _seekTo(idx);
                    },
                  );
                },
              ),
            ),
          ],
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final tracking = context.watch<TrackingProvider>();
    final currentFix = _fixes.isNotEmpty ? _fixes[_currentIndex] : null;
    final timeFmt = DateFormat('yyyy-MM-dd HH:mm:ss');

    return Scaffold(
      backgroundColor: GlassTheme.isDark(context)
          ? const Color(0xFF000000)
          : const Color(0xFFF2F2F7),
      bottomNavigationBar: tracking.historyCursor == null
          ? null
          : SafeArea(
              child: Padding(
                padding: const EdgeInsets.all(12),
                child: FilledButton.icon(
                  onPressed: _isLoading
                      ? null
                      : () => _loadHistory(append: true),
                  icon: const Icon(Icons.add),
                  label: Text(_isLoading ? 'Loading…' : 'Load more positions'),
                ),
              ),
            ),
      body: Stack(
        children: [
          // 1. Map Canvas
          RepaintBoundary(
            child: FlutterMap(
              mapController: _mapController,
              options: MapOptions(
                initialCenter: widget.device.hasLocation
                    ? LatLng(widget.device.latitude, widget.device.longitude)
                    : const LatLng(-1.286389, 36.817223),
                initialZoom: 13.5,
              ),
              children: [
                if (_mapLayer == FleetMapLayer.satellite) ...[
                  TileLayer(
                    key: const ValueKey('replay_sat_img'),
                    urlTemplate:
                        'https://server.arcgisonline.com/ArcGIS/rest/services/World_Imagery/MapServer/tile/{z}/{y}/{x}',
                    userAgentPackageName: 'io.simcomtrack.app',
                  ),
                  TileLayer(
                    key: const ValueKey('replay_sat_lbl'),
                    urlTemplate:
                        'https://server.arcgisonline.com/ArcGIS/rest/services/Reference/World_Boundaries_and_Places/MapServer/tile/{z}/{y}/{x}',
                    userAgentPackageName: 'io.simcomtrack.app',
                  ),
                ] else if (_mapLayer == FleetMapLayer.darkMatter) ...[
                  TileLayer(
                    key: const ValueKey('replay_carto_dark'),
                    urlTemplate:
                        'https://basemaps.cartocdn.com/rastertiles/dark_all/{z}/{x}/{y}.png?key=${ApiConfig.cartoApiKey}',
                    userAgentPackageName: 'io.simcomtrack.app',
                  ),
                ] else if (_mapLayer == FleetMapLayer.voyager) ...[
                  TileLayer(
                    key: const ValueKey('replay_carto_voyager'),
                    urlTemplate:
                        'https://basemaps.cartocdn.com/rastertiles/voyager/{z}/{x}/{y}.png?key=${ApiConfig.cartoApiKey}',
                    userAgentPackageName: 'io.simcomtrack.app',
                  ),
                ] else ...[
                  TileLayer(
                    key: const ValueKey('replay_osm'),
                    urlTemplate:
                        'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
                    userAgentPackageName: 'io.simcomtrack.app',
                  ),
                ],

                // Historical Path Polylines
                if (_fixes.length > 1) ...[
                  // Glow background polyline
                  PolylineLayer(
                    polylines: [
                      Polyline(
                        points: _fixes
                            .map((f) => LatLng(f.latitude, f.longitude))
                            .toList(),
                        strokeWidth: 6.0,
                        color: GlassTheme.secondaryAccent(
                          context,
                        ).withValues(alpha: 0.35),
                      ),
                      // Solid foreground track
                      Polyline(
                        points: _fixes
                            .map((f) => LatLng(f.latitude, f.longitude))
                            .toList(),
                        strokeWidth: 3.5,
                        color: GlassTheme.secondaryAccent(context),
                      ),
                    ],
                  ),
                ],

                // Markers (Start, End, and Animated Current Replay Point)
                if (_fixes.isNotEmpty)
                  MarkerLayer(
                    markers: [
                      // Start Marker (First Fix)
                      Marker(
                        point: LatLng(
                          _fixes.first.latitude,
                          _fixes.first.longitude,
                        ),
                        width: 36,
                        height: 36,
                        child: Container(
                          decoration: BoxDecoration(
                            color: GlassTheme.statusGreen(context),
                            shape: BoxShape.circle,
                            border: Border.all(color: Colors.white, width: 2),
                            boxShadow: const [
                              BoxShadow(color: Colors.black26, blurRadius: 4),
                            ],
                          ),
                          child: const Icon(
                            Icons.flag,
                            color: Colors.white,
                            size: 16,
                          ),
                        ),
                      ),

                      // End / Latest Fix Marker (if > 1)
                      if (_fixes.length > 1)
                        Marker(
                          point: LatLng(
                            _fixes.last.latitude,
                            _fixes.last.longitude,
                          ),
                          width: 36,
                          height: 36,
                          child: Container(
                            decoration: BoxDecoration(
                              color: Colors.redAccent,
                              shape: BoxShape.circle,
                              border: Border.all(color: Colors.white, width: 2),
                              boxShadow: const [
                                BoxShadow(color: Colors.black26, blurRadius: 4),
                              ],
                            ),
                            child: const Icon(
                              Icons.place,
                              color: Colors.white,
                              size: 18,
                            ),
                          ),
                        ),

                      // Current Replay Animated Marker
                      if (currentFix != null)
                        Marker(
                          point: LatLng(
                            currentFix.latitude,
                            currentFix.longitude,
                          ),
                          width: 56,
                          height: 56,
                          child: Stack(
                            alignment: Alignment.center,
                            children: [
                              // Pulse ring
                              Container(
                                width: 52,
                                height: 52,
                                decoration: BoxDecoration(
                                  shape: BoxShape.circle,
                                  color: GlassTheme.primaryAccent(
                                    context,
                                  ).withValues(alpha: 0.25),
                                ),
                              ),
                              // Core pin
                              Container(
                                width: 38,
                                height: 38,
                                decoration: BoxDecoration(
                                  color: GlassTheme.textColor(context),
                                  shape: BoxShape.circle,
                                  border: Border.all(
                                    color: GlassTheme.isDark(context)
                                        ? Colors.black
                                        : Colors.white,
                                    width: 2.5,
                                  ),
                                  boxShadow: const [
                                    BoxShadow(
                                      color: Colors.black45,
                                      blurRadius: 8,
                                    ),
                                  ],
                                ),
                                child: Icon(
                                  Icons.laptop_chromebook,
                                  color: GlassTheme.isDark(context)
                                      ? Colors.black
                                      : Colors.white,
                                  size: 18,
                                ),
                              ),
                            ],
                          ),
                        ),
                    ],
                  ),
              ],
            ),
          ),

          // 2. Floating Top Header
          Positioned(
            top: MediaQuery.of(context).padding.top + 8,
            left: 16,
            right: 16,
            child: GlassContainer(
              borderRadius: 22,
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
              child: Row(
                children: [
                  IconButton(
                    tooltip: 'Back to device',
                    icon: const Icon(Icons.arrow_back),
                    color: GlassTheme.textColor(context),
                    onPressed: () => Navigator.pop(context),
                  ),
                  const SizedBox(width: 4),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          widget.device.name,
                          style: TextStyle(
                            color: GlassTheme.textColor(context),
                            fontWeight: FontWeight.bold,
                            fontSize: 16,
                          ),
                          overflow: TextOverflow.ellipsis,
                        ),
                        Text(
                          widget.device.assetTag.isNotEmpty
                              ? 'Tag: ${widget.device.assetTag}'
                              : widget.device.deviceUuid,
                          style: TextStyle(
                            color: GlassTheme.subtitleColor(context),
                            fontSize: 11,
                          ),
                        ),
                      ],
                    ),
                  ),
                  PopupMenuButton<int>(
                    tooltip: 'History period',
                    icon: const Icon(Icons.date_range_outlined),
                    onSelected: (days) {
                      if (days == -1) {
                        _pickCustomRange();
                      } else {
                        setState(() {
                          _customRange = null;
                          _days = days;
                        });
                        _loadHistory();
                      }
                    },
                    itemBuilder: (_) => [
                      for (final days in [1, 7, 30])
                        CheckedPopupMenuItem(
                          value: days,
                          checked: _customRange == null && _days == days,
                          child: Text(
                            days == 1 ? 'Last 24 hours' : 'Last $days days',
                          ),
                        ),
                      CheckedPopupMenuItem(
                        value: -1,
                        checked: _customRange != null,
                        child: const Text('Custom date range…'),
                      ),
                    ],
                  ),
                  IconButton(
                    icon: const Icon(Icons.list_alt),
                    color: GlassTheme.textColor(context),
                    tooltip: 'View Fixes Table',
                    onPressed: _fixes.isNotEmpty ? _showPointsSheet : null,
                  ),
                  IconButton(
                    icon: const Icon(Icons.layers_outlined),
                    color: GlassTheme.textColor(context),
                    tooltip: 'Switch Map Layer (Satellite / CARTO)',
                    onPressed: _showLayerPicker,
                  ),
                  IconButton(
                    icon: const Icon(Icons.center_focus_strong),
                    color: GlassTheme.textColor(context),
                    tooltip: 'Fit Trail on Screen',
                    onPressed: _fitBounds,
                  ),
                ],
              ),
            ),
          ),

          // 3. Loading Indicator
          if (_isLoading)
            Positioned(
              top: MediaQuery.of(context).padding.top + 80,
              left: 0,
              right: 0,
              child: Center(
                child: GlassContainer(
                  borderRadius: 16,
                  padding: const EdgeInsets.symmetric(
                    horizontal: 20,
                    vertical: 10,
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      ),
                      const SizedBox(width: 12),
                      Text(
                        'Loading telemetry trail...',
                        style: TextStyle(
                          color: GlassTheme.textColor(context),
                          fontSize: 13,
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),

          // 4. Error / Empty State Warning
          if (!_isLoading && tracking.historyError != null)
            Positioned(
              top: MediaQuery.of(context).padding.top + 80,
              left: 20,
              right: 20,
              child: GlassContainer(
                borderRadius: 18,
                padding: const EdgeInsets.all(16),
                child: Row(
                  children: [
                    Icon(
                      Icons.cloud_off_outlined,
                      color: Theme.of(context).colorScheme.error,
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Text(
                        tracking.historyError!,
                        style: TextStyle(
                          color: GlassTheme.textColor(context),
                          fontSize: 12,
                        ),
                      ),
                    ),
                    TextButton(
                      onPressed: () => _loadHistory(),
                      child: const Text('Retry'),
                    ),
                  ],
                ),
              ),
            )
          else if (!_isLoading && _fixes.isEmpty)
            Positioned(
              top: MediaQuery.of(context).padding.top + 80,
              left: 20,
              right: 20,
              child: GlassContainer(
                borderRadius: 18,
                padding: const EdgeInsets.all(16),
                child: Row(
                  children: [
                    Icon(
                      Icons.info_outline,
                      color: GlassTheme.statusAmber(context),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Text(
                        'No movement fixes recorded for this laptop yet. Once the tracker transmits GPS coordinates, they will appear here.',
                        style: TextStyle(
                          color: GlassTheme.textColor(context),
                          fontSize: 12,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ),

          // 5. Floating Bottom Playback & Telemetry Controller
          if (_fixes.isNotEmpty && currentFix != null)
            Positioned(
              left: 16,
              right: 16,
              bottom: 24,
              child: GlassContainer(
                borderRadius: 24,
                padding: const EdgeInsets.all(16),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    // Metrics & Current Timestamp Header
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: [
                        Row(
                          children: [
                            Icon(
                              Icons.access_time_filled,
                              color: GlassTheme.secondaryAccent(context),
                              size: 16,
                            ),
                            const SizedBox(width: 6),
                            Text(
                              timeFmt.format(currentFix.timestamp),
                              style: TextStyle(
                                color: GlassTheme.textColor(context),
                                fontWeight: FontWeight.bold,
                                fontSize: 13,
                              ),
                            ),
                          ],
                        ),
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 8,
                            vertical: 2,
                          ),
                          decoration: BoxDecoration(
                            color: GlassTheme.textColor(
                              context,
                            ).withValues(alpha: 0.1),
                            borderRadius: BorderRadius.circular(10),
                          ),
                          child: Text(
                            '${_currentIndex + 1} / ${_fixes.length}',
                            style: TextStyle(
                              color: GlassTheme.textColor(context),
                              fontSize: 11,
                              fontWeight: FontWeight.bold,
                            ),
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 8),

                    // Metrics Badges (Speed, Battery, Signal, Coords)
                    Wrap(
                      spacing: 6,
                      runSpacing: 4,
                      crossAxisAlignment: WrapCrossAlignment.center,
                      alignment: WrapAlignment.spaceBetween,
                      children: [
                        _buildBadge(
                          context,
                          icon: Icons.speed,
                          label: '${currentFix.speed.toStringAsFixed(1)} km/h',
                        ),
                        _buildBadge(
                          context,
                          icon: Icons.battery_charging_full,
                          label: '${currentFix.battery}%',
                        ),
                        _buildBadge(
                          context,
                          icon: Icons.signal_cellular_alt,
                          label: '${currentFix.signal} dBm',
                        ),
                        Text(
                          '${currentFix.latitude.toStringAsFixed(4)}, ${currentFix.longitude.toStringAsFixed(4)}',
                          style: TextStyle(
                            color: GlassTheme.subtitleColor(context),
                            fontSize: 10,
                            fontFamily: 'monospace',
                          ),
                        ),
                      ],
                    ),
                    const SizedBox(height: 10),

                    // Scrubber Slider
                    SliderTheme(
                      data: SliderTheme.of(context).copyWith(
                        trackHeight: 4,
                        activeTrackColor: GlassTheme.secondaryAccent(context),
                        inactiveTrackColor: GlassTheme.textColor(
                          context,
                        ).withValues(alpha: 0.15),
                        thumbColor: GlassTheme.textColor(context),
                        thumbShape: const RoundSliderThumbShape(
                          enabledThumbRadius: 7,
                        ),
                        overlayShape: const RoundSliderOverlayShape(
                          overlayRadius: 14,
                        ),
                      ),
                      child: Slider(
                        value: _currentIndex.toDouble(),
                        min: 0,
                        max: (_fixes.length - 1).toDouble(),
                        onChanged: (val) {
                          _seekTo(val.round());
                        },
                      ),
                    ),

                    // Controls Bar
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceEvenly,
                      children: [
                        // Reset / Rewind
                        IconButton(
                          icon: const Icon(Icons.replay),
                          color: GlassTheme.textColor(context),
                          iconSize: 22,
                          tooltip: 'Rewind to Start',
                          onPressed: () => _seekTo(0),
                        ),

                        // Step Backward
                        IconButton(
                          icon: const Icon(Icons.skip_previous_rounded),
                          color: GlassTheme.textColor(context),
                          iconSize: 28,
                          tooltip: 'Previous Fix',
                          onPressed: _currentIndex > 0
                              ? () => _seekTo(_currentIndex - 1)
                              : null,
                        ),

                        // Play / Pause Floating Core Button
                        GestureDetector(
                          onTap: _togglePlayPause,
                          child: Container(
                            width: 50,
                            height: 50,
                            decoration: BoxDecoration(
                              color: GlassTheme.textColor(context),
                              shape: BoxShape.circle,
                              boxShadow: [
                                BoxShadow(
                                  color: GlassTheme.secondaryAccent(
                                    context,
                                  ).withValues(alpha: 0.3),
                                  blurRadius: 10,
                                ),
                              ],
                            ),
                            child: Icon(
                              _isPlaying
                                  ? Icons.pause_rounded
                                  : Icons.play_arrow_rounded,
                              color: GlassTheme.isDark(context)
                                  ? Colors.black
                                  : Colors.white,
                              size: 30,
                            ),
                          ),
                        ),

                        // Step Forward
                        IconButton(
                          icon: const Icon(Icons.skip_next_rounded),
                          color: GlassTheme.textColor(context),
                          iconSize: 28,
                          tooltip: 'Next Fix',
                          onPressed: _currentIndex < _fixes.length - 1
                              ? () => _seekTo(_currentIndex + 1)
                              : null,
                        ),

                        // Loop Toggle
                        IconButton(
                          icon: const Icon(Icons.repeat_rounded),
                          color: _loopPlayback
                              ? GlassTheme.secondaryAccent(context)
                              : GlassTheme.subtitleColor(context),
                          iconSize: 20,
                          tooltip: _loopPlayback
                              ? 'Loop Playback (On)'
                              : 'Loop Playback (Off)',
                          onPressed: () =>
                              setState(() => _loopPlayback = !_loopPlayback),
                        ),

                        // Speed Multiplier Toggle
                        TextButton(
                          onPressed: _changeSpeed,
                          style: TextButton.styleFrom(
                            backgroundColor: GlassTheme.textColor(
                              context,
                            ).withValues(alpha: 0.1),
                            shape: RoundedRectangleBorder(
                              borderRadius: BorderRadius.circular(10),
                            ),
                            padding: const EdgeInsets.symmetric(
                              horizontal: 10,
                              vertical: 4,
                            ),
                          ),
                          child: Text(
                            _formatSpeedLabel(_playbackSpeed),
                            style: TextStyle(
                              color: GlassTheme.textColor(context),
                              fontWeight: FontWeight.bold,
                              fontSize: 12,
                            ),
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
        ],
      ),
    );
  }

  Widget _buildBadge(
    BuildContext context, {
    required IconData icon,
    required String label,
  }) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
      decoration: BoxDecoration(
        color: GlassTheme.textColor(context).withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(6),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, color: GlassTheme.subtitleColor(context), size: 12),
          const SizedBox(width: 4),
          Text(
            label,
            style: TextStyle(
              color: GlassTheme.textColor(context),
              fontSize: 10,
              fontWeight: FontWeight.w600,
            ),
          ),
        ],
      ),
    );
  }
}
