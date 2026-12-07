import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import 'providers/auth_provider.dart';
import 'providers/tracking_provider.dart';
import 'screens/app_unlock_screen.dart';
import 'screens/login_screen.dart';
import 'screens/main_navigation_screen.dart';
import 'screens/otp_verification_screen.dart';
import 'screens/pin_setup_screen.dart';
import 'screens/account_activation_screen.dart';

void main() {
  WidgetsFlutterBinding.ensureInitialized();
  runApp(const SimcomtrackApp());
}

class SimcomtrackApp extends StatefulWidget {
  const SimcomtrackApp({super.key});

  @override
  State<SimcomtrackApp> createState() => _SimcomtrackAppState();
}

class _SimcomtrackAppState extends State<SimcomtrackApp>
    with WidgetsBindingObserver {
  bool _isAppLocked = true;
  String? _activeAccount;
  DateTime? _lastPausedTime;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.paused) {
      _lastPausedTime = DateTime.now();
    } else if (state == AppLifecycleState.resumed) {
      final pausedAt = _lastPausedTime;
      _lastPausedTime = null;
      if (pausedAt != null && !_isAppLocked) {
        final elapsed = DateTime.now().difference(pausedAt);
        // Lock app if backgrounded for more than 45 seconds
        if (elapsed.inSeconds > 45) {
          setState(() {
            _isAppLocked = true;
          });
        }
      }
    }
  }

  void _onUnlocked() {
    _lastPausedTime = null;
    setState(() {
      _isAppLocked = false;
    });
  }

  @override
  Widget build(BuildContext context) {
    return MultiProvider(
      providers: [
        ChangeNotifierProvider(create: (_) => AuthProvider()),
        ChangeNotifierProxyProvider<AuthProvider, TrackingProvider>(
          create: (_) => TrackingProvider(),
          update: (_, auth, tracking) {
            tracking!.bindSession(auth.userId, isAdmin: auth.isAdmin);
            return tracking;
          },
        ),
      ],
      child: Consumer<AuthProvider>(
        builder: (context, auth, _) {
          if (_activeAccount != auth.userId) {
            _activeAccount = auth.userId;
            _isAppLocked = true;
          }
          return MaterialApp(
            key: ValueKey(auth.userId),
            title: 'SIMCOMTRACK Telemetry Platform',
            debugShowCheckedModeBanner: false,
            themeMode: ThemeMode.system,
            theme: _theme(Brightness.light),
            darkTheme: _theme(Brightness.dark),
            home: _buildRoot(auth),
          );
        },
      ),
    );
  }

  Widget _buildRoot(AuthProvider auth) {
    if (auth.initializing) {
      return const Scaffold(body: Center(child: CircularProgressIndicator()));
    }
    switch (auth.status) {
      case AuthStatus.restoreUnavailable:
        return Scaffold(
          body: SafeArea(
            child: Center(
              child: Padding(
                padding: const EdgeInsets.all(28),
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    const Icon(Icons.cloud_off_outlined, size: 44),
                    const SizedBox(height: 20),
                    const Text(
                      'Unable to connect',
                      style: TextStyle(fontSize: 24),
                    ),
                    const SizedBox(height: 12),
                    const Text(
                      'Your saved sign-in is still on this device. Check your connection and try again.',
                      textAlign: TextAlign.center,
                    ),
                    const SizedBox(height: 24),
                    FilledButton(
                      onPressed: auth.retryRestore,
                      child: const Text('Try again'),
                    ),
                    TextButton(
                      onPressed: auth.logout,
                      child: const Text('Use another account'),
                    ),
                  ],
                ),
              ),
            ),
          ),
        );

      case AuthStatus.mfaRequired:
        return const OtpVerificationScreen();

      case AuthStatus.activationRequired:
        return const AccountActivationScreen();

      case AuthStatus.pinSetupRequired:
        return PinSetupScreen(
          onComplete: () {
            setState(() => _isAppLocked = false);
          },
        );

      case AuthStatus.sessionTerminated:
        return const SessionTerminatedView();

      case AuthStatus.authenticated:
        if (_isAppLocked) {
          return AppUnlockScreen(onUnlocked: _onUnlocked);
        }
        return MainNavigationScreen(key: ValueKey(auth.userId));

      case AuthStatus.unauthenticated:
        return const LoginScreen();
    }
  }
}

class SessionTerminatedView extends StatelessWidget {
  const SessionTerminatedView({super.key});

  @override
  Widget build(BuildContext context) {
    final auth = Provider.of<AuthProvider>(context, listen: false);

    return Scaffold(
      backgroundColor: const Color(0xFF13241E),
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 32),
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Container(
                width: 80,
                height: 80,
                decoration: BoxDecoration(
                  color: Colors.redAccent.withValues(alpha: 0.15),
                  shape: BoxShape.circle,
                  border: Border.all(
                    color: Colors.redAccent.withValues(alpha: 0.4),
                  ),
                ),
                child: const Icon(
                  Icons.devices_other,
                  color: Colors.redAccent,
                  size: 40,
                ),
              ),
              const SizedBox(height: 24),
              const Text(
                'Signed Out On This Device',
                style: TextStyle(
                  fontSize: 22,
                  fontWeight: FontWeight.bold,
                  color: Colors.white,
                ),
              ),
              const SizedBox(height: 12),
              const Text(
                'Your session expired or access was revoked. Sign in again to continue.',
                textAlign: TextAlign.center,
                style: TextStyle(
                  fontSize: 14,
                  color: Colors.white70,
                  height: 1.4,
                ),
              ),
              const SizedBox(height: 36),
              ElevatedButton(
                onPressed: () => auth.logout(),
                style: ElevatedButton.styleFrom(
                  backgroundColor: const Color(0xFF6BC3A4),
                  foregroundColor: Colors.black,
                  minimumSize: const Size(double.infinity, 50),
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(12),
                  ),
                ),
                child: const Text(
                  'Return to Sign In',
                  style: TextStyle(fontSize: 16, fontWeight: FontWeight.bold),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

ThemeData _theme(Brightness brightness) {
  final colors = ColorScheme.fromSeed(
    seedColor: const Color(0xFF176B54),
    brightness: brightness,
  );
  return ThemeData(
    useMaterial3: true,
    brightness: brightness,
    colorScheme: colors,
    scaffoldBackgroundColor: brightness == Brightness.light
        ? const Color(0xFFF5F7F4)
        : const Color(0xFF13241E),
    cardTheme: CardThemeData(
      color: colors.surface,
      elevation: 0,
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(18),
        side: BorderSide(color: colors.outlineVariant.withValues(alpha: .45)),
      ),
    ),
    inputDecorationTheme: InputDecorationTheme(
      filled: true,
      fillColor: colors.surface,
      border: OutlineInputBorder(
        borderRadius: BorderRadius.circular(12),
        borderSide: BorderSide(color: colors.outlineVariant),
      ),
      enabledBorder: OutlineInputBorder(
        borderRadius: BorderRadius.circular(12),
        borderSide: BorderSide(color: colors.outlineVariant),
      ),
      contentPadding: const EdgeInsets.all(16),
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(
        padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 16),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
      ),
    ),
    navigationBarTheme: NavigationBarThemeData(
      backgroundColor: colors.surface,
      indicatorColor: colors.primaryContainer,
      labelTextStyle: WidgetStateProperty.all(const TextStyle(fontSize: 10)),
    ),
  );
}
