import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:simcomtrack_mobile/main.dart';

void main() {
  testWidgets(
    'restored empty session shows responsive sign-in and registration',
    (tester) async {
      FlutterSecureStorage.setMockInitialValues({});
      tester.view.physicalSize = const Size(390, 844);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      await tester.pumpWidget(const SimcomtrackApp());
      await tester.pumpAndSettle();
      expect(find.text('Welcome\nback.'), findsOneWidget);
      expect(find.text('Email address'), findsOneWidget);
      expect(tester.takeException(), isNull);
      await tester.ensureVisible(find.text('Create account'));
      await tester.tap(find.text('Create account'));
      await tester.pumpAndSettle();
      expect(find.text('Full name'), findsOneWidget);
      expect(find.text('Your devices.\nYour peace of mind.'), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );
}
