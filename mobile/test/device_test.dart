import 'dart:convert';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:simcomtrack_mobile/models/device.dart';
import 'package:simcomtrack_mobile/providers/tracking_provider.dart';
import 'package:simcomtrack_mobile/services/api_client.dart';

void main() {
  test('missing telemetry does not create a location or online state', () {
    final device = TrackerDevice.fromJson({
      'id': 'device',
      'deviceUuid': 'tracker',
      'name': 'Tracker',
    });
    expect(device.hasLocation, false);
    expect(device.hasTelemetry, false);
    expect(device.isOnline, false);
    expect(device.lastSeenDisplay, 'Awaiting first signal');
  });
  test('real zero coordinates and battery survive parsing', () {
    final device = TrackerDevice.fromJson({
      'id': 'device',
      'latestLocation': {
        'latitude': 0,
        'longitude': 12,
        'battery': 0,
        'signal': -70,
        'timestamp': DateTime.now().toUtc().toIso8601String(),
      },
    });
    expect(device.hasLocation, true);
    expect(device.latitude, 0);
    expect(device.battery, 0);
  });
  test('heartbeat updates signal without fabricating position', () {
    final device = TrackerDevice.fromJson({'id': 'device'});
    device.updateTelemetry(
      lat: 0,
      lng: 0,
      spd: 0,
      hdg: 0,
      bat: 20,
      sig: -70,
      hasFix: false,
      receivedAt: DateTime.now(),
    );
    expect(device.hasLocation, false);
    expect(device.isOnline, true);
    expect(device.battery, 20);
  });
  test('delayed replay does not move the device backwards', () {
    final current = DateTime.now();
    final device = TrackerDevice.fromJson({
      'id': 'device',
      'latestLocation': {
        'latitude': 1,
        'longitude': 2,
        'timestamp': current.toIso8601String(),
      },
    });
    device.updateTelemetry(
      lat: 3,
      lng: 4,
      spd: 0,
      hdg: 0,
      bat: 20,
      sig: -70,
      ts: current.subtract(const Duration(hours: 1)),
    );
    expect(device.latitude, 1);
    expect(device.longitude, 2);
  });
  test('account change clears tracking state', () {
    final tracking = TrackingProvider();
    final device = TrackerDevice.fromJson({'id': 'device'});
    tracking.bindSession('a');
    tracking.selectDevice(device);
    tracking.bindSession('b');
    expect(tracking.selectedDevice, isNull);
    expect(tracking.devices, isEmpty);
    expect(tracking.isConnectedWS, false);
    tracking.dispose();
  });
  test('fetchDevices requests /admin/devices for admins and /trackers for users', () async {
    final requestedPaths = <String>[];
    final mockApi = ApiClient.forTesting(
      MockClient((request) async {
        requestedPaths.add(request.url.path);
        return http.Response(
          jsonEncode([
            {
              'device': {
                'id': 'd1',
                'deviceUuid': 'UUID-1',
                'name': 'Unassigned Asset',
                'status': 'UNASSIGNED',
              },
            },
          ]),
          200,
        );
      }),
    );
    final tracking = TrackingProvider(apiClient: mockApi);
    tracking.bindSession('admin-user', isAdmin: true);
    await tracking.fetchDevices('tok');
    expect(requestedPaths.last, endsWith('/admin/devices'));
    expect(tracking.devices.single.isBound, false);

    tracking.bindSession('normal-user', isAdmin: false);
    await tracking.fetchDevices('tok');
    expect(requestedPaths.last, endsWith('/trackers'));
    tracking.dispose();
  });
}
