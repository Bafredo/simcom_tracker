class LocationFix {
  final int id;
  final String deviceId;
  final String deviceUuid;
  final double latitude;
  final double longitude;
  final double speed;
  final double heading;
  final int battery;
  final int signal;
  final DateTime timestamp;

  LocationFix({
    required this.id,
    required this.deviceId,
    required this.deviceUuid,
    required this.latitude,
    required this.longitude,
    required this.speed,
    required this.heading,
    required this.battery,
    required this.signal,
    required this.timestamp,
  });

  factory LocationFix.fromJson(Map<String, dynamic> json) {
    return LocationFix(
      id: json['id'] is int ? json['id'] : 0,
      deviceId: json['deviceId'] ?? '',
      deviceUuid: json['deviceUuid'] ?? '',
      latitude: (json['latitude'] as num).toDouble(),
      longitude: (json['longitude'] as num).toDouble(),
      speed: (json['speed'] as num).toDouble(),
      heading: (json['heading'] as num).toDouble(),
      battery: (json['battery'] as num).toInt(),
      signal: (json['signal'] as num).toInt(),
      timestamp:
          DateTime.tryParse(json['timestamp'].toString()) ?? DateTime.now(),
    );
  }
}
