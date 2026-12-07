import 'dart:convert';
import 'dart:io';
import 'package:flutter_test/flutter_test.dart';
import 'package:simcomtrack_mobile/models/device.dart';

void main() {
  final fixtures =
      jsonDecode(File('../contracts/device-fixtures.json').readAsStringSync())
          as List;
  for (final fixture in fixtures) {
    test('shared contract: ${fixture['name']}', () {
      final device = TrackerDevice.fromJson(
        Map<String, dynamic>.from(fixture['device']),
      );
      expect(device.hasLocation, fixture['expectedLocation']);
      if (fixture['expectedBattery'] != null) {
        expect(device.battery, fixture['expectedBattery']);
      }
      expect(device.lockSupported, fixture['device']['lockSupported']);
    });
  }
}
