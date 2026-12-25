import 'dart:async';
import 'dart:convert';

import 'package:decimal/decimal.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../core/api/api_error.dart';
import '../../core/money/money.dart';
import '../../core/session/session_controller.dart';
import 'fnb.dart';
import 'pos_models.dart';
import 'pos_repository.dart';

class CartState {
  const CartState({
    this.lines = const [],
    this.applyTax = false,
    this.member,
    this.redeemPoints = 0,
    this.costs = const [],
    this.approval,
    this.salesperson,
    this.note = '',
    this.quote,
    this.quoting = false,
    this.quoteError,
    this.service = '',
    this.sendKey,
  });

  /// Jenis pesanan Mode Restoran (`dine_in` | `takeaway`); kosong = outlet ritel.
  final String service;

  /// Kunci pengiriman pesanan pelayan yang jawabannya belum diterima. Selama terisi, isi keranjang terkunci supaya kiriman
  /// ulang persis sama dan server tidak mencatatnya dua kali.
  final String? sendKey;

  bool get locked => sendKey != null;

  final List<CartLine> lines;
  final bool applyTax;

  /// Member nota ini (null = pelanggan umum) dan poin yang ditukar jadi potongan.
  final MemberInfo? member;
  final int redeemPoints;

  final List<CostEntry> costs;

  /// Penyetuju ubah harga/potongan (PIN hanya di memori; tidak ikut disimpan lokal).
  final ApprovalGrant? approval;

  /// Salesman nota (null = Umum).
  final Salesperson? salesperson;

  /// Keterangan nota (opsional, maks [maxNote] huruf).
  final String note;

  static const maxNote = 200;

  static const maxCosts = 20;

  bool get needsApproval => lines.any((l) => l.adjusted);

  Decimal get costsTotal => costs.fold(Decimal.zero, (a, c) => a + c.amount);

  /// Isi nota untuk server; PIN penyetuju hanya ikut saat [forPay].
  SaleDraft draft({bool forPay = false}) => SaleDraft(
    lines: lines,
    applyTax: applyTax,
    member: member,
    redeemPoints: redeemPoints,
    costs: costs,
    approval: forPay && needsApproval ? approval : null,
    salesperson: salesperson,
    note: forPay ? note : '',
    service: service,
  );

  /// Hasil hitung server untuk isi keranjang saat ini; null = belum/gagal dihitung.
  final Quote? quote;
  final bool quoting;
  final ApiError? quoteError;

  bool get isEmpty => lines.isEmpty;

  /// Batas tukar poin: saldo poin dari quote, dan nilainya tidak melebihi belanja (selain potongan lain).
  int get redeemCap {
    final q = quote;
    final m = member;
    final pv = m?.pointValue;
    if (q == null || q.member == null || pv == null || pv <= Decimal.zero) {
      return 0;
    }
    final base = q.subtotal - (q.discount - q.redeemAmount);
    if (base <= Decimal.zero) return 0;
    final byValue = (base / pv).floor().toInt();
    return byValue < q.member!.points ? byValue : q.member!.points;
  }

  Decimal get itemCount => lines.fold(Decimal.zero, (a, l) => a + l.qty);

  /// Siap dibayar: ada isi, total sudah dari server untuk isi ini, dan tidak ada masalah stok/HPP.
  bool get canPay =>
      lines.isNotEmpty &&
      quote != null &&
      !quoting &&
      quoteError == null &&
      !locked &&
      !quote!.hasBlockingIssue;

  /// Bentuk simpan lokal (keranjang aktif dan nota pending): hanya isi nota, tanpa harga/total (selalu dihitung ulang
  /// server lewat quote) dan tanpa penyetuju/PIN.
  Map<String, dynamic> toSnapshot() => {
    'apply_tax': applyTax,
    if (member != null) 'member': member!.toJson(),
    if (redeemPoints > 0) 'redeem': redeemPoints,
    if (salesperson != null) 'salesperson': salesperson!.toJson(),
    if (note.isNotEmpty) 'note': note,
    if (service.isNotEmpty) 'service': service,
    'send_key': ?sendKey,
    if (costs.isNotEmpty)
      'costs': [
        for (final c in costs)
          {'name': c.name, 'amount': decToApi(c.amount, scale: 2)},
      ],
    'lines': [
      for (final l in lines)
        {
          'item': l.item.toJson(),
          'qty': decToApi(l.qty),
          if (l.options.isNotEmpty)
            'options': [for (final o in l.options) o.toJson()],
          if (l.note.isNotEmpty) 'note': l.note,
        },
    ],
  };

  /// Kebalikan [toSnapshot]; null bila kosong/rusak.
  static CartState? fromSnapshot(Map<String, dynamic> j) {
    try {
      final lines = [
        for (final e in (j['lines'] as List? ?? const []))
          CartLine(
            item: PosItem.fromJson(
              ((e as Map)['item'] as Map).cast<String, dynamic>(),
            ),
            qty: dec(e['qty']),
            options: [
              for (final o in e['options'] as List? ?? const [])
                OptionChoice.fromJson((o as Map).cast<String, dynamic>()),
            ],
            note: '${e['note'] ?? ''}',
          ),
      ];
      if (lines.isEmpty) return null;
      final m = j['member'];
      return CartState(
        lines: lines,
        applyTax: j['apply_tax'] == true,
        member: m is Map
            ? MemberInfo.fromJson(m.cast<String, dynamic>())
            : null,
        redeemPoints: (j['redeem'] as num?)?.toInt() ?? 0,
        note: '${j['note'] ?? ''}',
        service: '${j['service'] ?? ''}',
        sendKey: j['send_key'] as String?,
        salesperson: j['salesperson'] is Map
            ? Salesperson.fromJson(
                (j['salesperson'] as Map).cast<String, dynamic>(),
              )
            : null,
        costs: [
          for (final c in (j['costs'] as List? ?? const []))
            CostEntry(
              name: '${(c as Map)['name'] ?? ''}',
              amount: dec(c['amount']),
            ),
        ],
      );
    } catch (_) {
      return null;
    }
  }

  CartState copyWith({
    List<CartLine>? lines,
    bool? applyTax,
    MemberInfo? member,
    bool clearMember = false,
    int? redeemPoints,
    List<CostEntry>? costs,
    ApprovalGrant? approval,
    bool clearApproval = false,
    Salesperson? salesperson,
    bool clearSalesperson = false,
    String? note,
    Quote? quote,
    bool clearQuote = false,
    bool? quoting,
    ApiError? quoteError,
    bool clearError = false,
    String? service,
    String? sendKey,
    bool clearSend = false,
  }) => CartState(
    service: service ?? this.service,
    sendKey: clearSend ? null : (sendKey ?? this.sendKey),
    lines: lines ?? this.lines,
    applyTax: applyTax ?? this.applyTax,
    member: clearMember ? null : (member ?? this.member),
    redeemPoints: clearMember ? 0 : (redeemPoints ?? this.redeemPoints),
    costs: costs ?? this.costs,
    approval: clearApproval ? null : (approval ?? this.approval),
    salesperson: clearSalesperson ? null : (salesperson ?? this.salesperson),
    note: note ?? this.note,
    quote: clearQuote ? null : (quote ?? this.quote),
    quoting: quoting ?? this.quoting,
    quoteError: clearError ? null : (quoteError ?? this.quoteError),
  );
}

final cartProvider = NotifierProvider<CartController, CartState>(
  CartController.new,
);

/// Naik setiap kali stok berubah di server (mis. setelah bayar); kisi barang & pintasan memuat ulang.
final catalogVersionProvider = NotifierProvider<CatalogVersion, int>(
  CatalogVersion.new,
);

class CatalogVersion extends Notifier<int> {
  @override
  int build() => 0;

  void bump() => state++;
}

/// Keranjang kasir. Total TIDAK dihitung di sini: setiap perubahan memanggil `POST /sales/quote` (debounce) dan hanya
/// hasil terbaru yang dipakai (nomor urut mencegah respons lama menimpa yang baru).
class CartController extends Notifier<CartState> {
  Timer? _debounce;
  int _seq = 0;

  /// Kosong = keranjang kasir. Layar pelayan memakai satu keranjang per meja/pesanan (mis. `table.<id>`, `order.<id>`).
  String _slot = '';
  String get slot => _slot;

  @override
  CartState build() {
    ref.onDispose(() => _debounce?.cancel());
    // Mode Restoran baru diketahui setelah layar terbuka: jenis pesanan dipasang dan total dihitung ulang.
    ref.listen(fnbProvider, (_, _) {
      final next = _withService(state);
      if (next.service != state.service) _changed(next);
    });
    return const CartState();
  }

  /// Penjualan kasir di outlet restoran selalu punya jenis pesanan (bawaan: makan di tempat, sama dengan web).
  CartState _withService(CartState s) {
    if (_slot.isNotEmpty) return s;
    final on = ref.read(fnbProvider).value?.enabled ?? false;
    return s.copyWith(
      service: !on
          ? ''
          : s.service.isEmpty
          ? 'dine_in'
          : s.service,
    );
  }

  /// Kunci simpan per pengguna + cabang: keranjang cabang lain tidak tercampur.
  String? get _storeKey {
    final s = ref.read(sessionProvider);
    if (s is! SessionSignedIn) return null;
    final base = 'pos.cart.${s.profile.user.id}.${s.profile.outlet.id}';
    return _slot.isEmpty ? base : '$base.$_slot';
  }

  /// Keranjang pelayan yang belum terkirim di cabang ini: slot → isinya.
  Future<Map<String, CartState>> drafts() async {
    final s = ref.read(sessionProvider);
    if (s is! SessionSignedIn) return const {};
    final base = 'pos.cart.${s.profile.user.id}.${s.profile.outlet.id}.';
    try {
      final p = await SharedPreferences.getInstance();
      return {
        for (final k in p.getKeys())
          if (k.startsWith(base))
            k.substring(base.length): ?CartState.fromSnapshot(
              jsonDecode(p.getString(k)!) as Map<String, dynamic>,
            ),
      };
    } catch (_) {
      return const {};
    }
  }

  /// Pindahkan isi yang belum terkirim ke slot lain (meja keburu dibuka perangkat lain). Slot tujuan yang sudah berisi
  /// tidak ditimpa: isinya digabung, kecuali sedang terkunci menunggu kiriman ulang.
  Future<void> moveDraft(String from, String to) async {
    final all = await drafts();
    final src = all[from], dst = all[to];
    if (src == null || src.locked || (dst?.locked ?? false)) return;
    await restore(slot: to, service: src.service);
    for (final l in src.lines.reversed) {
      add(l.item, qty: l.qty, options: l.options, note: l.note);
    }
    await _persist();
    final s = ref.read(sessionProvider);
    if (s is! SessionSignedIn) return;
    await (await SharedPreferences.getInstance()).remove(
      'pos.cart.${s.profile.user.id}.${s.profile.outlet.id}.$from',
    );
  }

  /// Keranjang yang belum jadi transaksi disimpan di perangkat, jadi tetap ada saat aplikasi dibuka lagi.
  /// Hanya isi dan qty yang dipulihkan; harga/total selalu dihitung ulang server (quote).
  Future<void> restore({String slot = '', String service = ''}) async {
    _slot = slot;
    final key = _storeKey;
    _seq++;
    _debounce?.cancel();
    state = _withService(
      CartState(applyTax: slot.isEmpty && state.applyTax, service: service),
    );
    if (key == null) return;
    try {
      final raw = (await SharedPreferences.getInstance()).getString(key);
      if (raw == null || _storeKey != key || state.lines.isNotEmpty) return;
      final next = CartState.fromSnapshot(
        jsonDecode(raw) as Map<String, dynamic>,
      );
      if (next == null) return;
      _changed(_withService(next));
    } catch (_) {
      // Penyimpanan tidak tersedia atau isinya rusak: mulai dari keranjang kosong.
    }
  }

  Future<void> _persist() async {
    final key = _storeKey;
    if (key == null) return;
    try {
      final p = await SharedPreferences.getInstance();
      if (state.lines.isEmpty) {
        await p.remove(key);
      } else {
        await p.setString(key, jsonEncode(state.toSnapshot()));
      }
    } catch (_) {}
  }

  /// Ganti seluruh isi keranjang dengan nota pending; harga & stok dihitung ulang server.
  void load(CartState next) {
    _seq++;
    _debounce?.cancel();
    state = CartState();
    _changed(_withService(next));
  }

  void add(
    PosItem item, {
    Decimal? qty,
    List<OptionChoice> options = const [],
    String note = '',
  }) {
    if (state.locked) return;
    final q = qty ?? Decimal.one;
    final fresh = CartLine(item: item, qty: q, options: options, note: note);
    final idx = state.lines.indexWhere((l) => l.key == fresh.key);
    final lines = [...state.lines];
    if (idx >= 0) {
      // Barang yang baru ditambah naik ke atas (sama dengan web).
      final old = lines.removeAt(idx);
      lines.insert(0, old.withQty(old.qty + q));
    } else {
      lines.insert(0, fresh);
    }
    _changed(state.copyWith(lines: lines));
  }

  void setQty(String key, Decimal qty) {
    if (state.locked) return;
    if (qty <= Decimal.zero) return remove(key);
    _changed(
      state.copyWith(
        lines: [
          for (final l in state.lines) l.key == key ? l.withQty(qty) : l,
        ],
      ),
    );
  }

  void remove(String key) {
    if (state.locked) return;
    _changed(
      state.copyWith(
        lines: [
          for (final l in state.lines)
            if (l.key != key) l,
        ],
      ),
    );
  }

  /// Catatan dapur satu baris. Bila hasilnya sama persis dengan baris lain, keduanya digabung.
  void setLineNote(String key, String note) {
    if (state.locked) return;
    final lines = <CartLine>[];
    for (final l in state.lines) {
      final n = l.key == key ? l.withNote(note.trim()) : l;
      final i = lines.indexWhere((x) => x.key == n.key && !x.adjusted);
      if (i >= 0 && !n.adjusted) {
        lines[i] = lines[i].withQty(lines[i].qty + n.qty);
      } else {
        lines.add(n);
      }
    }
    _changed(state.copyWith(lines: lines));
  }

  /// Jenis pesanan (Mode Restoran); memengaruhi biaya layanan, jadi total dihitung ulang.
  void setService(String service) =>
      _changed(state.copyWith(service: service));

  /// Kunci isi keranjang selama pesanan dikirim; null membukanya lagi (server sudah menjawab pasti). Disimpan dulu, jadi
  /// kiriman yang terputus tetap diulang dengan kunci yang sama walau aplikasi tertutup.
  Future<void> setSendKey(String? key) {
    state = key == null
        ? state.copyWith(clearSend: true)
        : state.copyWith(sendKey: key);
    return _persist();
  }

  void clear() {
    _seq++;
    _debounce?.cancel();
    state = _withService(CartState(applyTax: state.applyTax));
    _persist();
  }

  void setTax(bool on) => _changed(state.copyWith(applyTax: on));

  /// Pilih member (poin tukar direset); null = pelanggan umum.
  void setMember(MemberInfo? m) => _changed(
    m == null
        ? state.copyWith(clearMember: true)
        : state.copyWith(clearMember: true).copyWith(member: m),
  );

  /// Ubah harga / beri potongan satu baris setelah penyetuju lolos cek PIN. [price]/[disc] null = hapus.
  void adjustLine(
    String key, {
    Decimal? price,
    Decimal? disc,
    bool discTotal = false,
    required ApprovalGrant approval,
  }) => _changed(
    state.copyWith(
      approval: approval,
      lines: [
        for (final l in state.lines)
          l.key == key
              ? l.withAdjust(price: price, disc: disc, total: discTotal)
              : l,
      ],
    ),
  );

  /// Kembalikan baris ke harga normal tanpa potongan; penyetuju dibuang bila tak ada lagi baris yang diubah.
  void resetLine(String key) {
    final lines = [
      for (final l in state.lines) l.key == key ? l.withAdjust() : l,
    ];
    _changed(
      state.copyWith(
        lines: lines,
        clearApproval: !lines.any((l) => l.adjusted),
      ),
    );
  }

  /// Ganti seluruh rincian biaya lain-lain (baris tanpa jumlah dibuang; maks [CartState.maxCosts]).
  void setCosts(List<CostEntry> costs) => _changed(
    state.copyWith(
      costs: [
        for (final c in costs)
          if (c.amount > Decimal.zero) c,
      ].take(CartState.maxCosts).toList(),
    ),
  );

  /// Keterangan nota; tidak memicu quote ulang (tidak memengaruhi total).
  void setNote(String v) {
    final t = v.length > CartState.maxNote
        ? v.substring(0, CartState.maxNote)
        : v;
    state = state.copyWith(note: t);
    _persist();
  }

  /// Salesman nota (label laporan/komisi); null = Umum.
  void setSalesperson(Salesperson? s) => _changed(
    s == null
        ? state.copyWith(clearSalesperson: true)
        : state.copyWith(salesperson: s),
  );

  /// Poin yang ditukar jadi potongan nota; batas wajar dijaga server (galat bila melebihi saldo/nilai belanja).
  void setRedeem(int points) =>
      _changed(state.copyWith(redeemPoints: points < 0 ? 0 : points));

  void _changed(CartState next) {
    _debounce?.cancel();
    if (next.lines.isEmpty) {
      _seq++;
      // Keranjang kosong = transaksi baru: potongan nota, biaya lain, dan penyetuju sisa nota sebelumnya tidak terbawa.
      state = next.copyWith(
        clearQuote: true,
        quoting: false,
        clearError: true,
        costs: const [],
        clearApproval: true,
        note: '',
        clearSend: true,
      );
      _persist();
      return;
    }
    // Total lama tidak ditampilkan sebagai benar: tandai sedang menghitung ulang.
    state = next.copyWith(quoting: true, clearError: true);
    _persist();
    _debounce = Timer(const Duration(milliseconds: 250), _runQuote);
  }

  Future<void> _runQuote() async {
    final my = ++_seq;
    final snapshot = state;
    try {
      final q = await ref.read(posRepositoryProvider).quote(snapshot.draft());
      if (my != _seq) return;
      state = state.copyWith(quote: q, quoting: false, clearError: true);
    } on ApiError catch (e) {
      if (my != _seq) return;
      state = state.copyWith(clearQuote: true, quoting: false, quoteError: e);
    }
  }
}

/// Shift kasir di outlet aktif. `null` = belum ada shift terbuka.
final shiftProvider = AsyncNotifierProvider<ShiftController, ShiftInfo?>(
  ShiftController.new,
);

class ShiftController extends AsyncNotifier<ShiftInfo?> {
  @override
  Future<ShiftInfo?> build() => ref.read(posRepositoryProvider).currentShift();

  Future<void> open(String openingCash) async {
    final s = await ref.read(posRepositoryProvider).openShift(openingCash);
    state = AsyncData(s);
  }

  /// Dipanggil setelah shift berhasil ditutup di server.
  void closed() => state = const AsyncData(null);
}

final paymentMethodsProvider = FutureProvider.autoDispose<List<PayMethodInfo>>(
  (ref) => ref.read(posRepositoryProvider).paymentMethods(),
);

/// Status QRIS EraPay (metode + aktif/tidak) untuk layar bayar.
final eraPayConfigProvider = FutureProvider.autoDispose<EraPayConfig>(
  (ref) => ref.read(posRepositoryProvider).eraPayConfig(),
);
