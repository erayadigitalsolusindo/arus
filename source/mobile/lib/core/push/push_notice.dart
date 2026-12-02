import 'package:firebase_messaging/firebase_messaging.dart';
import 'package:flutter/material.dart';

/// Pesan push dari Platform Admin yang tiba saat aplikasi terbuka (sistem tidak menampilkannya sendiri): banner di atas layar
/// sesuai tingkat — alert (merah, tetap sampai ditutup), warning (kuning), info (biru, hilang sendiri).
void showPushNotice(ScaffoldMessengerState messenger, RemoteMessage m) {
  final n = m.notification;
  if (n == null || (n.title ?? '').isEmpty && (n.body ?? '').isEmpty) return;
  final sev = m.data['severity'];
  if (m.data['type'] != 'platform_notice') return;
  final (Color bg, Color fg, IconData icon) = switch (sev) {
    'alert' => (const Color(0xFFFDECEC), const Color(0xFFB42318), Icons.error),
    'warning' => (
      const Color(0xFFFFF4D6),
      const Color(0xFF8A5A00),
      Icons.warning_amber,
    ),
    _ => (const Color(0xFFE6F0FF), const Color(0xFF175CD3), Icons.info),
  };
  messenger.clearMaterialBanners();
  messenger.showMaterialBanner(
    MaterialBanner(
      backgroundColor: bg,
      leading: Icon(icon, color: fg),
      content: Text(
        [n.title, n.body].where((e) => e != null && e.isNotEmpty).join('\n'),
        style: TextStyle(color: fg, fontWeight: FontWeight.w600),
      ),
      actions: [
        TextButton(
          onPressed: messenger.hideCurrentMaterialBanner,
          child: Text('OK', style: TextStyle(color: fg)),
        ),
      ],
    ),
  );
  if (sev != 'alert') {
    Future.delayed(const Duration(seconds: 8), () {
      try {
        messenger.hideCurrentMaterialBanner();
      } catch (_) {}
    });
  }
}
