import 'dart:convert';
import 'package:http/http.dart' as http;
import '../config/api_config.dart';
import 'device_security_service.dart';

class ApiClient extends http.BaseClient {
  static final ApiClient instance = ApiClient._();
  ApiClient._({http.Client? client}) : _client = client ?? http.Client();
  ApiClient.forTesting(http.Client client) : _client = client;
  final http.Client _client;
  int _epoch = 0;
  String? _sessionId;
  String? token;
  String? refreshToken;
  void Function(String)? onToken;
  void Function()? onExpired;
  Future<Map<String, dynamic>?>? _refreshing;
  Future<void> _persisting = Future.value();

  Future<void> saveSession(Map<String, dynamic> data) async {
    final access = data['token'] as String?;
    if (access == null || access.isEmpty) throw StateError('Invalid session');
    final id = data['sessionId'] as String?;
    if (id != _sessionId) {
      _epoch++;
      _sessionId = id;
      _refreshing = null;
      refreshToken = null;
    }
    token = access;
    refreshToken = data['refreshToken'] as String? ?? refreshToken;
    final current = _epoch;
    final refresh = refreshToken;
    _persisting = _persisting.catchError((Object _) {}).then((_) async {
      if (current == _epoch && refresh != null) {
        await DeviceSecurityService().saveRefreshToken(refresh);
      }
    });
    await _persisting;
  }

  Future<Map<String, dynamic>?> restore() async {
    final epoch = _epoch;
    final saved = await DeviceSecurityService().readRefreshToken();
    if (epoch != _epoch) return null;
    refreshToken = saved;
    if (saved == null) return null;
    return refresh();
  }

  Future<Map<String, dynamic>?> refresh() async {
    if (_refreshing != null) return _refreshing;
    final operation = _doRefresh();
    _refreshing = operation;
    try {
      return await operation;
    } finally {
      if (identical(_refreshing, operation)) _refreshing = null;
    }
  }

  Future<Map<String, dynamic>?> _doRefresh() async {
    if (refreshToken == null) return null;
    final epoch = _epoch;
    final response = await _client
        .post(
          Uri.parse('${ApiConfig.baseUrl}/auth/refresh'),
          headers: {'Content-Type': 'application/json'},
          body: jsonEncode({'refreshToken': refreshToken}),
        )
        .timeout(const Duration(seconds: 15));
    if (epoch != _epoch) return null;
    if (response.statusCode == 401) {
      await clear();
      onExpired?.call();
      return null;
    }
    if (response.statusCode != 200) {
      throw Exception('Session service unavailable');
    }
    final data = Map<String, dynamic>.from(jsonDecode(response.body));
    // Restoring may establish the session ID for the first time.
    _sessionId ??= data['sessionId'] as String?;
    await saveSession(data);
    if (epoch != _epoch) return null;
    onToken?.call(token!);
    return data;
  }

  Future<void> clear() async {
    _epoch++;
    _sessionId = null;
    _refreshing = null;
    token = null;
    refreshToken = null;
    _persisting = _persisting
        .catchError((Object _) {})
        .then((_) => DeviceSecurityService().clearSavedCredentials());
    await _persisting;
  }

  Future<dynamic> sendRequest(
    String method,
    String path,
    String access, [
    Map<String, dynamic>? body,
  ]) async {
    final request = http.Request(method, Uri.parse('${ApiConfig.baseUrl}$path'))
      ..headers.addAll({
        'Authorization': 'Bearer $access',
        'Content-Type': 'application/json',
      });
    if (body != null) request.body = jsonEncode(body);
    final response = await http.Response.fromStream(await send(request));
    final dynamic data;
    try {
      data = jsonDecode(response.body);
    } catch (_) {
      throw Exception('Unable to read the gateway response. Please try again.');
    }
    if (response.statusCode < 200 || response.statusCode >= 300) {
      throw Exception(
        data is Map ? data['error'] ?? 'Request failed.' : 'Request failed.',
      );
    }
    return data;
  }

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    if (request is! http.Request) {
      return _client.send(request).timeout(const Duration(seconds: 15));
    }
    final protected = request.headers.containsKey('Authorization');
    final epoch = _epoch;
    Future<http.StreamedResponse> attempt() {
      if (protected && epoch != _epoch) throw StateError('Account changed');
      final next = http.Request(request.method, request.url)
        ..headers.addAll(request.headers)
        ..bodyBytes = request.bodyBytes;
      if (protected && token != null) {
        next.headers['Authorization'] = 'Bearer $token';
      }
      return _client.send(next).timeout(const Duration(seconds: 15));
    }

    var response = await attempt();
    if (protected && response.statusCode == 401) {
      await response.stream.drain<void>();
      final session = await refresh();
      if (epoch != _epoch) throw StateError('Session changed');
      if (session != null) {
        response = await attempt();
      } else {
        await clear();
        onExpired?.call();
        return http.StreamedResponse(
          Stream.value(
            utf8.encode('{"error":"Session expired. Please sign in again."}'),
          ),
          401,
          headers: {'content-type': 'application/json'},
        );
      }
    }
    if (protected && epoch != _epoch) {
      await response.stream.drain<void>();
      throw StateError('Account changed');
    }
    return response;
  }
}
