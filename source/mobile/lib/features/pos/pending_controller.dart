import 'dart:async';
import 'dart:convert';

import 'package:decimal/decimal.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../core/api/api_error.dart';
import '../../core/money/money.dart';
import '../../core/session/session_controller.dart';
import 'pos_controller.dart';
import 'pos_models.dart';
import 'pos_repository.dart';

const maxPending = 100;
const maxPendingLabel = 60;
const _maxAge = Duration(hours: 24);

/// Batas tunggu bayar QRISGate yang disarankan; hanya penanda di daftar, nota pending tidak pernah dihapus otomatis.
const eraWaitLimit = Duration(minutes: 10);

/// Nota pending: keranjang yang diparkir kasir lalu dibuka lagi. Disimpan di perangkat (per kasir + cabang), bukan
/// dokumen server; harga & stok dihitung ulang server lewat quote saat dibuka dan dibayar (FR-POS-09).
class PendingNote {
  const PendingNote({
    required this.id,
    required this.no,
    required this.at,
    required this.label,
    required this.total,
    required this.cart,
    this.era,
    this.eraStarted,
  });

  final String id;

  /// Nomor urut tampilan (Pending 1, 2, ...), unik di dalam daftar.
  final int no;
  final DateTime at;
  final String label;

  /// Perkiraan total saat diparkir; hanya tampilan.
  final Decimal? total;
  final CartState cart;

  /// Tagihan QRISGate yang ditunggu di latar belakang (kasir lanjut melayani antrean); null = nota pending biasa.
  final EraCharge? era;

  /// Waktu mulai menunggu bayar (dasar penanda 10 menit).
  final DateTime? eraStarted;

  DateTime get eraDeadline => (eraStarted ?? at).add(eraWaitLimit);

  PendingNote withEra(EraCharge e) => PendingNote(
    id: id,
    no: no,
    at: at,
    label: label,
    total: total,
    cart: cart,
    era: e,
    eraStarted: eraStarted,
  );

  int get lineCount => cart.lines.length;

  Map<String, dynamic> toJson() => {
    'id': id,
    'no': no,
    'at': at.millisecondsSinceEpoch,
    'label': label,
    'total': total == null ? null : decToApi(total!, scale: 2),
    'cart': cart.toSnapshot(),
    if (era != null) 'era': era!.toJson(),
    if (eraStarted != null) 'era_at': eraStarted!.millisecondsSinceEpoch,
  };

  static PendingNote? fromJson(Map<String, dynamic> j, DateTime now) {
    try {
      final at = DateTime.fromMillisecondsSinceEpoch((j['at'] as num).toInt());
      // Kedaluwarsa 24 jam; jam perangkat yang melompat ke depan juga dibuang.
      if (now.difference(at) > _maxAge ||
          at.isAfter(now.add(const Duration(minutes: 1)))) {
        return null;
      }
      final cart = CartState.fromSnapshot(
        (j['cart'] as Map).cast<String, dynamic>(),
      );
      if (cart == null) return null;
      final label = '${j['label'] ?? ''}';
      return PendingNote(
        id: '${j['id']}',
        no: (j['no'] as num).toInt(),
        at: at,
        label: label.length > maxPendingLabel
            ? label.substring(0, maxPendingLabel)
            : label,
        total: j['total'] == null ? null : dec(j['total']),
        cart: cart,
        era: j['era'] is Map
            ? EraCharge.fromJson((j['era'] as Map).cast<String, dynamic>())
            : null,
        eraStarted: j['era_at'] is num
            ? DateTime.fromMillisecondsSinceEpoch((j['era_at'] as num).toInt())
            : null,
      );
    } catch (_) {
      return null;
    }
  }
}

/// Pemberitahuan tunggu-bayar QRISGate untuk layar kasir (ditampilkan di bagian atas layar).
class EraNoticeEvent {
  const EraNoticeEvent.parked({required this.no})
    : paid = false,
      name = '',
      amount = null;
  const EraNoticeEvent.paid({
    required this.no,
    required this.name,
    required this.amount,
  }) : paid = true;

  final bool paid;
  final int no;
  final String name;
  final Decimal? amount;
}

class EraNotice extends Notifier<EraNoticeEvent?> {
  @override
  EraNoticeEvent? build() => null;

  void show(EraNoticeEvent e) {
    state = null; // peristiwa beruntun dengan isi sama tetap memicu pendengar
    state = e;
  }
}

final eraNoticeProvider = NotifierProvider<EraNotice, EraNoticeEvent?>(
  EraNotice.new,
);

/// Hasil pengecekan satu tagihan nota pending.
enum EraCheck { none, changed, notYet, failed }

final pendingProvider = NotifierProvider<PendingController, List<PendingNote>>(
  PendingController.new,
);

class PendingController extends Notifier<List<PendingNote>> {
  Timer? _timer;
  bool _polling = false;
  final Set<String> _checking = {};
  PendingNote? _resume; // nota QRIS yang baru dibuka dan menunggu layar bayar
  String? _payingId; // dipoll layar bayar sendiri selama terbuka

  @override
  List<PendingNote> build() {
    ref.onDispose(() => _timer?.cancel());
    return const [];
  }

  String? get _key {
    final s = ref.read(sessionProvider);
    if (s is! SessionSignedIn) return null;
    return 'pos.pending.v1.${s.profile.user.id}.${s.profile.outlet.id}';
  }

  /// Muat daftar kasir + cabang aktif (yang kedaluwarsa dibuang). Dipanggil saat layar kasir dibuka / cabang berganti.
  Future<void> load() async {
    final key = _key;
    state = const [];
    _sync();
    if (key == null) return;
    try {
      final raw = (await SharedPreferences.getInstance()).getString(key);
      if (raw == null || _key != key) return;
      final now = DateTime.now();
      final list = <PendingNote>[
        for (final e in (jsonDecode(raw) as List))
          ?PendingNote.fromJson((e as Map).cast<String, dynamic>(), now),
      ]..sort((a, b) => b.at.compareTo(a.at));
      state = list.take(maxPending).toList();
      _sync();
      unawaited(_tick()); // dibuka dari notifikasi / baru dinyalakan: cek tagihan menunggu sekarang juga
      if (state.length != (jsonDecode(raw) as List).length) await _save();
    } catch (_) {
      // Penyimpanan tidak tersedia atau isinya rusak: daftar kosong.
    }
  }

  Future<void> _save() async {
    final key = _key;
    if (key == null) return;
    try {
      final p = await SharedPreferences.getInstance();
      if (state.isEmpty) {
        await p.remove(key);
      } else {
        await p.setString(key, jsonEncode([for (final n in state) n.toJson()]));
      }
    } catch (_) {}
  }

  bool get isFull => state.length >= maxPending;

  /// Parkir isi keranjang sekarang ke [list]; null bila keranjang kosong.
  List<PendingNote>? _parkInto(
    List<PendingNote> list,
    String label, {
    EraCharge? era,
    DateTime? eraStarted,
  }) {
    final cart = ref.read(cartProvider);
    if (cart.isEmpty) return null;
    final no = list.fold(0, (m, n) => n.no > m ? n.no : m) + 1;
    final trimmed = label.trim();
    return [
      PendingNote(
        id: DateTime.now().microsecondsSinceEpoch.toRadixString(36),
        no: no,
        at: DateTime.now(),
        label: trimmed.length > maxPendingLabel
            ? trimmed.substring(0, maxPendingLabel)
            : trimmed,
        total: cart.quote != null && !cart.quoting ? cart.quote!.total : null,
        // Hanya isi nota: ubah harga/potongan, quote, dan PIN penyetuju tidak ikut (dihitung & diminta ulang saat dibuka).
        cart: CartState.fromSnapshot(cart.toSnapshot())!,
        era: era,
        eraStarted: era == null ? null : (eraStarted ?? DateTime.now()),
      ),
      ...list,
    ];
  }

  /// Tunda keranjang sekarang. Mengembalikan nomor pending, atau null bila keranjang kosong / daftar penuh.
  int? hold(String label) {
    if (isFull) return null;
    final next = _parkInto(state, label);
    if (next == null) return null;
    state = next;
    ref.read(cartProvider.notifier).clear();
    _save();
    return next.first.no;
  }

  /// Buka nota pending. Keranjang yang sedang berisi diparkir dulu (tukar tempat dengan nota yang dibuka).
  /// Mengembalikan nomor pending hasil tukar (null bila keranjang tadinya kosong).
  int? open(PendingNote n) {
    // Nota dengan tagihan QRISGate tetap di daftar sampai nota tersimpan, supaya tagihannya tidak hilang bila layar bayar ditutup.
    final resumable = n.era != null;
    final rest = [
      for (final p in state)
        if (resumable || p.id != n.id) p,
    ];
    final parked = _parkInto(rest, '');
    state = parked ?? rest;
    ref.read(cartProvider.notifier).load(n.cart);
    _resume = resumable ? n : null;
    _save();
    _sync();
    return parked?.first.no;
  }

  void delete(PendingNote n) => deleteId(n.id);

  /// Hapus nota pending (juga dipakai setelah nota asal tagihan QRISGate tersimpan di server).
  void deleteId(String id) {
    state = [
      for (final p in state)
        if (p.id != id) p,
    ];
    _save();
    _sync();
  }

  // ---- Tunggu bayar QRISGate di latar belakang ----

  /// Parkir keranjang + tagihan QRISGate yang sedang ditunggu, lalu kosongkan keranjang. [replaceId] = nota pending yang
  /// dibuka lalu ditunggu lagi (diganti, bukan digandakan). Mengembalikan nomor pending, atau null bila daftar penuh / keranjang kosong.
  int? holdEra(
    EraCharge c,
    String label, {
    String? replaceId,
    DateTime? started,
  }) {
    final base = [
      for (final p in state)
        if (p.id != replaceId) p,
    ];
    if (base.length >= maxPending) return null;
    final next = _parkInto(base, label, era: c, eraStarted: started);
    if (next == null) return null;
    state = next;
    _resume = null;
    ref.read(cartProvider.notifier).clear();
    _save();
    _sync();
    ref
        .read(eraNoticeProvider.notifier)
        .show(EraNoticeEvent.parked(no: next.first.no));
    return next.first.no;
  }

  bool get hasResume => _resume != null;

  /// Nota QRIS yang baru dibuka dari daftar (untuk membuka layar bayar dengan tagihannya). Layar bayar memoll sendiri
  /// sampai [endResume].
  PendingNote? takeResume() {
    final r = _resume;
    _resume = null;
    _payingId = r?.id;
    return r;
  }

  void endResume() => _payingId = null;

  /// Pengecekan berkala hanya hidup selama ada tagihan yang menunggu. Android dapat menghentikannya saat aplikasi di
  /// latar belakang: kasir memakai Cek bayar, dan pengecekan jalan lagi begitu layar kasir dibuka.
  void _sync() {
    final need = state.any((n) => n.era != null && !n.era!.isFinal);
    if (need && _timer == null) {
      _timer = Timer.periodic(const Duration(seconds: 4), (_) => _tick());
    } else if (!need) {
      _timer?.cancel();
      _timer = null;
    }
  }

  /// Cek semua tagihan menunggu sekarang (aplikasi kembali ke layar / dibuka dari notifikasi push).
  Future<void> checkAll() => _tick();

  Future<void> _tick() async {
    if (_polling) return;
    _polling = true;
    try {
      for (final n in [...state]) {
        if (n.era == null || n.era!.isFinal || n.id == _payingId) continue;
        await checkEra(n);
      }
    } finally {
      _polling = false;
    }
  }

  /// Tanya status tagihan satu nota pending. Lunas → bunyi + pemberitahuan di atas layar kasir.
  Future<EraCheck> checkEra(PendingNote n) async {
    final e = n.era;
    if (e == null || e.isFinal || !_checking.add(n.id)) return EraCheck.none;
    try {
      final EraCharge next;
      try {
        next = await ref.read(posRepositoryProvider).eraGetCharge(e.id);
      } on ApiError {
        return EraCheck
            .failed; // jaringan putus: status tidak diketahui, dicek lagi nanti
      }
      final cur = state.where((p) => p.id == n.id).firstOrNull;
      if (cur == null || cur.era == null) {
        return EraCheck.none; // dihapus selama menunggu
      }
      if (next.status == cur.era!.status) return EraCheck.notYet;
      state = [
        for (final p in state)
          if (p.id == n.id) p.withEra(cur.era!.withLatest(next)) else p,
      ];
      _save();
      _sync();
      if (next.isPaid) {
        unawaited(SystemSound.play(SystemSoundType.alert));
        unawaited(HapticFeedback.heavyImpact());
        ref
            .read(eraNoticeProvider.notifier)
            .show(
              EraNoticeEvent.paid(
                no: cur.no,
                name: cur.label,
                amount: next.payAmount ?? cur.era!.payAmount ?? cur.era!.amount,
              ),
            );
      }
      return EraCheck.changed;
    } finally {
      _checking.remove(n.id);
    }
  }

  bool isChecking(String id) => _checking.contains(id);
}
