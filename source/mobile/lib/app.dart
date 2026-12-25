import 'package:flutter/material.dart';
import 'package:flutter/services.dart' show appFlavor;
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import 'core/locale/locale_controller.dart';
import 'core/push/push_sync.dart';
import 'core/session/presence_beacon.dart';
import 'core/session/session_controller.dart';
import 'core/theme/app_theme.dart';
import 'core/theme/text_scale_controller.dart';
import 'core/theme/theme_controller.dart';
import 'core/update/play_update_gate.dart';
import 'core/update/update_gate.dart';
import 'features/auth/login_page.dart';
import 'features/pos/pos_page.dart';
import 'features/waiter/waiter_page.dart';
import 'l10n/gen/app_localizations.dart';
import 'shell/home_page.dart';

/// Router mengikuti status sesi: booting → splash, keluar → /login, masuk → / (akun "hanya kasir" langsung ke
/// /kasir, akun pelayan ke /pelayan).
final routerProvider = Provider<GoRouter>((ref) {
  final refresh = ValueNotifier<int>(0);
  ref.listen(sessionProvider, (_, _) => refresh.value++);
  ref.onDispose(refresh.dispose);

  return GoRouter(
    refreshListenable: refresh,
    initialLocation: '/',
    redirect: (context, state) {
      final s = ref.read(sessionProvider);
      final at = state.matchedLocation;
      if (s is SessionBooting) return at == '/splash' ? null : '/splash';
      if (s is SessionSignedOut) return at == '/login' ? null : '/login';
      final p = (s as SessionSignedIn).profile.permissions;
      final only = p.posOnly
          ? '/kasir'
          : p.waiterOnly
          ? '/pelayan'
          : null;
      if (at == '/login' || at == '/splash') return only ?? '/';
      if (only != null && at != only) return only;
      return null;
    },
    routes: [
      GoRoute(
        path: '/splash',
        builder: (_, _) =>
            const Scaffold(body: Center(child: CircularProgressIndicator())),
      ),
      GoRoute(path: '/login', builder: (_, _) => const LoginPage()),
      GoRoute(path: '/', builder: (_, _) => const HomePage()),
      GoRoute(path: '/kasir', builder: (_, _) => const PosPage()),
      GoRoute(path: '/pelayan', builder: (_, _) => const WaiterPage()),
    ],
  );
});

class ArusApp extends ConsumerWidget {
  const ArusApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return MaterialApp.router(
      onGenerateTitle: (c) => AppLocalizations.of(c).appName,
      theme: buildTheme(Brightness.light),
      darkTheme: buildTheme(Brightness.dark),
      themeMode: ref.watch(themeModeProvider),
      locale: ref.watch(localeProvider),
      routerConfig: ref.watch(routerProvider),
      builder: (context, child) {
        final mq = MediaQuery.of(context);
        final user = ref.watch(textScaleProvider);
        return MediaQuery(
          data: mq.copyWith(textScaler: _ScaledBy(mq.textScaler, user)),
          // Play Store melarang aplikasi memperbarui diri di luar Play → flavor 'play' memakai In-App Update Play (bukan UpdateGate).
          child: appFlavor == 'play'
              ? PlayUpdateGate(
                  child: PresenceBeacon(child: PushSync(child: child!)),
                )
              : UpdateGate(
                  child: PresenceBeacon(child: PushSync(child: child!)),
                ),
        );
      },
      localizationsDelegates: const [
        AppLocalizations.delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
      ],
      supportedLocales: AppLocalizations.supportedLocales,
      // Bahasa HP; selain id/en jatuh ke Indonesia (bahasa sumber, sama dengan web).
      localeResolutionCallback: (locale, supported) => supported.firstWhere(
        (s) => s.languageCode == locale?.languageCode,
        orElse: () => const Locale('id'),
      ),
      debugShowCheckedModeBanner: false,
    );
  }
}

/// Mengalikan skala font sistem HP dengan pilihan pengguna di aplikasi.
class _ScaledBy extends TextScaler {
  const _ScaledBy(this.base, this.factor);

  final TextScaler base;
  final double factor;

  @override
  double scale(double fontSize) => base.scale(fontSize) * factor;

  @override
  double get textScaleFactor => scale(1);

  @override
  TextScaler clamp({
    double minScaleFactor = 0,
    double maxScaleFactor = double.infinity,
  }) => TextScaler.linear(scale(1).clamp(minScaleFactor, maxScaleFactor));

  @override
  bool operator ==(Object other) =>
      other is _ScaledBy && other.base == base && other.factor == factor;

  @override
  int get hashCode => Object.hash(base, factor);
}
