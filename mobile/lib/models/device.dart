import 'device_command.dart';

class TrackerDevice {
  final String id;
  final String deviceUuid;
  final String serialNumber;
  String name;
  String laptopModel;
  String assetTag;
  String? ownerId;
  String ownerEmail;
  String ownerName;
  bool locked;
  bool lockSupported;
  DeviceCommand? latestCommand;
  String status;
  double latitude;
  double longitude;
  double speed;
  double heading;
  int battery;
  int signal;
  DateTime lastSeen;
  DateTime? lastFixAt;
  bool hasLocation;

  TrackerDevice({
    required this.id,
    required this.deviceUuid,
    required this.serialNumber,
    required this.name,
    this.laptopModel = '',
    this.assetTag = '',
    this.ownerId,
    this.ownerEmail = '',
    this.ownerName = '',
    required this.locked,
    this.lockSupported = false,
    this.latestCommand,
    required this.status,
    required this.latitude,
    required this.longitude,
    required this.speed,
    required this.heading,
    required this.battery,
    required this.signal,
    required this.lastSeen,
    this.lastFixAt,
    this.hasLocation = true,
  });

  bool get isBound => ownerId != null && ownerId!.isNotEmpty;
  String get boundUserDisplay {
    if (ownerName.isNotEmpty) return ownerName;
    if (ownerEmail.isNotEmpty) return ownerEmail;
    return 'Unassigned';
  }

  bool get hasTelemetry => lastSeen.millisecondsSinceEpoch > 0;
  bool get isOnline =>
      hasTelemetry &&
      DateTime.now().difference(lastSeen).inSeconds >= -300 &&
      DateTime.now().difference(lastSeen).inSeconds < 180;
  String get connectionStatus => isOnline ? 'LIVE' : 'LAST SEEN';

  String get lastSeenDisplay {
    if (!hasTelemetry) return 'Awaiting first signal';
    final diff = DateTime.now().difference(lastSeen);
    if (diff.inSeconds < 15) return 'Just now';
    if (diff.inSeconds < 60) return '${diff.inSeconds}s ago';
    if (diff.inMinutes < 60) return '${diff.inMinutes}m ago';
    if (diff.inHours < 24) return '${diff.inHours}h ago';
    return '${diff.inDays}d ago';
  }

  String get liveSpeedDisplay =>
      speed > 1 ? '${speed.toStringAsFixed(1)} km/h' : 'Stationary';

  factory TrackerDevice.fromJson(Map<String, dynamic> json) {
    final dev = json['device'] ?? json;
    final loc =
        json['latestLocation'] as Map<String, dynamic>? ?? <String, dynamic>{};
    final hasFix =
        loc['latitude'] is num &&
        loc['longitude'] is num &&
        (loc['latitude'] as num).abs() <= 90 &&
        (loc['longitude'] as num).abs() <= 180;

    return TrackerDevice(
      id: dev['id'] ?? '',
      deviceUuid: dev['deviceUuid'] ?? dev['deviceId'] ?? '',
      serialNumber: dev['serialNumber'] ?? '',
      name: dev['name'] ?? 'Laptop Tracker',
      laptopModel: dev['laptopModel'] ?? '',
      assetTag: dev['assetTag'] ?? '',
      ownerId: dev['ownerId'],
      ownerEmail: dev['ownerEmail'] ?? '',
      ownerName: dev['ownerName'] ?? '',
      locked: dev['locked'] ?? false,
      lockSupported: json['lockSupported'] == true,
      latestCommand: json['latestCommand'] is Map
          ? DeviceCommand.fromJson(
              Map<String, dynamic>.from(json['latestCommand']),
            )
          : null,
      status: dev['status'] ?? 'UNASSIGNED',
      hasLocation: hasFix,
      lastFixAt: DateTime.tryParse(loc['timestamp']?.toString() ?? ''),
      latitude: (loc['latitude'] as num?)?.toDouble() ?? 0,
      longitude: (loc['longitude'] as num?)?.toDouble() ?? 0,
      speed: (loc['speed'] as num?)?.toDouble() ?? 0.0,
      heading: (loc['heading'] as num?)?.toDouble() ?? 0.0,
      battery:
          (json['battery'] as num?)?.toInt() ??
          (loc['battery'] as num?)?.toInt() ??
          0,
      signal:
          (json['signal'] as num?)?.toInt() ??
          (loc['signal'] as num?)?.toInt() ??
          0,
      lastSeen:
          DateTime.tryParse(
            (json['lastSeenAt'] ?? loc['createdAt'] ?? loc['timestamp'] ?? '')
                .toString(),
          ) ??
          DateTime.fromMillisecondsSinceEpoch(0, isUtc: true),
    );
  }

  void updateTelemetry({
    required double lat,
    required double lng,
    required double spd,
    required double hdg,
    required int bat,
    required int sig,
    DateTime? ts,
    DateTime? receivedAt,
    bool hasFix = true,
  }) {
    if (receivedAt != null && receivedAt.isAfter(lastSeen)) {
      lastSeen = receivedAt;
    }
    if (ts != null && lastFixAt != null && ts.isBefore(lastFixAt!)) return;
    battery = bat;
    signal = sig;
    if (!hasFix) return;
    hasLocation = true;
    latitude = lat;
    longitude = lng;
    speed = spd;
    heading = hdg;
    lastFixAt = ts;
  }
}
