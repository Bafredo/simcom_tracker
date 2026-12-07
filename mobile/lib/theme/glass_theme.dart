import 'dart:ui';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

class GlassTheme {
  static bool isDark(BuildContext context) {
    return Theme.of(context).brightness == Brightness.dark;
  }

  // Adaptive Status Bar overlay style
  static SystemUiOverlayStyle systemUiStyle(BuildContext context) {
    final dark = isDark(context);
    return SystemUiOverlayStyle(
      statusBarColor: Colors.transparent,
      statusBarIconBrightness: dark ? Brightness.light : Brightness.dark,
      statusBarBrightness: dark ? Brightness.dark : Brightness.light,
      systemNavigationBarColor: dark ? Colors.black : const Color(0xFFF2F2F7),
      systemNavigationBarIconBrightness: dark
          ? Brightness.light
          : Brightness.dark,
    );
  }

  // Monochrome Black, White, and Transparent Glass Gradients
  static LinearGradient glassGradient(BuildContext context) {
    final dark = isDark(context);
    return LinearGradient(
      begin: Alignment.topLeft,
      end: Alignment.bottomRight,
      colors: dark
          ? [
              const Color(0xFF1E1E1E).withValues(alpha: 0.75),
              const Color(0xFF121212).withValues(alpha: 0.60),
            ]
          : [
              Colors.white.withValues(alpha: 0.90),
              const Color(0xFFE5E5EA).withValues(alpha: 0.70),
            ],
    );
  }

  static Color borderColor(BuildContext context) {
    return isDark(context)
        ? Colors.white.withValues(alpha: 0.14)
        : Colors.black.withValues(alpha: 0.12);
  }

  static Color cardBg(BuildContext context) {
    return isDark(context)
        ? const Color(0xFF1C1C1E).withValues(alpha: 0.70)
        : Colors.white.withValues(alpha: 0.85);
  }

  static Color textColor(BuildContext context) {
    return isDark(context) ? Colors.white : const Color(0xFF000000);
  }

  static Color subtitleColor(BuildContext context) {
    return isDark(context) ? const Color(0xFF8E8E93) : const Color(0xFF555559);
  }

  static Color primaryAccent(BuildContext context) {
    return isDark(context) ? Colors.white : const Color(0xFF000000);
  }

  static Color secondaryAccent(BuildContext context) {
    return isDark(context) ? const Color(0xFFE5E5EA) : const Color(0xFF2C2C2E);
  }

  // High-Contrast Adaptive Green (Bright Accent in Dark Mode, Deep Emerald Green in Light Mode)
  static Color statusGreen(BuildContext context) {
    return isDark(context) ? const Color(0xFF34C759) : const Color(0xFF15803D);
  }

  static Color statusGreenBg(BuildContext context) {
    return isDark(context)
        ? const Color(0xFF34C759).withValues(alpha: 0.20)
        : const Color(0xFF166534).withValues(alpha: 0.15);
  }

  // Adaptive Amber & Red
  static Color statusAmber(BuildContext context) {
    return isDark(context) ? Colors.amber : const Color(0xFFB45309);
  }

  static Color statusRed(BuildContext context) {
    return isDark(context) ? Colors.redAccent : const Color(0xFFDC2626);
  }
}

class GlassContainer extends StatelessWidget {
  final Widget child;
  final double borderRadius;
  final EdgeInsetsGeometry padding;
  final EdgeInsetsGeometry margin;
  final double blur;
  final VoidCallback? onTap;

  const GlassContainer({
    super.key,
    required this.child,
    this.borderRadius = 20,
    this.padding = const EdgeInsets.all(16),
    this.margin = EdgeInsets.zero,
    this.blur = 15,
    this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    final containerWidget = Container(
      margin: margin,
      child: ClipRRect(
        borderRadius: BorderRadius.circular(borderRadius),
        child: BackdropFilter(
          filter: ImageFilter.blur(sigmaX: blur, sigmaY: blur),
          child: Container(
            padding: padding,
            decoration: BoxDecoration(
              gradient: GlassTheme.glassGradient(context),
              borderRadius: BorderRadius.circular(borderRadius),
              border: Border.all(
                color: GlassTheme.borderColor(context),
                width: 1.0,
              ),
              boxShadow: [
                BoxShadow(
                  color: GlassTheme.isDark(context)
                      ? Colors.black.withValues(alpha: 0.35)
                      : Colors.black.withValues(alpha: 0.06),
                  blurRadius: 20,
                  offset: const Offset(0, 8),
                ),
              ],
            ),
            child: child,
          ),
        ),
      ),
    );

    if (onTap != null) {
      return GestureDetector(onTap: onTap, child: containerWidget);
    }

    return containerWidget;
  }
}
