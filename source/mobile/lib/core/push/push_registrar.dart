import 'dart:async';

import 'package:firebase_core/firebase_core.dart';
import 'package:firebase_messaging/firebase_messaging.dart';

import '../api/api_client.dart';

/// Token push (FCM) perangkat ini, didaftarkan ke server OTOMATIS (tanpa tindakan kasir) per pengguna + cabang:
/// setelah login / pindah cabang / aplikasi dibuka, dan saat token FCM berganti. Dihapus saat logout.
/// Tanpa Firebase (belum diinisialisasi, mis. di test) semuanya diam-diam tidak berbuat apa-apa.
class PushRegistrar {
  PushRegistrar._();
  static final instance = PushRegistrar._();

  String? _token;
  String?
  _sentKey; // "<token>|<pengguna>|<cabang>" terakhir yang sukses dikirim
  StreamSubscription<String>? _refreshSub;

  bool get available {
    try {
      return Firebase.apps.isNotEmpty;
    } catch (_) {
      return false;
    }
  }

  /// Daftarkan (atau perbarui) token untuk sesi ini. [scope] = pengguna+cabang aktif. Gagal (offline dsb.) diulang pada
  /// pembukaan berikutnya; tidak pernah mengganggu kasir.
  Future<void> sync(ApiClient api, {required String scope}) async {
    if (!available) return;
    try {
      final m = FirebaseMessaging.instance;
      await m.requestPermission(); // Android 13+: dialog izin notifikasi sistem sekali
      // ignore: deprecated_member_use - token FCM klasik (yang dipakai server HTTP v1); API FID baru belum dipakai
      final t = await m.getToken();
      if (t == null || t.isEmpty) return;
      _token = t;
      // ignore: deprecated_member_use
      _refreshSub ??= m.onTokenRefresh.listen((n) {
        _token = n;
        unawaited(_send(api, n, _scope ?? scope));
      });
      _scope = scope;
      await _send(api, t, scope);
    } catch (_) {
      // Tanpa izin / tanpa Google Play Services / jaringan putus: dicoba lagi nanti.
    }
  }

  String? _scope;

  Future<void> _send(ApiClient api, String token, String scope) async {
    final key = '$token|$scope';
    if (_sentKey == key) return;
    try {
      await api.dio.put<void>('/push/token', data: {'token': token});
      _sentKey = key;
    } catch (_) {
      _sentKey = null;
    }
  }

  /// Dipanggil sebelum logout (sesi masih berlaku): cabut token di server lalu minta token baru untuk pengguna berikutnya.
  Future<void> unregister(ApiClient api) async {
    final t = _token;
    _sentKey = null;
    _scope = null;
    if (!available || t == null) return;
    try {
      await api.dio.delete<void>('/push/token', data: {'token': t});
    } catch (_) {}
    try {
      // ignore: deprecated_member_use
      await FirebaseMessaging.instance.deleteToken();
    } catch (_) {}
    _token = null;
  }
}
