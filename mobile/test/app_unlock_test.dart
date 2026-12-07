import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:provider/provider.dart';
import 'package:simcomtrack_mobile/providers/auth_provider.dart';
import 'package:simcomtrack_mobile/screens/app_unlock_screen.dart';
import 'package:simcomtrack_mobile/services/device_security_service.dart';

class _FakeSecurityService extends Fake implements DeviceSecurityService {
  _FakeSecurityService({required this.result});

  bool result;
  int promptCount = 0;

  @override
  Future<bool> biometricEnabled() async => true;

  @override
  Future<bool> canAuthenticateWithBiometrics() async => true;

  @override
  Future<bool> authenticateBiometrics({
    String reason = 'Authenticate to access SIMCOMTRACK',
  }) async {
    promptCount++;
    return result;
  }

  @override
  Future<bool> verifyAppPin(String pin) async => pin == '1234';
}

void main() {
  testWidgets('biometric unlock calls onUnlocked once without re-prompting', (
    tester,
  ) async {
    final fakeSecurity = _FakeSecurityService(result: true);
    var unlocked = 0;

    await tester.pumpWidget(
      ChangeNotifierProvider(
        create: (_) => AuthProvider(restoreSession: false),
        child: MaterialApp(
          home: AppUnlockScreen(
            securityService: fakeSecurity,
            onUnlocked: () => unlocked++,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    expect(fakeSecurity.promptCount, 1);
    expect(unlocked, 1);

    // Extra tap or frame after already unlocked must not trigger another prompt.
    await tester.tap(find.byIcon(Icons.fingerprint));
    await tester.pumpAndSettle();
    expect(fakeSecurity.promptCount, 1);
    expect(unlocked, 1);
  });

  testWidgets('cancelled biometric stops cleanly without looping', (
    tester,
  ) async {
    final fakeSecurity = _FakeSecurityService(result: false);
    var unlocked = 0;

    await tester.pumpWidget(
      ChangeNotifierProvider(
        create: (_) => AuthProvider(restoreSession: false),
        child: MaterialApp(
          home: AppUnlockScreen(
            securityService: fakeSecurity,
            onUnlocked: () => unlocked++,
          ),
        ),
      ),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));

    expect(fakeSecurity.promptCount, 1);
    expect(unlocked, 0);

    // Explicit tap can retry once cleanly.
    fakeSecurity.result = true;
    await tester.tap(find.byIcon(Icons.fingerprint));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 50));
    expect(fakeSecurity.promptCount, 2);
    expect(unlocked, 1);
  });
}
