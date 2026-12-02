import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/api_client.dart';
import '../api/api_error.dart';
import '../config/server_url.dart';
import '../push/push_registrar.dart';
import '../update/device_identity.dart';
import 'session_models.dart';
import 'token_store.dart';

final tokenStoreProvider = Provider<TokenStore>((ref) => SecureTokenStore());

final apiClientProvider = Provider<ApiClient>((ref) {
  final client = ApiClient(
    tokens: ref.watch(tokenStoreProvider),
    baseUrl: ref.read(serverUrlProvider),
    onSessionExpired: () => ref.read(sessionProvider.notifier).expire(),
  );
  ref.listen<String>(serverUrlProvider, (_, url) => client.setBaseUrl(url));
  return client;
});

/// Status sesi untuk router: [booting] saat memulihkan dari penyimpanan, lalu [signedOut] / [signedIn].
sealed class SessionState {
  const SessionState();
}

class SessionBooting extends SessionState {
  const SessionBooting();
}

class SessionSignedOut extends SessionState {
  const SessionSignedOut({this.expired = false});

  /// true = sesi berakhir di tengah pemakaian (bukan keluar manual) → login menampilkan pemberitahuan.
  final bool expired;
}

class SessionSignedIn extends SessionState {
  const SessionSignedIn(this.profile);

  final Profile profile;
}

final sessionProvider = NotifierProvider<SessionController, SessionState>(
  SessionController.new,
);

class SessionController extends Notifier<SessionState> {
  @override
  SessionState build() {
    Future.microtask(_restore);
    return const SessionBooting();
  }

  ApiClient get _api => ref.read(apiClientProvider);

  Future<void> _restore() async {
    _api.setDeviceHeaders(await ref.read(deviceIdentityProvider.future));
    try {
      final s = await _api.restore();
      state = s == null ? const SessionSignedOut() : SessionSignedIn(s.profile);
    } on ApiError {
      // Server tidak terjangkau saat dibuka: token tetap tersimpan, minta masuk ulang tanpa menghapusnya.
      state = const SessionSignedOut();
    }
  }

  Future<void> login({
    required String email,
    required String password,
    required bool remember,
  }) async {
    final s = await _api.login(
      email: email,
      password: password,
      remember: remember,
    );
    state = SessionSignedIn(s.profile);
  }

  Future<void> loginMfa({required String token, required String code}) async {
    final s = await _api.loginMfa(token: token, code: code);
    state = SessionSignedIn(s.profile);
  }

  Future<void> googleLogin({
    required String idToken,
    required bool remember,
    String provider = 'google',
  }) async {
    final s = await _api.googleLogin(
      idToken: idToken,
      remember: remember,
      provider: provider,
    );
    state = SessionSignedIn(s.profile);
  }

  Future<void> googleRegister({
    required String idToken,
    required String businessName,
    required String outletName,
    required String phone,
    String provider = 'google',
  }) async {
    final s = await _api.googleRegister(
      provider: provider,
      idToken: idToken,
      businessName: businessName,
      outletName: outletName,
      phone: phone,
    );
    state = SessionSignedIn(s.profile);
  }

  Future<void> switchOutlet(
    String outletId, {
    bool pos = false,
    String? approvalUserId,
    String? pin,
  }) async {
    final s = await _api.switchOutlet(
      outletId,
      pos: pos,
      approvalUserId: approvalUserId,
      pin: pin,
    );
    state = SessionSignedIn(s.profile);
  }

  /// Nama pengguna berubah dari halaman Profil: sapaan di beranda ikut berganti tanpa login ulang.
  void renameUser(String name) {
    final s = state;
    if (s is! SessionSignedIn) return;
    final p = s.profile;
    state = SessionSignedIn(
      Profile(
        user: Identity(
          id: p.user.id,
          name: name,
          code: p.user.code,
          email: p.user.email,
        ),
        tenant: p.tenant,
        outlet: p.outlet,
        permissions: p.permissions,
        emailVerified: p.emailVerified,
      ),
    );
  }

  Future<void> logout() async {
    await PushRegistrar.instance.unregister(
      _api,
    ); // sesi masih berlaku: cabut token push perangkat ini
    await _api.offline();
    await _api.logout();
    state = const SessionSignedOut();
  }

  /// Dipanggil klien API saat refresh token ditolak.
  void expire() => state = const SessionSignedOut(expired: true);
}
