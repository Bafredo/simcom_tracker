import 'dart:async';
import 'dart:convert';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:simcomtrack_mobile/services/api_client.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));
  test('concurrent unauthorized requests share one refresh rotation', () async {
    var rotations = 0;
    final gate = Completer<void>();
    final api = ApiClient.forTesting(
      MockClient((request) async {
        if (request.url.path.endsWith('/auth/refresh')) {
          rotations++;
          await gate.future;
          return http.Response(
            jsonEncode({
              'token': 'new',
              'refreshToken': 'rotated',
              'sessionId': 'A',
            }),
            200,
          );
        }
        return http.Response(
          '{}',
          request.headers['Authorization'] == 'Bearer new' ? 200 : 401,
        );
      }),
    );
    await api.saveSession({
      'token': 'old',
      'refreshToken': 'refresh',
      'sessionId': 'A',
    });
    final requests = List.generate(
      8,
      (_) => api.get(
        Uri.parse('https://example.invalid/api/v1/trackers'),
        headers: {'Authorization': 'Bearer old'},
      ),
    );
    await Future<void>.delayed(const Duration(milliseconds: 20));
    gate.complete();
    final responses = await Future.wait(requests);
    expect(rotations, 1);
    expect(responses.every((r) => r.statusCode == 200), isTrue);
    expect(api.refreshToken, 'rotated');
  });
  test(
    'old refresh cannot overwrite or expire a newly signed-in account',
    () async {
      final response = Completer<http.Response>();
      final started = Completer<void>();
      var expirations = 0;
      final api = ApiClient.forTesting(
        MockClient((request) {
          started.complete();
          return response.future;
        }),
      );
      api.onExpired = () => expirations++;
      await api.saveSession({
        'token': 'A',
        'refreshToken': 'refresh-A',
        'sessionId': 'A',
      });
      final old = api.refresh();
      await started.future;
      await api.clear();
      await api.saveSession({
        'token': 'B',
        'refreshToken': 'refresh-B',
        'sessionId': 'B',
      });
      response.complete(http.Response('{}', 401));
      expect(await old, isNull);
      expect(api.token, 'B');
      expect(api.refreshToken, 'refresh-B');
      expect(expirations, 0);
    },
  );
  test(
    'new account starts its own refresh while old account refresh is pending',
    () async {
      final oldResponse = Completer<http.Response>();
      final oldStarted = Completer<void>();
      final api = ApiClient.forTesting(
        MockClient((request) async {
          if (request.url.path.endsWith('/auth/refresh')) {
            if (jsonDecode(request.body)['refreshToken'] == 'refresh-A') {
              oldStarted.complete();
              return oldResponse.future;
            }
            return http.Response(
              jsonEncode({
                'token': 'B-new',
                'refreshToken': 'B-rotated',
                'sessionId': 'B',
              }),
              200,
            );
          }
          return http.Response(
            '{}',
            request.headers['Authorization'] == 'Bearer B-new' ? 200 : 401,
          );
        }),
      );
      await api.saveSession({
        'token': 'A',
        'refreshToken': 'refresh-A',
        'sessionId': 'A',
      });
      final old = api.refresh();
      await oldStarted.future;
      await api.clear();
      await api.saveSession({
        'token': 'B',
        'refreshToken': 'refresh-B',
        'sessionId': 'B',
      });
      final current = await api.get(
        Uri.parse('https://example.invalid/api/v1/trackers'),
        headers: {'Authorization': 'Bearer B'},
      );
      expect(current.statusCode, 200);
      oldResponse.complete(http.Response('{}', 401));
      await old;
      expect(api.token, 'B-new');
    },
  );
}
