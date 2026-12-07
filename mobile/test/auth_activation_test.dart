import 'dart:convert';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:simcomtrack_mobile/providers/auth_provider.dart';
import 'package:simcomtrack_mobile/services/api_client.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));
  test(
    'registration retains the email required for code-only activation',
    () async {
      Map<String, dynamic>? activation;
      final api = ApiClient.forTesting(
        MockClient((request) async {
          if (request.url.path.endsWith('/auth/register')) {
            return http.Response(
              jsonEncode({
                'email': 'owner@test.invalid',
                'requiresActivation': true,
              }),
              201,
            );
          }
          activation = jsonDecode(request.body) as Map<String, dynamic>;
          return http.Response('{"success":true}', 200);
        }),
      );
      final auth = AuthProvider(apiClient: api, restoreSession: false);
      addTearDown(auth.dispose);
      expect(
        await auth.register(
          email: 'owner@test.invalid',
          password: 'Secure-password-2026',
          fullName: 'Owner',
        ),
        isTrue,
      );
      expect(auth.status, AuthStatus.activationRequired);
      expect(
        await auth.activateAccount(
          code: ' 123456 ',
          password: 'New-password-2026',
        ),
        isTrue,
      );
      expect(activation, {
        'email': 'owner@test.invalid',
        'code': '123456',
        'password': 'New-password-2026',
      });
      expect(auth.status, AuthStatus.unauthenticated);
    },
  );
  test(
    'failed activation keeps the account pending and permits resend',
    () async {
      var resent = false;
      final api = ApiClient.forTesting(
        MockClient((request) async {
          if (request.url.path.endsWith('/auth/register')) {
            return http.Response('{"requiresActivation":true}', 201);
          }
          if (request.url.path.endsWith('/auth/resend-activation')) {
            resent = true;
            expect(jsonDecode(request.body)['email'], 'retry@test.invalid');
            return http.Response('{}', 200);
          }
          return http.Response(
            '{"error":"Invalid or expired activation code"}',
            401,
          );
        }),
      );
      final auth = AuthProvider(apiClient: api, restoreSession: false);
      addTearDown(auth.dispose);
      await auth.register(
        email: 'retry@test.invalid',
        password: 'Secure-password-2026',
        fullName: 'Owner',
      );
      expect(await auth.activateAccount(code: '000000'), isFalse);
      expect(auth.status, AuthStatus.activationRequired);
      expect(auth.errorMessage, contains('Invalid'));
      expect(await auth.resendActivation(), isTrue);
      expect(resent, isTrue);
    },
  );
}
