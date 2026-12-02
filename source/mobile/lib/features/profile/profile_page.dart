import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/api/api_error.dart';
import '../../core/session/session_controller.dart';
import '../../core/theme/app_theme.dart';
import '../../l10n/gen/app_localizations.dart';

/// Profil pribadi (setara halaman Profil di web, tanpa foto/banner, 2FA, dan riwayat aktivitas): ubah informasi,
/// ganti kata sandi, dan atur PIN Penyetuju bila akun berhak menyetujui. Semua operasi hanya pada akun sendiri
/// (server memakai id dari token).
Future<void> showProfilePage(BuildContext context) =>
    Navigator.of(context)
        .push<void>(MaterialPageRoute(builder: (_) => const ProfilePage()));

class ProfilePage extends ConsumerStatefulWidget {
  const ProfilePage({super.key});

  @override
  ConsumerState<ProfilePage> createState() => _ProfilePageState();
}

class _ProfilePageState extends ConsumerState<ProfilePage> {
  Dio get _dio => ref.read(apiClientProvider).dio;

  bool _loading = true;
  ApiError? _loadError;
  Map<String, dynamic> _p = {};

  final _name = TextEditingController();
  final _phone = TextEditingController();
  final _job = TextEditingController();
  final _loc = TextEditingController();
  final _bio = TextEditingController();
  bool _infoBusy = false;
  String? _infoMsg;
  bool _infoOk = false;

  final _cur = TextEditingController();
  final _new = TextEditingController();
  final _new2 = TextEditingController();
  bool _pwBusy = false;
  String? _pwMsg;
  bool _pwOk = false;

  // null = bukan penyetuju (server menolak) → bagian PIN disembunyikan.
  bool? _hasPin;
  final _pinPw = TextEditingController();
  final _pin = TextEditingController();
  final _pin2 = TextEditingController();
  bool _pinBusy = false;
  String? _pinMsg;
  bool _pinOk = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    for (final c in [
      _name,
      _phone,
      _job,
      _loc,
      _bio,
      _cur,
      _new,
      _new2,
      _pinPw,
      _pin,
      _pin2,
    ]) {
      c.dispose();
    }
    super.dispose();
  }

  void _fill(Map<String, dynamic> p) {
    _p = p;
    _name.text = '${p['name'] ?? ''}';
    _phone.text = '${p['phone'] ?? ''}';
    _job.text = '${p['job_title'] ?? ''}';
    _loc.text = '${p['location'] ?? ''}';
    _bio.text = '${p['bio'] ?? ''}';
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _loadError = null;
    });
    try {
      _fill((await _dio.get<Map<String, dynamic>>('/profile/')).data!);
    } on DioException catch (e) {
      _loadError = ApiError.fromDio(e);
    }
    try {
      final r = await _dio.get<Map<String, dynamic>>('/approvals/pin');
      _hasPin = r.data!['has_pin'] == true;
    } on DioException {
      _hasPin = null;
    }
    if (mounted) setState(() => _loading = false);
  }

  String _msg(ApiError e, AppLocalizations l) {
    final codes = e.fields.values;
    if (codes.contains('PASSWORD_WRONG')) return l.profilePwWrong;
    if (codes.contains('PIN_WEAK')) return l.profilePinWeak;
    if (codes.contains('PIN_FORMAT')) return l.profilePinFormat;
    if (codes.contains('WEAK') || codes.contains('TOO_SHORT')) {
      return l.profilePwWeak;
    }
    return e.message(l);
  }

  Future<void> _saveInfo() async {
    final l = AppLocalizations.of(context);
    if (_name.text.trim().isEmpty) {
      setState(() {
        _infoOk = false;
        _infoMsg = l.profileNameRequired;
      });
      return;
    }
    setState(() {
      _infoBusy = true;
      _infoMsg = null;
    });
    try {
      final r = await _dio.put<Map<String, dynamic>>(
        '/profile/',
        data: {
          'name': _name.text.trim(),
          'phone': _phone.text.trim(),
          'job_title': _job.text.trim(),
          'location': _loc.text.trim(),
          'bio': _bio.text.trim(),
        },
      );
      _fill(r.data!);
      ref.read(sessionProvider.notifier).renameUser('${_p['name']}');
      _infoOk = true;
      _infoMsg = l.profileSaved;
    } on DioException catch (e) {
      _infoOk = false;
      _infoMsg = _msg(ApiError.fromDio(e), l);
    }
    if (mounted) setState(() => _infoBusy = false);
  }

  // Aturan sama dengan web (validation.ts): 10–128 karakter, ada huruf dan angka, bukan email sendiri.
  bool _strongPw(String s) =>
      s.runes.length >= 10 &&
      s.runes.length <= 128 &&
      RegExp(r'\p{L}', unicode: true).hasMatch(s) &&
      RegExp(r'\p{Nd}', unicode: true).hasMatch(s) &&
      s.toLowerCase() != '${_p['email'] ?? ''}'.toLowerCase();

  Future<void> _changePw() async {
    final l = AppLocalizations.of(context);
    String? err;
    if (_cur.text.isEmpty) {
      err = l.profilePwWrong;
    } else if (!_strongPw(_new.text)) {
      err = l.profilePwWeak;
    } else if (_new.text != _new2.text) {
      err = l.profilePwMismatch;
    }
    if (err != null) {
      setState(() {
        _pwOk = false;
        _pwMsg = err;
      });
      return;
    }
    setState(() {
      _pwBusy = true;
      _pwMsg = null;
    });
    try {
      await _dio.post<void>(
        '/profile/password',
        data: {'current_password': _cur.text, 'password': _new.text},
      );
      // Server mencabut semua sesi: tampilkan pesan sebentar lalu keluar.
      setState(() {
        _pwOk = true;
        _pwMsg = l.profilePwDone;
      });
      await Future<void>.delayed(const Duration(milliseconds: 1500));
      if (mounted) {
        Navigator.of(context).pop();
        await ref.read(sessionProvider.notifier).logout();
      }
      return;
    } on DioException catch (e) {
      _pwOk = false;
      _pwMsg = _msg(ApiError.fromDio(e), l);
    }
    if (mounted) setState(() => _pwBusy = false);
  }

  // Sama dengan ValidatePin di server: bukan angka sama / berurutan naik atau turun.
  bool _weakPin(String p) {
    var same = true, up = true, down = true;
    for (var i = 1; i < p.length; i++) {
      final a = p.codeUnitAt(i), b = p.codeUnitAt(i - 1);
      if (a != p.codeUnitAt(0)) same = false;
      if (a != b + 1) up = false;
      if (a != b - 1) down = false;
    }
    return same || up || down;
  }

  Future<void> _savePin() async {
    final l = AppLocalizations.of(context);
    String? err;
    if (!RegExp(r'^\d{6}$').hasMatch(_pin.text)) {
      err = l.profilePinFormat;
    } else if (_weakPin(_pin.text)) {
      err = l.profilePinWeak;
    } else if (_pin.text != _pin2.text) {
      err = l.profilePinMismatch;
    } else if (_pinPw.text.isEmpty) {
      err = l.profilePwWrong;
    }
    if (err != null) {
      setState(() {
        _pinOk = false;
        _pinMsg = err;
      });
      return;
    }
    setState(() {
      _pinBusy = true;
      _pinMsg = null;
    });
    try {
      await _dio.put<void>(
        '/approvals/pin',
        data: {'password': _pinPw.text, 'pin': _pin.text},
      );
      _hasPin = true;
      _pinOk = true;
      _pinMsg = l.profilePinSaved;
      _pinPw.clear();
      _pin.clear();
      _pin2.clear();
    } on DioException catch (e) {
      _pinOk = false;
      _pinMsg = _msg(ApiError.fromDio(e), l);
    }
    if (mounted) setState(() => _pinBusy = false);
  }

  Widget _field(
    TextEditingController c,
    String label, {
    bool secret = false,
    int? maxLength,
    int maxLines = 1,
    TextInputType? type,
    List<TextInputFormatter>? formatters,
  }) => Padding(
    padding: const EdgeInsets.only(bottom: 12),
    child: TextField(
      controller: c,
      obscureText: secret,
      maxLength: maxLength,
      maxLines: maxLines,
      keyboardType: type,
      inputFormatters: formatters,
      decoration: InputDecoration(labelText: label, counterText: ''),
    ),
  );

  Widget _status(String? text, bool ok, AppPalette pal) => text == null
      ? const SizedBox.shrink()
      : Padding(
          padding: const EdgeInsets.only(bottom: 12),
          child: Text(
            text,
            style: TextStyle(color: ok ? pal.success : pal.danger),
          ),
        );

  Widget _button(String label, bool busy, VoidCallback onTap) => SizedBox(
    width: double.infinity,
    child: FilledButton(
      onPressed: busy ? null : onTap,
      child: busy
          ? const SizedBox(
              width: 18,
              height: 18,
              child: CircularProgressIndicator(
                strokeWidth: 2,
                color: Colors.white,
              ),
            )
          : Text(label),
    ),
  );

  Widget _section(String title, List<Widget> children, AppPalette pal) =>
      Container(
        margin: const EdgeInsets.only(bottom: 16),
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(
          color: pal.surface,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: pal.border),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              title,
              style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w800),
            ),
            const SizedBox(height: 12),
            ...children,
          ],
        ),
      );

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    return Scaffold(
      appBar: AppBar(title: Text(l.profileTitle)),
      body: SafeArea(
        child: _loading
            ? const Center(child: CircularProgressIndicator())
            : _loadError != null
            ? Center(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Text(_loadError!.message(l)),
                    TextButton(onPressed: _load, child: Text(l.commonRetry)),
                  ],
                ),
              )
            : ListView(
                padding: EdgeInsets.fromLTRB(
                  16,
                  16,
                  16,
                  16 + MediaQuery.of(context).viewInsets.bottom,
                ),
                children: [
                  _section(l.profileInfo, [
                    Text(
                      '${_p['role'] ?? ''} · ${_p['tenant'] ?? ''}',
                      style: TextStyle(color: pal.textTertiary),
                    ),
                    const SizedBox(height: 12),
                    _field(_name, l.profileName, maxLength: 100),
                    _field(_job, l.profileJob, maxLength: 80),
                    _field(_loc, l.profileLocation, maxLength: 80),
                    _field(
                      _phone,
                      l.profilePhone,
                      maxLength: 20,
                      type: TextInputType.phone,
                    ),
                    InputDecorator(
                      decoration: InputDecoration(
                        labelText: l.profileEmail,
                        helperText: l.profileEmailHint,
                      ),
                      child: Text(
                        '${_p['email'] ?? ''}',
                        style: TextStyle(color: pal.textTertiary),
                      ),
                    ),
                    const SizedBox(height: 12),
                    _field(_bio, l.profileBio, maxLength: 1000, maxLines: 4),
                    _status(_infoMsg, _infoOk, pal),
                    _button(l.commonSave, _infoBusy, _saveInfo),
                  ], pal),
                  _section(l.profileSecurity, [
                    _field(_cur, l.profilePwCurrent, secret: true),
                    _field(_new, l.profilePwNew, secret: true),
                    _field(_new2, l.profilePwConfirm, secret: true),
                    Padding(
                      padding: const EdgeInsets.only(bottom: 12),
                      child: Text(
                        l.profilePwHint,
                        style: TextStyle(fontSize: 12, color: pal.textTertiary),
                      ),
                    ),
                    _status(_pwMsg, _pwOk, pal),
                    _button(l.profilePwChange, _pwBusy, _changePw),
                  ], pal),
                  if (_hasPin != null)
                    _section(l.profilePinTitle, [
                      Text(
                        l.profilePinNote,
                        style: TextStyle(color: pal.textTertiary),
                      ),
                      const SizedBox(height: 8),
                      Text(
                        _hasPin! ? l.profilePinSet : l.profilePinUnset,
                        style: TextStyle(
                          fontWeight: FontWeight.w700,
                          color: _hasPin! ? pal.success : pal.warningText,
                        ),
                      ),
                      const SizedBox(height: 12),
                      _field(_pinPw, l.profilePinPassword, secret: true),
                      _field(
                        _pin,
                        l.profilePin,
                        secret: true,
                        maxLength: 6,
                        type: TextInputType.number,
                        formatters: [FilteringTextInputFormatter.digitsOnly],
                      ),
                      _field(
                        _pin2,
                        l.profilePin2,
                        secret: true,
                        maxLength: 6,
                        type: TextInputType.number,
                        formatters: [FilteringTextInputFormatter.digitsOnly],
                      ),
                      _status(_pinMsg, _pinOk, pal),
                      _button(l.profilePinSave, _pinBusy, _savePin),
                    ], pal),
                ],
              ),
      ),
    );
  }
}
