class DeviceCommand {
  final String id, status;
  final bool desiredLocked;
  final DateTime? expiresAt;
  const DeviceCommand({
    required this.id,
    required this.status,
    required this.desiredLocked,
    this.expiresAt,
  });
  factory DeviceCommand.fromJson(Map<String, dynamic> json) => DeviceCommand(
    id: json['id'] as String,
    status: json['status'] as String,
    desiredLocked: json['desiredLocked'] == true,
    expiresAt: DateTime.tryParse(json['expiresAt']?.toString() ?? ''),
  );
  bool get pending => ['QUEUED', 'SENT'].contains(status);
  String get description => switch (status) {
    'QUEUED' => 'Waiting to send',
    'SENT' => 'Waiting for the device',
    'SUCCEEDED' => 'Confirmed by the device',
    'FAILED' => 'The device could not complete this request',
    'EXPIRED' => 'The device did not confirm in time',
    'CANCELLED' => 'Request cancelled',
    _ => 'Status unavailable',
  };
}
