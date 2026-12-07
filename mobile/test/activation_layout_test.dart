import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:provider/provider.dart';
import 'package:simcomtrack_mobile/providers/auth_provider.dart';
import 'package:simcomtrack_mobile/screens/account_activation_screen.dart';
import 'package:simcomtrack_mobile/services/api_client.dart';

void main() {
  for (final scale in [1.0, 2.0]) {
    testWidgets('activation fits a narrow screen at text scale $scale', (
      tester,
    ) async {
      tester.view.physicalSize = const Size(320, 844);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      final auth = AuthProvider(
        apiClient: ApiClient.forTesting(
          MockClient((_) async => http.Response('{}', 503)),
        ),
        restoreSession: false,
      );
      await tester.pumpWidget(
        ChangeNotifierProvider.value(
          value: auth,
          child: MaterialApp(
            builder: (context, child) => MediaQuery(
              data: MediaQuery.of(
                context,
              ).copyWith(textScaler: TextScaler.linear(scale)),
              child: child!,
            ),
            home: const AccountActivationScreen(
              initialEmail: 'owner@test.invalid',
            ),
          ),
        ),
      );
      await tester.pump(const Duration(milliseconds: 300));
      expect(find.text('Verify Your Email'), findsOneWidget);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
      auth.dispose();
    });
  }
}
