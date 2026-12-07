import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import '../models/device.dart';
import '../providers/auth_provider.dart';
import '../providers/tracking_provider.dart';
import 'home_summary_tab.dart';
import 'fleet_map_tab.dart';
import 'device_focus_tab.dart';
import 'settings_tab.dart';

class MainNavigationScreen extends StatefulWidget {
  const MainNavigationScreen({super.key});
  @override
  State<MainNavigationScreen> createState() => _MainNavigationScreenState();
}

class _MainNavigationScreenState extends State<MainNavigationScreen>
    with WidgetsBindingObserver {
  int _tab = 0;
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      final auth = context.read<AuthProvider>();
      final tracking = context.read<TrackingProvider>();
      tracking.onSessionTerminated = (_) => auth.handleSessionTerminated();
      tracking.onLowBatteryAlert = (device, battery) {
        if (!mounted) return;
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            behavior: SnackBarBehavior.floating,
            backgroundColor: const Color(0xFFDC2626),
            content: Row(
              children: [
                const Icon(Icons.battery_alert, color: Colors.white),
                const SizedBox(width: 12),
                Expanded(
                  child: Text(
                    'Low Battery Warning: ${device.name.isNotEmpty ? device.name : (device.serialNumber.isNotEmpty ? device.serialNumber : device.deviceUuid)} is at $battery%!',
                    style: const TextStyle(fontWeight: FontWeight.w600, color: Colors.white),
                  ),
                ),
              ],
            ),
            duration: const Duration(seconds: 5),
          ),
        );
      };
      tracking.onSecurityAlert = (title, message) {
        if (!mounted) return;
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            behavior: SnackBarBehavior.floating,
            backgroundColor: const Color(0xFFB91C1C),
            content: Row(
              children: [
                const Icon(Icons.warning_amber_rounded, color: Colors.white),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        title,
                        style: const TextStyle(fontWeight: FontWeight.bold, color: Colors.white),
                      ),
                      Text(
                        message,
                        style: const TextStyle(color: Colors.white70, fontSize: 12),
                      ),
                    ],
                  ),
                ),
              ],
            ),
            duration: const Duration(seconds: 6),
          ),
        );
      };
      if (auth.token != null) {
        tracking.connectWebSocket(auth.token!, isAdmin: auth.isAdmin);
      }
    });
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      final auth = context.read<AuthProvider>();
      if (auth.token != null) {
        context.read<TrackingProvider>().connectWebSocket(
          auth.token!,
          isAdmin: auth.isAdmin,
        );
      }
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  void _navigate(int tab, TrackerDevice? device) {
    if (device != null) context.read<TrackingProvider>().selectDevice(device);
    setState(() => _tab = tab);
  }

  @override
  Widget build(BuildContext context) {
    final tracking = context.watch<TrackingProvider>();
    final pages = [
      HomeSummaryTab(onNavigate: _navigate),
      FleetMapTab(onFocusDevice: _navigate),
      DeviceFocusTab(
        focusedDevice: tracking.selectedDevice,
        onNavigate: _navigate,
      ),
      SettingsTab(focusedDevice: tracking.selectedDevice),
    ];
    const destinations = [
      NavigationDestination(
        icon: Icon(Icons.dashboard_outlined),
        selectedIcon: Icon(Icons.dashboard),
        label: 'Overview',
      ),
      NavigationDestination(
        icon: Icon(Icons.map_outlined),
        selectedIcon: Icon(Icons.map),
        label: 'Live map',
      ),
      NavigationDestination(
        icon: Icon(Icons.laptop_mac_outlined),
        selectedIcon: Icon(Icons.laptop_mac),
        label: 'Device',
      ),
      NavigationDestination(
        icon: Icon(Icons.person_outline),
        selectedIcon: Icon(Icons.person),
        label: 'Account',
      ),
    ];
    return Scaffold(
      body: SafeArea(child: pages[_tab]),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _tab,
        onDestinationSelected: (i) => setState(() => _tab = i),
        destinations: destinations,
      ),
    );
  }
}
