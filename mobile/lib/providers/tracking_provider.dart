import 'dart:async';
import 'dart:convert';
import 'dart:math';
import 'package:flutter/material.dart';
import '../services/api_client.dart';
import 'package:web_socket_channel/web_socket_channel.dart';
import '../config/api_config.dart';
import '../models/device.dart';
import '../models/location.dart';
import '../models/device_command.dart';

class TrackingProvider with ChangeNotifier {
  static String get baseUrl => ApiConfig.baseUrl;
  static String get wsUrl => ApiConfig.wsUrl;

  List<TrackerDevice> _devices = [];
  TrackerDevice? _selectedDevice;
  List<Map<String, dynamic>> _users = [];
  WebSocketChannel? _wsChannel;
  bool _isConnectedWS = false;
  List<LocationFix> _historyFixes = [];
  bool _isLoadingHistory = false;
  String? historyError;
  bool historyTruncated = false;
  String? historyCursor;
  DateTime? _historyFrom, _historyTo;
  String? _historyDevice;
  bool _isLoadingUsers = false;
  Function(String reason)? onSessionTerminated;
  Function(TrackerDevice device, int battery)? onLowBatteryAlert;
  Function(String title, String message)? onSecurityAlert;
  final Map<String, DateTime> _lastBatteryAlert = {};

  List<TrackerDevice> get devices => _devices;
  TrackerDevice? get selectedDevice => _selectedDevice;
  List<Map<String, dynamic>> get users => _users;
  bool get isConnectedWS => _isConnectedWS;
  List<LocationFix> get historyFixes => _historyFixes;
  bool get isLoadingHistory => _isLoadingHistory;
  bool get isLoadingUsers => _isLoadingUsers;

  String? _sessionUser;
  bool _sessionIsAdmin = false;
  Timer? _retry;
  int _retryAttempts = 0;
  int _generation = 0;
  bool _disposed = false;
  String? _error;
  String? get error => _error;
  String? _wsToken;
  final ApiClient _api;
  TrackingProvider({ApiClient? apiClient})
    : _api = apiClient ?? ApiClient.instance;
  void bindSession(String? user, {bool isAdmin = false}) {
    if (_sessionUser != user) {
      _sessionUser = user;
      reset();
      _sessionIsAdmin = isAdmin;
      return;
    }
    if (_sessionIsAdmin != isAdmin) {
      _sessionIsAdmin = isAdmin;
      if (_wsToken != null && !_disposed) {
        fetchDevices(_wsToken!, isAdmin: isAdmin);
      }
    }
  }

  void reset() {
    _generation++;
    _retry?.cancel();
    _wsToken = null;
    _sessionIsAdmin = false;
    _wsChannel?.sink.close();
    _wsChannel = null;
    _devices = [];
    _selectedDevice = null;
    _users = [];
    _historyFixes = [];
    historyError = null;
    historyTruncated = false;
    historyCursor = null;
    _historyFrom = null;
    _historyTo = null;
    _historyDevice = null;
    _isConnectedWS = false;
    _error = null;
  }

  void selectDevice(TrackerDevice dev) {
    _selectedDevice = dev;
    notifyListeners();
  }

  Future<void> fetchDevices(String token, {bool? isAdmin}) async {
    final generation = _generation;
    final useAdmin = isAdmin ?? _sessionIsAdmin;
    final endpoint = useAdmin ? '$baseUrl/admin/devices' : '$baseUrl/trackers';
    try {
      final res = await _api.get(
        Uri.parse(endpoint),
        headers: {'Authorization': 'Bearer $token'},
      );
      if (generation != _generation || _disposed) return;
      if (res.statusCode == 200) {
        _error = null;
        final List list = jsonDecode(res.body);
        _devices = list.map((item) => TrackerDevice.fromJson(item)).toList();
        if (_devices.isNotEmpty) {
          if (_selectedDevice == null) {
            _selectedDevice = _devices.first;
          } else {
            // Keep current selection reference updated
            final current = _devices.firstWhere(
              (d) => d.id == _selectedDevice!.id,
              orElse: () => _devices.first,
            );
            _selectedDevice = current;
          }
        }
        if (_devices.isEmpty) _selectedDevice = null;
        notifyListeners();
      } else {
        _error = jsonDecode(res.body)['error'] ?? 'Unable to load devices';
        notifyListeners();
      }
    } catch (e) {
      if (generation != _generation || _disposed) return;
      _error = 'Unable to load devices. Check your connection.';
      notifyListeners();
    }
  }

  Future<void> fetchUsers(String token) async {
    final generation = _generation;
    _isLoadingUsers = true;
    notifyListeners();

    try {
      final res = await ApiClient.instance.get(
        Uri.parse('$baseUrl/users'),
        headers: {'Authorization': 'Bearer $token'},
      );
      if (generation != _generation || _disposed) return;
      if (res.statusCode == 200) {
        final List list = jsonDecode(res.body);
        _users = list.map((u) => Map<String, dynamic>.from(u)).toList();
      }
    } catch (e) {
      if (generation != _generation || _disposed) return;
      // Offline fallback handling
    }

    _isLoadingUsers = false;
    notifyListeners();
  }

  Future<Map<String, dynamic>> enrollDevice(
    String token, {
    required String deviceUuid,
    required String name,
    String serialNumber = '',
    String laptopModel = '',
    String assetTag = '',
    String secret = '',
    String assignedUserId = '',
  }) async {
    try {
      final res = await ApiClient.instance.post(
        Uri.parse('$baseUrl/admin/devices'),
        headers: {
          'Authorization': 'Bearer $token',
          'Content-Type': 'application/json',
        },
        body: jsonEncode({
          'deviceUuid': deviceUuid,
          'name': name,
          'serialNumber': serialNumber,
          'laptopModel': laptopModel,
          'assetTag': assetTag,
          'secret': secret,
          'assignedUserId': assignedUserId,
        }),
      );
      if (res.statusCode == 200 || res.statusCode == 201) {
        final data = jsonDecode(res.body);
        await fetchDevices(token);
        return {
          'success': true,
          'secret': data['secret'] ?? secret,
          'pairingCode': data['pairingCode'],
          'device': data['device'],
        };
      } else {
        final data = jsonDecode(res.body);
        return {
          'success': false,
          'error': data['error'] ?? 'Enrollment failed',
        };
      }
    } catch (e) {
      return {'success': false, 'error': 'Network connection failed: $e'};
    }
  }

  Future<Map<String, dynamic>> bindEnrolledDevice(
    String token, {
    required String identifier,
    required String secret,
  }) async {
    try {
      final res = await ApiClient.instance.post(
        Uri.parse('$baseUrl/trackers/bind'),
        headers: {
          'Authorization': 'Bearer $token',
          'Content-Type': 'application/json',
        },
        body: jsonEncode({'identifier': identifier, 'secret': secret}),
      );
      if (res.statusCode == 200) {
        final data = jsonDecode(res.body);
        await fetchDevices(token);
        return {
          'success': true,
          'message': data['message'] ?? 'Device bound successfully',
        };
      } else {
        final data = jsonDecode(res.body);
        return {'success': false, 'error': data['error'] ?? 'Binding failed'};
      }
    } catch (e) {
      return {'success': false, 'error': 'Network connection failed: $e'};
    }
  }

  Future<bool> adminAssignDevice(
    String token,
    String deviceId,
    String userId,
  ) async {
    try {
      final res = await ApiClient.instance.post(
        Uri.parse('$baseUrl/admin/devices/$deviceId/assign'),
        headers: {
          'Authorization': 'Bearer $token',
          'Content-Type': 'application/json',
        },
        body: jsonEncode({'userId': userId}),
      );
      if (res.statusCode == 200) {
        await fetchDevices(token);
        return true;
      }
    } catch (e) {
      return false;
    }
    return false;
  }

  Future<bool> adminUnassignDevice(String token, String deviceId) async {
    try {
      final res = await ApiClient.instance.post(
        Uri.parse('$baseUrl/admin/devices/$deviceId/unassign'),
        headers: {'Authorization': 'Bearer $token'},
      );
      if (res.statusCode == 200) {
        await fetchDevices(token);
        return true;
      }
    } catch (e) {
      return false;
    }
    return false;
  }

  Future<bool> registerDevice(
    String token, {
    required String deviceUuid,
    required String name,
    String laptopModel = '',
    String assetTag = '',
  }) async {
    try {
      final res = await ApiClient.instance.post(
        Uri.parse('$baseUrl/admin/devices'),
        headers: {
          'Authorization': 'Bearer $token',
          'Content-Type': 'application/json',
        },
        body: jsonEncode({
          'deviceUuid': deviceUuid,
          'name': name,
          'laptopModel': laptopModel,
          'assetTag': assetTag,
        }),
      );
      if (res.statusCode == 200 || res.statusCode == 201) {
        await fetchDevices(token);
        return true;
      }
    } catch (e) {
      return false;
    }
    return false;
  }

  Future<bool> updateDevice(
    String token,
    String deviceId, {
    required String name,
    required String laptopModel,
    required String assetTag,
    required String status,
  }) async {
    try {
      final res = await ApiClient.instance.put(
        Uri.parse('$baseUrl/trackers/$deviceId'),
        headers: {
          'Authorization': 'Bearer $token',
          'Content-Type': 'application/json',
        },
        body: jsonEncode({
          'name': name,
          'laptopModel': laptopModel,
          'assetTag': assetTag,
          'status': status,
        }),
      );
      if (res.statusCode == 200) {
        await fetchDevices(token);
        return true;
      }
    } catch (e) {
      return false;
    }
    return false;
  }

  Future<bool> deleteDevice(String token, String deviceId) async {
    try {
      final res = await ApiClient.instance.delete(
        Uri.parse('$baseUrl/trackers/$deviceId'),
        headers: {'Authorization': 'Bearer $token'},
      );
      if (res.statusCode == 200) {
        _devices.removeWhere((d) => d.id == deviceId);
        if (_selectedDevice?.id == deviceId) {
          _selectedDevice = _devices.isNotEmpty ? _devices.first : null;
        }
        notifyListeners();
        return true;
      }
    } catch (e) {
      return false;
    }
    return false;
  }

  Future<bool> bindDevice(String token, String deviceId, String userId) async {
    try {
      final res = await ApiClient.instance.post(
        Uri.parse('$baseUrl/admin/devices/$deviceId/assign'),
        headers: {
          'Authorization': 'Bearer $token',
          'Content-Type': 'application/json',
        },
        body: jsonEncode({'userId': userId}),
      );
      if (res.statusCode == 200) {
        await fetchDevices(token);
        return true;
      }
    } catch (e) {
      return false;
    }
    return false;
  }

  Future<bool> unbindDevice(String token, String deviceId) async {
    try {
      final res = await ApiClient.instance.post(
        Uri.parse('$baseUrl/trackers/$deviceId/unbind'),
        headers: {'Authorization': 'Bearer $token'},
      );
      if (res.statusCode == 200) {
        await fetchDevices(token);
        return true;
      }
    } catch (e) {
      return false;
    }
    return false;
  }

  Future<String?> generateTransferToken(String token, String deviceId) async {
    try {
      final res = await ApiClient.instance.post(
        Uri.parse('$baseUrl/trackers/$deviceId/transfer'),
        headers: {'Authorization': 'Bearer $token'},
      );
      if (res.statusCode == 200) {
        final data = jsonDecode(res.body);
        return data['token'];
      }
    } catch (e) {
      // Failed to generate transfer token
    }
    return null;
  }

  Future<bool> claimDevice(String token, String transferToken) async {
    try {
      final res = await ApiClient.instance.post(
        Uri.parse('$baseUrl/trackers/claim'),
        headers: {
          'Authorization': 'Bearer $token',
          'Content-Type': 'application/json',
        },
        body: jsonEncode({'token': transferToken}),
      );
      if (res.statusCode == 200) {
        await fetchDevices(token);
        return true;
      }
    } catch (e) {
      return false;
    }
    return false;
  }

  Future<bool> factoryRelease(String token, String deviceId) async {
    try {
      final res = await ApiClient.instance.post(
        Uri.parse('$baseUrl/trackers/$deviceId/release'),
        headers: {'Authorization': 'Bearer $token'},
      );
      if (res.statusCode == 200) {
        await fetchDevices(token);
        return true;
      }
    } catch (e) {
      return false;
    }
    return false;
  }

  void connectWebSocket(String token, {bool isAdmin = false}) {
    _sessionIsAdmin = isAdmin;
    _retry?.cancel();
    _wsChannel?.sink.close();
    _wsToken = token;
    _connect(_generation);
  }

  Future<void> _connect(int generation) async {
    if (_wsToken == null || _disposed || generation != _generation) return;
    try {
      final res = await ApiClient.instance.post(
        Uri.parse('$baseUrl/auth/ws-ticket'),
        headers: {'Authorization': 'Bearer $_wsToken'},
      );
      if (res.statusCode != 200) throw Exception('Connection unavailable');
      if (generation != _generation || _disposed || _wsToken == null) return;
      final ticket = jsonDecode(res.body)['ticket'];
      final channel = WebSocketChannel.connect(
        Uri.parse('$wsUrl?ticket=$ticket'),
      );
      _wsChannel = channel;
      await channel.ready;
      if (generation != _generation || _disposed || _wsToken == null) {
        channel.sink.close();
        return;
      }
      _retryAttempts = 0;
      _isConnectedWS = true;
      notifyListeners();
      await fetchDevices(_wsToken!);
      channel.stream.listen(
        (event) {
          if (generation == _generation && !_disposed) _handleWSMessage(event);
        },
        onError: (_) => _disconnected(generation),
        onDone: () => _disconnected(generation),
      );
    } catch (_) {
      _disconnected(generation);
    }
  }

  void _disconnected(int generation) {
    if (generation != _generation || _disposed || _wsToken == null) return;
    _isConnectedWS = false;
    notifyListeners();
    _retry?.cancel();
    final seconds =
        min(30, 1 << min(_retryAttempts++, 5)) + Random().nextInt(3);
    _retry = Timer(Duration(seconds: seconds), () => _connect(generation));
  }

  void _handleWSMessage(dynamic messageStr) {
    try {
      final map = jsonDecode(messageStr);
      final type = map['type'];
      final devUuid = map['deviceId'];
      final data = map['data'];

      if (type == 'SESSION_TERMINATED') {
        final reason = (data is Map && data['message'] != null)
            ? data['message'].toString()
            : 'Your session expired or was revoked';
        onSessionTerminated?.call(reason);
        return;
      }

      if (type == 'OWNERSHIP_CHANGED' ||
          type == 'DEVICE_UPDATED' ||
          type == 'COMMAND_UPDATE') {
        if (_wsToken != null) fetchDevices(_wsToken!);
        return;
      }
      if (type == 'TELEMETRY_UPDATE' && data != null) {
        final ts = DateTime.tryParse(data['timestamp']?.toString() ?? '');
        final received = DateTime.tryParse(
          data['receivedAt']?.toString() ?? '',
        );
        final hasFix = data['hasFix'] != false;
        final lat = (data['latitude'] as num).toDouble();
        final lng = (data['longitude'] as num).toDouble();
        final speed = (data['speed'] as num).toDouble();
        final heading = (data['heading'] as num).toDouble();
        final battery = (data['battery'] as num).toInt();
        final signal = (data['signal'] as num).toInt();

        final idx = _devices.indexWhere((d) => d.deviceUuid == devUuid);
        if (idx != -1) {
          if (battery <= 15 && battery > 0) {
            _checkLowBatteryAlert(_devices[idx], battery);
          }
          _devices[idx].updateTelemetry(
            lat: lat,
            lng: lng,
            spd: speed,
            hdg: heading,
            bat: battery,
            sig: signal,
            ts: ts,
            receivedAt: received,
            hasFix: hasFix,
          );
          if (_selectedDevice?.deviceUuid == devUuid) {
            _selectedDevice!.updateTelemetry(
              lat: lat,
              lng: lng,
              spd: speed,
              hdg: heading,
              bat: battery,
              sig: signal,
              ts: ts,
              receivedAt: received,
              hasFix: hasFix,
            );
          }
          notifyListeners();
        }
      }
    } catch (e) {
      // Ignore
    }
  }

  Future<void> fetchHistory(
    String token,
    String deviceId, {
    DateTime? from,
    DateTime? to,
    bool append = false,
  }) async {
    if (append && (_historyDevice != deviceId || historyCursor == null)) return;
    if (!append) {
      _historyDevice = deviceId;
      _historyFrom = from ?? DateTime.now().subtract(const Duration(days: 1));
      _historyTo = to ?? DateTime.now();
      historyCursor = null;
    }
    final generation = _generation;
    _isLoadingHistory = true;
    historyError = null;
    historyTruncated = false;
    notifyListeners();

    try {
      final res = await ApiClient.instance.get(
        Uri.parse('$baseUrl/trackers/$deviceId/history').replace(
          queryParameters: {
            'from': _historyFrom!.toUtc().toIso8601String(),
            'to': _historyTo!.toUtc().toIso8601String(),
            'limit': '1000',
            if (append && historyCursor != null) 'cursor': historyCursor!,
          },
        ),
        headers: {'Authorization': 'Bearer $token'},
      );
      if (generation != _generation || _disposed) return;
      if (!append) _historyFixes = [];
      if (res.statusCode == 200) {
        final data = jsonDecode(res.body);
        historyTruncated = data['truncated'] == true;
        historyCursor = (data['nextCursor'] as String?)?.isNotEmpty == true
            ? data['nextCursor']
            : null;
        final List list = data['history'] ?? [];
        final page = list.map((item) => LocationFix.fromJson(item)).toList();
        _historyFixes = append ? [..._historyFixes, ...page] : page;
      } else {
        historyError =
            'Unable to load history. Reload your devices and try again.';
      }
    } catch (e) {
      if (generation != _generation || _disposed) return;
      if (!append) _historyFixes = [];
      historyError = 'Unable to load history. Check your connection.';
    }

    _isLoadingHistory = false;
    notifyListeners();
  }

  Future<String?> requestLock(
    String token,
    TrackerDevice device,
    bool locked,
  ) async {
    final generation = _generation;
    try {
      final response = await ApiClient.instance.post(
        Uri.parse('$baseUrl/trackers/${device.id}/commands'),
        headers: {
          'Authorization': 'Bearer $token',
          'Content-Type': 'application/json',
        },
        body: jsonEncode({'locked': locked}),
      );
      if (generation != _generation || _disposed) return 'Account changed.';
      final data = jsonDecode(response.body);
      if (response.statusCode != 202) {
        return data['error'] ?? 'Unable to send request.';
      }
      device.latestCommand = DeviceCommand.fromJson(
        Map<String, dynamic>.from(data['command']),
      );
      notifyListeners();
      return null;
    } catch (_) {
      return 'Unable to connect. Check your connection and try again.';
    }
  }

  /// Polls only this device's command history while a lock request is pending.
  Future<void> refreshDeviceCommands(String token, TrackerDevice device) async {
    final generation = _generation;
    try {
      final res = await _api.get(
        Uri.parse('$baseUrl/trackers/${device.id}/commands'),
        headers: {'Authorization': 'Bearer $token'},
      );
      if (generation != _generation || _disposed || res.statusCode != 200) {
        return;
      }
      final data = jsonDecode(res.body);
      final commands = data['commands'];
      if (commands is! List || commands.isEmpty) return;
      final next = DeviceCommand.fromJson(
        Map<String, dynamic>.from(commands.first),
      );
      device.latestCommand = next;
      if (next.status == 'SUCCEEDED') {
        device.locked = next.desiredLocked;
      }
      notifyListeners();
    } catch (_) {}
  }

  void _checkLowBatteryAlert(TrackerDevice device, int battery) {
    if (onLowBatteryAlert == null) return;
    final last = _lastBatteryAlert[device.deviceUuid];
    final now = DateTime.now();
    if (last == null || now.difference(last) > const Duration(minutes: 15)) {
      _lastBatteryAlert[device.deviceUuid] = now;
      onLowBatteryAlert!(device, battery);
    }
  }

  @override
  void dispose() {
    _disposed = true;
    reset();
    super.dispose();
  }
}
