import 'package:flutter/foundation.dart';

class ApiConfig {
  // Debug builds target the Android emulator gateway; releases use the public service.
  // Override API_BASE_URL explicitly for simulators, physical devices or staging.
  static const String _baseUrl = String.fromEnvironment(
    'API_BASE_URL',
    defaultValue: kReleaseMode
        ? 'https://track.rupra.co.ke/api/v1'
        : 'http://10.0.2.2:8080/api/v1',
  );

  static String get baseUrl {
    if (kReleaseMode && Uri.parse(_baseUrl).scheme != 'https') {
      throw StateError('Release builds require an HTTPS API_BASE_URL');
    }
    return _baseUrl;
  }

  static String get wsUrl => baseUrl
      .replaceFirst(RegExp(r'^https'), 'wss')
      .replaceFirst(RegExp(r'^http'), 'ws')
      .replaceFirst(RegExp(r'/api/v1/?$'), '/ws');

  static const String googleClientId = String.fromEnvironment(
    'GOOGLE_CLIENT_ID',
  );

  static const String cartoApiKey = String.fromEnvironment(
    'CARTO_API_KEY',
    defaultValue: 'cb1_4n2f_1_8894f097148d757ccd2daec5',
  );
}
