import 'dart:io';
import 'package:flutter/services.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:provider/provider.dart';
import 'package:simcomtrack_mobile/providers/auth_provider.dart';
import 'package:simcomtrack_mobile/providers/tracking_provider.dart';
import 'package:simcomtrack_mobile/models/device.dart';
import 'package:simcomtrack_mobile/screens/home_summary_tab.dart';
import 'package:simcomtrack_mobile/screens/device_focus_tab.dart';
import 'package:simcomtrack_mobile/screens/transfer_modal.dart';

class ReviewAuth extends AuthProvider {
  @override
  String? get userName => 'Review Owner';
  @override
  bool get isAdmin => false;
}

class ReviewTracking extends TrackingProvider {
  final TrackerDevice device = TrackerDevice.fromJson({
    'id': 'review',
    'deviceUuid': 'REVIEW-TRACKER',
    'name': 'Travel laptop',
    'laptopModel': 'ThinkPad X390',
    'ownerId': 'owner',
    'status': 'ACTIVE',
    'latestLocation': {
      'latitude': -1.28,
      'longitude': 36.82,
      'battery': 81,
      'signal': -70,
      'speed': 0,
      'timestamp': DateTime.now().toUtc().toIso8601String(),
    },
  });
  @override
  List<TrackerDevice> get devices => [device];
  @override
  TrackerDevice? get selectedDevice => device;
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUpAll(() async {
    final loader = FontLoader('Roboto');
    var cache = File(Platform.resolvedExecutable).parent;
    while (!Directory('${cache.path}/artifacts/material_fonts').existsSync()) {
      if (cache.parent.path == cache.path) {
        throw StateError('Flutter material fonts unavailable');
      }
      cache = cache.parent;
    }
    loader.addFont(
      File(
        '${cache.path}/artifacts/material_fonts/Roboto-Regular.ttf',
      ).readAsBytes().then((bytes) => ByteData.view(bytes.buffer)),
    );
    await loader.load();
  });
  for (final width in [320.0, 390.0]) {
    for (final scale in [1.0, 1.5, 2.0]) {
      for (final screen in ['overview', 'details', 'transfer']) {
        testWidgets('$screen width=$width textScale=$scale', (tester) async {
          FlutterSecureStorage.setMockInitialValues({});
          tester.view.physicalSize = Size(width, 844);
          tester.view.devicePixelRatio = 1;
          addTearDown(tester.view.resetPhysicalSize);
          addTearDown(tester.view.resetDevicePixelRatio);
          final auth = ReviewAuth();
          final tracking = ReviewTracking();
          final Widget child = switch (screen) {
            'overview' => HomeSummaryTab(onNavigate: (_, _) {}),
            'details' => DeviceFocusTab(
              focusedDevice: tracking.device,
              onNavigate: (_, _) {},
            ),
            _ => DeviceTransferModal(device: tracking.device),
          };
          await tester.pumpWidget(
            MultiProvider(
              providers: [
                ChangeNotifierProvider<AuthProvider>.value(value: auth),
                ChangeNotifierProvider<TrackingProvider>.value(value: tracking),
              ],
              child: MaterialApp(
                theme: ThemeData(
                  fontFamily: "Roboto",
                  useMaterial3: true,
                  colorScheme: ColorScheme.fromSeed(
                    seedColor: const Color(0xFF176B54),
                  ),
                ),
                builder: (context, child) => MediaQuery(
                  data: MediaQuery.of(
                    context,
                  ).copyWith(textScaler: TextScaler.linear(scale)),
                  child: child!,
                ),
                home: Scaffold(body: child),
              ),
            ),
          );
          await tester.pumpAndSettle();
          expect(tester.takeException(), isNull);
          await tester.pumpWidget(const SizedBox.shrink());
          auth.dispose();
          tracking.dispose();
        });
      }
    }
  }
}
