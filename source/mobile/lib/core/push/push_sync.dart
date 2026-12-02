import 'dart:async';

import 'package:firebase_messaging/firebase_messaging.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../session/session_controller.dart';
import 'inbox.dart';
import 'push_notice.dart';
import 'push_registrar.dart';

/// Mendaftarkan token push otomatis setiap sesi masuk / pindah cabang / aplikasi kembali ke layar. Tidak punya tampilan.
class PushSync extends ConsumerStatefulWidget {
  const PushSync({super.key, required this.child});
  final Widget child;

  @override
  ConsumerState<PushSync> createState() => _PushSyncState();
}

class _PushSyncState extends ConsumerState<PushSync>
    with WidgetsBindingObserver {
  StreamSubscription<RemoteMessage>? _msgSub;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    ref.listenManual<SessionState>(
      sessionProvider,
      (_, _) => _sync(),
      fireImmediately: true,
    );
    if (PushRegistrar.instance.available) {
      _msgSub = FirebaseMessaging.onMessage.listen((m) {
        if (!mounted) return;
        ref.invalidate(inboxProvider);
        showPushNotice(ScaffoldMessenger.of(context), m);
      });
    }
  }

  @override
  void dispose() {
    _msgSub?.cancel();
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) _sync();
  }

  void _sync() {
    ref.invalidate(inboxProvider);
    final s = ref.read(sessionProvider);
    if (s is! SessionSignedIn) return;
    PushRegistrar.instance.sync(
      ref.read(apiClientProvider),
      scope: '${s.profile.user.id}|${s.profile.outlet.id}',
    );
  }

  @override
  Widget build(BuildContext context) => widget.child;
}
