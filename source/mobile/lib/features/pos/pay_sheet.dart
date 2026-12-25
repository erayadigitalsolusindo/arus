import 'dart:async';

import 'package:decimal/decimal.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:qr_flutter/qr_flutter.dart';

import 'qr_viewer.dart';

import 'package:url_launcher/url_launcher.dart';
import 'package:uuid/uuid.dart';

import '../../core/api/api_error.dart';
import '../../core/pay_voice.dart';
import '../../core/money/money.dart';
import '../../core/theme/app_theme.dart';
import '../../l10n/gen/app_localizations.dart';
import 'approver_fields.dart';
import 'pending_controller.dart';
import 'pos_controller.dart';
import 'pos_models.dart';
import 'pos_repository.dart';
import 'shift_dialog.dart';
import 'shift_models.dart';

/// Layar bayar: satu atau beberapa baris (metode + jumlah) → split bayar. Server menentukan total, kembalian,
/// dan menegakkan aturan (non-tunai tak boleh melebihi total, shift wajib). Hasil: nota tersimpan atau null (ditutup).
/// [resume] = nota pending QRISGate yang dibuka lagi: tagihannya dipakai ulang (tanpa QR baru) dan nota tersimpan
/// otomatis begitu lunas.
Future<SaleResult?> showPaySheet(BuildContext context, {PendingNote? resume}) =>
    showModalBottomSheet<SaleResult>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      // Tidak tertutup karena ketuk area kosong / tarik ke bawah (QRIS yang sedang dibuat bisa hilang): pakai tombol tutup.
      isDismissible: false,
      enableDrag: false,
      builder: (_) => _PaySheet(resume: resume),
    );

class _PayRow {
  _PayRow({required this.method, String amount = ''})
    : amount = TextEditingController(text: amount);

  PayMethodInfo method;
  final TextEditingController amount;
  final TextEditingController ref = TextEditingController();

  // QRIS EraPay: tagihan, status pembuatan, dan polling status (hanya dipakai bila metode = EraPay QRIS).
  EraCharge? charge;
  bool eraBusy = false;
  ApiError? eraError;
  int eraAttempt = 0;
  Timer? timer;
  bool polling = false;

  void dispose() {
    timer?.cancel();
    amount.dispose();
    ref.dispose();
  }
}

class _PaySheet extends ConsumerStatefulWidget {
  const _PaySheet({this.resume});

  final PendingNote? resume;

  @override
  ConsumerState<_PaySheet> createState() => _PaySheetState();
}

class _PaySheetState extends ConsumerState<_PaySheet> {
  final List<_PayRow> _rows = [];
  // Kunci idempotensi dipakai ulang saat percobaan diulang (sinyal buruk) selama isi bayar tidak berubah.
  String? _key;
  bool _busy = false;
  ApiError? _error;

  // Kredit: sisa yang belum dibayar menjadi piutang member; baris bayar = DP (boleh kosong).
  bool _credit = false;
  bool _serverOver =
      false; // server menolak karena limit walau pratinjau belum tahu
  Approver? _creditApprover;
  String _creditPin = '';
  final _creditKey = GlobalKey<ApproverFieldsState>();

  // QRIS EraPay: id metode (null = tidak aktif) dan kunci idempotensi satu layar bayar; hasil `enough` terakhir dipakai
  // untuk menyimpan nota otomatis begitu pembayaran lunas.
  String? _eraId;
  final String _eraKey = const Uuid().v4();
  bool _lastEnough = false;

  // Force-save QRIS: penyedia EraPay tidak dapat dihubungi (charge terus menunggu) — kasir tetap bisa
  // menyimpan nota dengan persetujuan PIN penyetuju berizin `qris_force`. Nota ditandai "perlu dicek
  // di EraPay" dan dicek otomatis oleh penjadwal; bila ternyata tidak lunas, nota dibatalkan.
  bool _eraForceOn = false;
  Approver? _eraForceApprover;
  String _eraForcePin = '';
  final _eraForceKey = GlobalKey<ApproverFieldsState>();

  bool get _eraForceOk =>
      _eraForceApprover != null && RegExp(r'^\d{6}$').hasMatch(_eraForcePin);

  /// Charge QRIS masih menunggu dengan nominal yang cocoki baris: boleh disimpan paksa.
  bool _eraCanForce(_PayRow r) =>
      _isEra(r) &&
      r.charge != null &&
      _eraFresh(r) &&
      (r.charge!.status == 'pending' || r.charge!.status == 'unknown');

  bool _isEra(_PayRow r) => _eraId != null && r.method.id == _eraId;

  /// Charge masih sesuai nominal baris (mengubah nominal setelah QR dibuat membuat QR basi → buat ulang).
  bool _eraFresh(_PayRow r) =>
      r.charge != null && r.charge!.amount == parseInput(r.amount.text);

  /// Baris EraPay hanya siap bila charge-nya lunas dan nominalnya masih sama (server memeriksa ulang saat simpan).
  bool _eraSettled(_PayRow r) =>
      !_isEra(r) ||
      parseInput(r.amount.text) <= Decimal.zero ||
      (_eraFresh(r) && r.charge!.isPaid);

  Future<void> _eraStart(_PayRow r, {bool hosted = false}) async {
    final amount = parseInput(r.amount.text);
    if (amount <= Decimal.zero || r.eraBusy) return;
    r.timer?.cancel();
    // QR baru: batal dulu mode force-save (charge lama diganti).
    _eraForceOn = false;
    _eraForceApprover = null;
    _eraForcePin = '';
    // Kunci baru hanya bila sudah ada tagihan sebelumnya (nominal berubah / kedaluwarsa); gagal jaringan memakai kunci yang sama.
    if (r.charge != null) r.eraAttempt++;
    setState(() {
      r.eraBusy = true;
      r.eraError = null;
    });
    try {
      final repo = ref.read(posRepositoryProvider);
      // Pakai lagi QRIS yang sudah pernah dibuat untuk nominal ini (belum dibayar / sudah lunas, belum dipakai nota).
      final c =
          (r.charge == null
              ? await repo.eraRecover(amount, hosted: hosted)
              : null) ??
          await repo.eraCreateCharge(
            amount,
            '$_eraKey-${hosted ? 'p' : 'q'}${r.eraAttempt}',
            hosted: hosted,
          );
      if (!mounted) return;
      r.ref.text = c
          .id; // dikirim sebagai ref_no; server mencocokkan dengan charge lunas
      setState(() => r.charge = c);
      _eraPoll(r);
    } on ApiError catch (e) {
      if (mounted) setState(() => r.eraError = e);
    } finally {
      if (mounted) setState(() => r.eraBusy = false);
    }
  }

  /// Tanya status charge sekarang. Satu permintaan per baris sekaligus (jaringan lambat tidak menumpuk request) dan
  /// layar dibangun ulang hanya bila status berubah (build layar bayar mahal di HP RAM kecil). Lunas → simpan nota otomatis.
  /// Mengembalikan true bila lunas.
  Future<bool> _eraRefresh(_PayRow r) async {
    final c = r.charge;
    if (!mounted || c == null || r.polling) return c?.isPaid ?? false;
    r.polling = true;
    try {
      final next = await ref.read(posRepositoryProvider).eraGetCharge(c.id);
      if (!mounted || r.charge?.id != c.id) return false;
      if (next.status != c.status) setState(() => r.charge = next);
      if (next.isFinal) {
        r.timer?.cancel();
        // Setelah frame, agar `enough` ikut diperbarui.
        if (next.isPaid) {
          WidgetsBinding.instance.addPostFrameCallback((_) {
            if (mounted && !_busy && _lastEnough) _submit();
          });
        }
      }
      return next.isPaid;
    } on ApiError {
      return false; // jaringan putus: coba lagi pada putaran berikutnya
    } finally {
      r.polling = false;
    }
  }

  void _eraPoll(_PayRow r) {
    r.timer?.cancel();
    r.timer = Timer.periodic(const Duration(seconds: 3), (_) {
      if (!_busy) _eraRefresh(r);
    });
  }

  @override
  void dispose() {
    for (final r in _rows) {
      r.dispose();
    }
    super.dispose();
  }

  /// Tutup layar bayar. Tidak saat menyimpan; bila ada QRIS menunggu bayar, minta konfirmasi dulu.
  Future<void> _requestClose() async {
    if (_busy) return;
    var waiting = _rows.any((r) => r.charge != null && !r.charge!.isFinal);
    if (waiting) {
      // Cek status terbaru dulu (maks. 5 dtk): uang bisa sudah masuk padahal polling belum menangkapnya.
      final checks = await Future.wait([
        for (final r in _rows)
          if (r.charge != null && !r.charge!.isFinal)
            _eraRefresh(r)
                .timeout(const Duration(seconds: 5), onTimeout: () => false),
      ]);
      if (!mounted) return;
      if (checks.any((paid) => paid)) return; // lunas: nota tersimpan otomatis
      waiting = _rows.any((r) => r.charge != null && !r.charge!.isFinal);
    }
    if (waiting) {
      final l = AppLocalizations.of(context);
      final choice = await showDialog<String>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: Text(l.payCloseTitle),
          content: Text(l.payCloseBody),
          actions: [
            TextButton(
              onPressed: () => Navigator.of(ctx).pop('stay'),
              child: Text(l.payCloseStay),
            ),
            TextButton(
              onPressed: () => Navigator.of(ctx).pop('cancel'),
              child: Text(
                l.payCancelTx,
                style: TextStyle(color: context.pal.danger),
              ),
            ),
            FilledButton(
              onPressed: () => Navigator.of(ctx).pop('leave'),
              child: Text(l.payCloseLeave),
            ),
          ],
        ),
      );
      if (choice == 'cancel') {
        if (!mounted) return;
        // Batal transaksi = keranjang dikosongkan; wajib PIN penyetuju karena uang bisa saja sudah masuk.
        final ok = await showDialog<bool>(
          context: context,
          builder: (_) => const _CancelTxDialog(),
        );
        if (ok != true || !mounted) return;
        ref.read(cartProvider.notifier).clear();
      } else if (choice != 'leave') {
        return;
      }
    }
    if (mounted) Navigator.of(context).pop();
  }

  Decimal get _total => ref.read(cartProvider).quote?.total ?? Decimal.zero;

  Decimal get _paid =>
      _rows.fold(Decimal.zero, (a, r) => a + parseInput(r.amount.text));

  Decimal get _cashPaid => _rows
      .where((r) => r.method.isCash)
      .fold(Decimal.zero, (a, r) => a + parseInput(r.amount.text));

  /// Kembalian hanya dari tunai: kelebihan bayar total (semua metode) dikurangi bagian non-tunai tidak boleh > total.
  Decimal get _change {
    final over = _paid - _total;
    if (over <= Decimal.zero) return Decimal.zero;
    return over <= _cashPaid ? over : _cashPaid;
  }

  /// Biaya metode yang ditagihkan ke pelanggan (di luar total nota). Pratinjau; server yang menentukan.
  Decimal get _surcharge => _rows.fold(
    Decimal.zero,
    (a, r) => r.method.feeByCustomer
        ? a + r.method.feeOf(parseInput(r.amount.text))
        : a,
  );

  /// Sisa yang harus dibayar baris [r] (total dikurangi baris lain); dasar uang pas dan nominal cepat.
  Decimal _needFor(_PayRow r) {
    final others = _rows
        .where((x) => x != r)
        .fold(Decimal.zero, (a, x) => a + parseInput(x.amount.text));
    final need = _total - others;
    return need > Decimal.zero ? need : Decimal.zero;
  }

  Decimal get _short => _total > _paid ? _total - _paid : Decimal.zero;

  void _edited() {
    _key = null; // isi berubah → percobaan baru, kunci baru
    setState(() {});
  }

  void _setCredit(bool on) {
    if (_credit == on) return;
    for (final r in _rows) {
      r.dispose();
    }
    _rows.clear();
    _credit = on;
    _serverOver = false;
    _error = null;
    _edited();
  }

  Decimal get _receivable =>
      _credit && _paid < _total ? _total - _paid : Decimal.zero;

  /// Pratinjau; server yang menentukan dan memeriksa limit.
  bool get _overLimit {
    final q = ref.read(cartProvider).quote;
    final c = q?.member == null ? null : q?.credit;
    final r = _receivable;
    if (!_credit || r <= Decimal.zero) return false;
    final preview =
        c != null && c.limit > Decimal.zero && c.outstanding + r > c.limit;
    return preview || _serverOver;
  }

  /// Penyetuju limit kredit hanya diminta bila belum ada penyetuju ubah harga/potongan (dipakai bersama, seperti web).
  bool get _needCreditApproval =>
      _overLimit && ref.read(cartProvider).draft(forPay: true).approval == null;

  bool get _creditApprovalOk =>
      !_needCreditApproval ||
      (_creditApprover != null && RegExp(r'^\d{6}$').hasMatch(_creditPin));

  // Nota pending QRISGate dibuka lagi: pasang tagihannya sekali, setelah konfigurasi EraPay termuat, lalu cek langsung (bisa sudah lunas).
  bool _eraReady = false;
  bool _resumed = false;

  void _resumeEra(List<PayMethodInfo> methods) {
    final note = widget.resume;
    final charge = note?.era;
    if (charge == null || _resumed || !_eraReady) return;
    _resumed = true;
    final m = methods.where((m) => m.id == _eraId).firstOrNull;
    if (m == null) return; // EraPay tidak aktif lagi: baris bayar biasa
    final r = _PayRow(
      method: m,
      amount: formatMoney(charge.amount, symbol: false),
    )..charge = charge;
    r.ref.text = charge.id;
    _rows.add(r);
    WidgetsBinding.instance.addPostFrameCallback((_) async {
      if (!mounted) return;
      await _eraRefresh(r);
      if (mounted && r.charge != null && !r.charge!.isFinal) _eraPoll(r);
    });
  }

  /// Parkir keranjang + tagihan ini di Nota Pending dan lanjut melayani antrean (QRISGate tidak punya webhook ke kasir).
  void _eraWait(_PayRow r) {
    final c = r.charge;
    if (c == null || _busy) return;
    final no = ref
        .read(pendingProvider.notifier)
        .holdEra(
          c,
          ref.read(cartProvider).member?.name ?? '',
          replaceId: widget.resume?.id,
          started: widget.resume?.eraStarted,
        );
    if (no == null) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(AppLocalizations.of(context).pendingFull(maxPending)),
        ),
      );
      return;
    }
    r.timer?.cancel();
    Navigator.of(context).pop();
  }

  void _ensureDefaults(List<PayMethodInfo> methods) {
    if (widget.resume?.era != null && !_resumed) {
      if (!_eraReady) return; // tunggu konfigurasi EraPay (jangan keburu menambah baris tunai)
      _resumeEra(methods);
    }
    if (_credit || _rows.isNotEmpty || methods.isEmpty) return;
    final cash = methods.firstWhere(
      (m) => m.isCash,
      orElse: () => methods.first,
    );
    _rows.add(
      _PayRow(method: cash, amount: formatMoney(_total, symbol: false)),
    );
  }

  Future<void> _submit() async {
    final cart = ref.read(cartProvider);
    setState(() {
      _busy = true;
      _error = null;
    });
    final payments = [
      for (final r in _rows)
        if (parseInput(r.amount.text) > Decimal.zero)
          PaymentInput(
            methodId: r.method.id,
            amount: parseInput(r.amount.text),
            refNo: r.ref.text.trim(),
          ),
    ];
    _key ??= const Uuid().v4();
    // Force-save QRIS: kirim force_erapay + persetujuan qris_force (menggantikan persetujuan lain).
    final forceEra =
        _eraForceOn &&
        _eraForceOk &&
        _eraForceApprover != null &&
        _rows.any(_eraCanForce);
    try {
      SaleResult? result;
      for (var attempt = 0; attempt < 2 && result == null; attempt++) {
        try {
          final base = _credit
              ? cart
                    .draft(forPay: true)
                    .asCredit(
                      _needCreditApproval
                          ? ApprovalGrant(
                              userId: _creditApprover!.id,
                              name: _creditApprover!.name,
                              pin: _creditPin,
                            )
                          : cart.draft(forPay: true).approval,
                    )
              : cart.draft(forPay: true);
          result = await ref
              .read(posRepositoryProvider)
              .createSale(
                forceEra
                    ? base.asForceEraPay(
                        ApprovalGrant(
                          userId: _eraForceApprover!.id,
                          name: _eraForceApprover!.name,
                          pin: _eraForcePin,
                        ),
                      )
                    : base,
                payments: payments,
                idempotencyKey: _key!,
              );
        } on ApiError catch (e) {
          // Belum ada shift: tawarkan buka shift lalu ulangi sekali dengan kunci yang sama.
          if (e.code == 'SHIFT_REQUIRED' &&
              attempt == 0 &&
              mounted &&
              await showOpenShiftDialog(context)) {
            continue;
          }
          rethrow;
        }
      }
      if (result == null || !mounted) return;
      final vk = await loadVoiceKinds();
      final spoken = _rows
          .where((r) => vk.contains(r.method.kind))
          .fold(Decimal.zero, (a, r) => a + parseInput(r.amount.text));
      if (spoken > Decimal.zero) unawaited(speakPaid(spoken.toDouble()));
      if (!mounted) return;
      ref.read(cartProvider.notifier).clear();
      // Nota pending asal tagihan QRISGate sudah jadi transaksi: hapus dari daftar.
      if (widget.resume != null) {
        ref.read(pendingProvider.notifier).deleteId(widget.resume!.id);
      }
      Navigator.of(context).pop(result);
    } on ApiError catch (e) {
      if (mounted) {
        setState(() {
          _error = e;
          // Melewati limit: minta persetujuan penyetuju; PIN yang ditolak dikosongkan.
          if (e.code == 'CREDIT_LIMIT_EXCEEDED') _serverOver = true;
          if (e.code == 'INVALID_PIN' || e.code == 'CREDIT_LIMIT_EXCEEDED') {
            _creditPin = '';
            _creditKey.currentState?.clearPin();
          }
          if (e.code == 'INVALID_PIN') {
            _eraForcePin = '';
            _eraForceKey.currentState?.clearPin();
          }
        });
      }
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final methodsAsync = ref.watch(paymentMethodsProvider);
    final eraAsync = ref.watch(eraPayConfigProvider);
    final era = eraAsync.asData?.value;
    _eraId = era?.enabled == true ? era!.methodId : null;
    _eraReady = !eraAsync.isLoading;
    final quote = ref.watch(cartProvider.select((c) => c.quote));
    final total = quote?.total ?? Decimal.zero;

    return PopScope(
      canPop: false,
      onPopInvokedWithResult: (didPop, _) {
        if (!didPop) _requestClose();
      },
      child: Padding(
        padding: EdgeInsets.only(
          bottom: MediaQuery.viewInsetsOf(context).bottom,
        ),
        child: methodsAsync.when(
          loading: () => const SizedBox(
            height: 220,
            child: Center(child: CircularProgressIndicator()),
          ),
          error: (e, _) => SizedBox(
            height: 220,
            child: Center(
              child: Text(e is ApiError ? e.message(l) : l.errorUnknown),
            ),
          ),
          data: (allMethods) {
            // Deposit hanya bisa dipakai bila nota punya member.
            final hasMember = quote?.member != null;
            final methods = [
              for (final m in allMethods)
                if (!m.isDeposit || hasMember) m,
            ];
            _ensureDefaults(methods);
            final deposit = quote?.member?.deposit ?? Decimal.zero;
            final depositUsed = _rows
                .where((r) => r.method.isDeposit)
                .fold(Decimal.zero, (a, r) => a + parseInput(r.amount.text));
            final depositOver = depositUsed > deposit;
            final eraOk = _rows.every(
              (r) =>
                  _eraSettled(r) ||
                  (_eraForceOn && _eraForceOk && _eraCanForce(r)),
            );
            final enough =
                eraOk &&
                (_credit
                    ? hasMember &&
                          _receivable > Decimal.zero &&
                          _creditApprovalOk &&
                          !depositOver
                    : _paid >= total &&
                          total > Decimal.zero &&
                          _rows.isNotEmpty &&
                          !depositOver);
            _lastEnough = enough;
            return Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Flexible(
                  child: SingleChildScrollView(
                    padding: const EdgeInsets.fromLTRB(20, 0, 20, 12),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Row(
                          children: [
                            Expanded(
                              child: Text(
                                l.payTitle,
                                style: const TextStyle(
                                  fontSize: 18,
                                  fontWeight: FontWeight.w700,
                                ),
                              ),
                            ),
                            IconButton(
                              tooltip: l.payCloseTooltip,
                              icon: const Icon(Icons.close),
                              onPressed: _requestClose,
                            ),
                          ],
                        ),
                        const SizedBox(height: 12),
                        Container(
                          padding: const EdgeInsets.all(14),
                          decoration: BoxDecoration(
                            color: pal.primarySoft,
                            borderRadius: BorderRadius.circular(12),
                          ),
                          child: Row(
                            mainAxisAlignment: MainAxisAlignment.spaceBetween,
                            children: [
                              Flexible(
                                child: Text(
                                  l.payTotalDue,
                                  style: TextStyle(color: pal.textTertiary),
                                ),
                              ),
                              const SizedBox(width: 8),
                              Flexible(
                                child: FittedBox(
                                  fit: BoxFit.scaleDown,
                                  child: Text(
                                    formatMoney(total),
                                    style: const TextStyle(
                                      fontSize: 22,
                                      fontWeight: FontWeight.w800,
                                    ),
                                  ),
                                ),
                              ),
                            ],
                          ),
                        ),
                        const SizedBox(height: 10),
                        _ItemsSummary(
                          lines: ref.watch(cartProvider.select((c) => c.lines)),
                          quote: quote,
                        ),
                        if (quote?.member != null) ...[
                          const SizedBox(height: 8),
                          Text(
                            '${ref.watch(cartProvider.select((c) => c.member?.name)) ?? ''} · ${l.memberPointsAndDeposit(quote!.member!.points, formatMoney(deposit))}',
                            style: TextStyle(
                              color: pal.textTertiary,
                              fontSize: 12.5,
                            ),
                          ),
                        ],
                        const SizedBox(height: 12),
                        SegmentedButton<bool>(
                          segments: [
                            ButtonSegment(
                              value: false,
                              label: Text(l.payModePay),
                            ),
                            ButtonSegment(
                              value: true,
                              enabled: hasMember,
                              label: Text(l.payModeCredit),
                            ),
                          ],
                          selected: {_credit},
                          onSelectionChanged: _busy
                              ? null
                              : (s) => _setCredit(s.first),
                        ),
                        if (!hasMember)
                          Padding(
                            padding: const EdgeInsets.only(top: 6),
                            child: Text(
                              l.payCreditNoMember,
                              style: TextStyle(
                                color: pal.textTertiary,
                                fontSize: 12.5,
                              ),
                            ),
                          ),
                        if (_credit) ..._creditPanel(context, quote),
                        const SizedBox(height: 14),
                        for (var i = 0; i < _rows.length; i++) ...[
                          _row(context, i, methods),
                          const SizedBox(height: 10),
                        ],
                        if (_rows.length < methods.length)
                          Align(
                            alignment: Alignment.centerLeft,
                            child: TextButton.icon(
                              onPressed: _busy
                                  ? null
                                  : () {
                                      final used = _rows
                                          .map((r) => r.method.id)
                                          .toSet();
                                      final next = methods.firstWhere(
                                        (m) => !used.contains(m.id),
                                        orElse: () => methods.first,
                                      );
                                      _rows.add(
                                        _PayRow(
                                          method: next,
                                          amount: formatMoney(
                                            _short,
                                            symbol: false,
                                          ),
                                        ),
                                      );
                                      _edited();
                                    },
                              icon: const Icon(Icons.add, size: 18),
                              label: Text(
                                _credit ? l.payCreditDpAdd : l.payAddMethod,
                              ),
                            ),
                          ),
                        if (depositOver)
                          Padding(
                            padding: const EdgeInsets.only(top: 4),
                            child: Text(
                              l.payDepositOver(formatMoney(deposit)),
                              style: TextStyle(
                                color: pal.danger,
                                fontWeight: FontWeight.w600,
                                fontSize: 12.5,
                              ),
                            ),
                          ),
                        const Divider(height: 24),
                        _kv(l.payPaid, formatMoney(_paid), pal),
                        if (_surcharge > Decimal.zero) ...[
                          _kv(
                            l.paySurcharge,
                            '+${formatMoney(_surcharge)}',
                            pal,
                          ),
                          _kv(
                            l.payCharged,
                            formatMoney(total + _surcharge),
                            pal,
                            color: pal.danger,
                            bold: true,
                          ),
                        ],
                        if (_credit)
                          _kv(
                            l.payCreditReceivable,
                            formatMoney(_receivable),
                            pal,
                            color: pal.danger,
                            bold: true,
                          )
                        else if (_short > Decimal.zero)
                          _kv(
                            l.payShortBy(formatMoney(_short)),
                            '',
                            pal,
                            color: pal.danger,
                          ),
                        if (_change > Decimal.zero)
                          _kv(
                            l.payChange,
                            formatMoney(_change),
                            pal,
                            color: pal.success,
                            bold: true,
                          ),
                        if (_error != null) ...[
                          const SizedBox(height: 10),
                          Container(
                            padding: const EdgeInsets.all(10),
                            decoration: BoxDecoration(
                              color: pal.dangerSoft,
                              borderRadius: BorderRadius.circular(10),
                            ),
                            child: Text(
                              _errorText(l),
                              style: TextStyle(
                                color: pal.dangerText,
                                fontSize: 13,
                              ),
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                ),
                // useSafeArea tidak mencakup sisi bawah: tanpa SafeArea tombol tertutup bar navigasi Android.
                SafeArea(
                  top: false,
                  child: Padding(
                    padding: const EdgeInsets.fromLTRB(20, 4, 20, 16),
                    child: FilledButton(
                      onPressed: _busy || !enough ? null : _submit,
                      child: Text(_busy ? l.payProcessing : l.paySubmit),
                    ),
                  ),
                ),
              ],
            );
          },
        ),
      ),
    );
  }

  String _errorText(AppLocalizations l) {
    final e = _error!;
    if (e.code == 'VALIDATION') {
      if (e.fields.values.contains('ERAPAY_NOT_PAID')) return l.errorEraNotPaid;
      final c = e.fields['credit'];
      if (c == 'CREDIT_NOT_NEEDED') return l.payCreditNotNeeded;
      if (c == 'MEMBER_REQUIRED') return l.payCreditNoMember;
    }
    return e.message(l);
  }

  /// Ringkasan syarat kredit member + persetujuan bila melewati limit.
  List<Widget> _creditPanel(BuildContext context, Quote? quote) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final c = quote?.credit;
    final r = _receivable;
    Widget kv(String k, String v, {bool bold = false}) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 2),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          Flexible(
            child: Text(
              k,
              style: TextStyle(color: pal.textTertiary, fontSize: 13),
            ),
          ),
          const SizedBox(width: 8),
          Text(
            v,
            style: TextStyle(
              fontSize: 13,
              fontWeight: bold ? FontWeight.w700 : FontWeight.w500,
            ),
          ),
        ],
      ),
    );
    return [
      const SizedBox(height: 10),
      Container(
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(
          color: pal.sunken,
          borderRadius: BorderRadius.circular(12),
        ),
        child: Column(
          children: [
            kv(
              l.payCreditDue,
              c != null && c.dueDays > 0
                  ? l.payCreditDueDays(c.dueDays)
                  : l.payCreditNoDue,
            ),
            if (c != null) ...[
              kv(
                l.payCreditLimit,
                c.limit > Decimal.zero
                    ? formatMoney(c.limit)
                    : l.payCreditNoLimit,
              ),
              kv(l.payCreditOutstanding, formatMoney(c.outstanding)),
              kv(l.payCreditAfter, formatMoney(c.outstanding + r), bold: true),
            ],
          ],
        ),
      ),
      // Tetap terpasang (disembunyikan) selama mode kredit, supaya PIN yang diketik tidak hilang saat DP diubah.
      Visibility(
        visible: _overLimit,
        maintainState: true,
        child: Padding(
          padding: const EdgeInsets.only(top: 10),
          child: Container(
            padding: const EdgeInsets.all(12),
            decoration: BoxDecoration(
              color: pal.warningSoft,
              borderRadius: BorderRadius.circular(12),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(
                  l.payCreditOverLimit,
                  style: TextStyle(
                    color: pal.warningText,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                const SizedBox(height: 8),
                if (ref.read(cartProvider).draft(forPay: true).approval != null)
                  Text(
                    l.payCreditSameApprover,
                    style: const TextStyle(fontSize: 12.5),
                  )
                else
                  ApproverFields(
                    key: _creditKey,
                    purpose: 'credit_limit',
                    enabled: !_busy,
                    onChanged: (a, p) => setState(() {
                      _creditApprover = a;
                      _creditPin = p;
                    }),
                  ),
              ],
            ),
          ),
        ),
      ),
    ];
  }

  Widget _kv(
    String k,
    String v,
    AppPalette pal, {
    Color? color,
    bool bold = false,
  }) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 3),
    child: Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: [
        Flexible(
          child: Text(k, style: TextStyle(color: color ?? pal.textTertiary)),
        ),
        const SizedBox(width: 8),
        Text(
          v,
          style: TextStyle(
            fontWeight: bold ? FontWeight.w800 : FontWeight.w600,
            color: color,
          ),
        ),
      ],
    ),
  );

  /// Panel QRIS EraPay di bawah baris bayar: tombol buat QR → QR + menunggu → lunas. Nota tersimpan otomatis saat lunas.
  Widget _eraPanel(BuildContext context, _PayRow r) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final c = r.charge;
    final amount = parseInput(r.amount.text);
    final fresh = _eraFresh(r);
    final needNew = c == null || !fresh || (c.isFinal && !c.isPaid);
    final partner =
        ref.watch(eraPayConfigProvider).asData?.value.partnerPayment ?? false;

    final Widget body;
    if (needNew) {
      body = Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (c != null && fresh && c.isFinal && !c.isPaid)
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: Text(
                switch (c.status) {
                  'expired' => l.payEraExpired,
                  'cancelled' => l.payEraCancelled,
                  _ => l.payEraFailed,
                },
                textAlign: TextAlign.center,
                style: TextStyle(
                  color: pal.danger,
                  fontWeight: FontWeight.w600,
                  fontSize: 13,
                ),
              ),
            ),
          if (!partner) // Partner Payment aktif menggantikan tombol Buat QR
            FilledButton.tonalIcon(
              onPressed: _busy || r.eraBusy || amount <= Decimal.zero
                  ? null
                  : () => _eraStart(r),
              icon: const Icon(Icons.qr_code_2),
              label: Text(
                r.eraBusy
                    ? l.payEraCreating
                    : c == null
                    ? l.payEraGenerate
                    : l.payEraRegenerate,
              ),
            ),
          if (partner)
            Padding(
              padding: const EdgeInsets.only(top: 8),
              child: FilledButton.tonalIcon(
                onPressed: _busy || r.eraBusy || amount <= Decimal.zero
                    ? null
                    : () => _eraStart(r, hosted: true),
                icon: const Icon(Icons.open_in_new),
                label: Text(l.payEraPartner),
              ),
            ),
          if (c == null)
            Padding(
              padding: const EdgeInsets.only(top: 6),
              child: Text(
                l.payEraNeedPaid,
                textAlign: TextAlign.center,
                style: TextStyle(color: pal.textTertiary, fontSize: 12),
              ),
            ),
        ],
      );
    } else if (c.isPaid) {
      body = Row(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Icon(Icons.check_circle, color: pal.success),
          const SizedBox(width: 8),
          Flexible(
            child: Text(
              l.payEraPaid,
              style: TextStyle(color: pal.success, fontWeight: FontWeight.w700),
            ),
          ),
        ],
      );
    } else {
      body = Column(
        children: [
          if (c.hosted)
            FilledButton.icon(
              onPressed: () => launchUrl(
                Uri.parse(c.qrValue),
                mode: LaunchMode.externalApplication,
              ),
              icon: const Icon(Icons.open_in_new),
              label: Text(l.payEraPartnerOpen),
            )
          else if (c.qrValue.isNotEmpty)
            Container(
              padding: const EdgeInsets.all(8),
              decoration: BoxDecoration(
                color:
                    Colors.white, // QR harus kontras tinggi di tema gelap juga
                borderRadius: BorderRadius.circular(10),
              ),
              child: GestureDetector(
                onTap: () => Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => QrViewerPage(
                      data: c.qrValue,
                      caption: l.payEraScan(formatMoney(c.payAmount ?? amount)),
                    ),
                  ),
                ),
                child: QrImageView(
                  data: c.qrValue,
                  size: 220,
                  backgroundColor: Colors.white,
                  errorCorrectionLevel: QrErrorCorrectLevel.M,
                ),
              ),
            ),
          const SizedBox(height: 8),
          if (!c.hosted)
            Text(
              l.payEraScan(formatMoney(c.payAmount ?? amount)),
              textAlign: TextAlign.center,
              style: const TextStyle(fontWeight: FontWeight.w600),
            ),
          if (c.payAmount != null) ...[
            Container(
              margin: const EdgeInsets.only(top: 6),
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
              decoration: BoxDecoration(
                border: Border.all(color: pal.border),
                borderRadius: BorderRadius.circular(10),
              ),
              child: Column(
                children: [
                  _kv(l.payEraBreakTotal, formatMoney(amount), pal),
                  _kv(
                    l.payEraBreakCode,
                    '+ ${formatMoney(c.payAmount! - amount)}',
                    pal,
                  ),
                  const Divider(height: 10),
                  _kv(
                    l.payEraBreakPay,
                    formatMoney(c.payAmount!),
                    pal,
                    bold: true,
                  ),
                ],
              ),
            ),
            Padding(
              padding: const EdgeInsets.only(top: 4),
              child: Text(
                l.payEraCodeNote(formatMoney(amount)),
                textAlign: TextAlign.center,
                style: TextStyle(color: pal.textTertiary, fontSize: 11.5),
              ),
            ),
          ],
          const SizedBox(height: 4),
          Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              const SizedBox(
                width: 14,
                height: 14,
                child: CircularProgressIndicator(strokeWidth: 2),
              ),
              const SizedBox(width: 8),
              Flexible(
                child: Text(
                  l.payEraWaiting,
                  style: TextStyle(color: pal.textTertiary, fontSize: 12),
                ),
              ),
            ],
          ),
          if (!c.hosted && c.payAmount != null && _eraFresh(r) && !_busy) ...[
            const SizedBox(height: 10),
            FilledButton.icon(
              onPressed: () => _eraWait(r),
              icon: const Icon(Icons.schedule),
              label: Text(l.payEraWaitBg),
            ),
            Padding(
              padding: const EdgeInsets.only(top: 4),
              child: Text(
                l.payEraWaitBgHint,
                textAlign: TextAlign.center,
                style: TextStyle(color: pal.textTertiary, fontSize: 11.5),
              ),
            ),
          ],
          if (_eraCanForce(r)) ...[
            const SizedBox(height: 10),
            Text(
              l.payEraForceHint,
              style: TextStyle(color: pal.textTertiary, fontSize: 11.5),
            ),
            if (!_eraForceOn)
              SizedBox(
                width: double.infinity,
                child: OutlinedButton.icon(
                  style: OutlinedButton.styleFrom(
                    foregroundColor: pal.accent,
                    side: BorderSide(color: pal.accent, width: 1.5),
                  ),
                  onPressed: _busy || r.eraBusy
                      ? null
                      : () => setState(() => _eraForceOn = true),
                  icon: const Icon(Icons.warning_amber, size: 18),
                  label: Text(
                    l.payEraForceShow,
                    textAlign: TextAlign.center,
                  ),
                ),
              ),
          ],
          if (_eraForceOn && _eraCanForce(r)) ...[
            ApproverFields(
              key: _eraForceKey,
              purpose: 'qris_force',
              enabled: !_busy,
              onChanged: (a, pin) => setState(() {
                _eraForceApprover = a;
                _eraForcePin = pin;
              }),
            ),
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton(
                onPressed: _busy
                    ? null
                    : () => setState(() {
                        _eraForceOn = false;
                        _eraForceApprover = null;
                        _eraForcePin = '';
                      }),
                child: Text(
                  MaterialLocalizations.of(context).cancelButtonLabel,
                ),
              ),
            ),
          ],
        ],
      );
    }

    return Padding(
      padding: const EdgeInsets.only(top: 8),
      child: Container(
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(
          color: pal.sunken,
          borderRadius: BorderRadius.circular(12),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            body,
            if (r.eraError != null)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(
                  r.eraError!.message(l),
                  textAlign: TextAlign.center,
                  style: TextStyle(color: pal.dangerText, fontSize: 12.5),
                ),
              ),
          ],
        ),
      ),
    );
  }

  Widget _row(BuildContext context, int i, List<PayMethodInfo> methods) {
    final l = AppLocalizations.of(context);
    final r = _rows[i];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            Expanded(
              flex: 5,
              child: DropdownButtonFormField<String>(
                initialValue: r.method.id,
                isExpanded: true,
                decoration: InputDecoration(labelText: l.payMethod),
                items: [
                  for (final m in methods)
                    DropdownMenuItem(
                      value: m.id,
                      child: Text(
                        m.hasFee
                            ? '${m.name} (${m.feeLabel}${m.feeByCustomer ? ' ↗' : ''})'
                            : m.name,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ),
                ],
                onChanged: _busy
                    ? null
                    : (v) {
                        r.method = methods.firstWhere((m) => m.id == v);
                        r.timer?.cancel(); // ganti metode: hentikan polling QR
                        // EraPay: nominal terkunci, isi otomatis dengan sisa tagihan.
                        if (_isEra(r)) {
                          final need = _needFor(r);
                          if (need > Decimal.zero) {
                            r.amount.text = formatMoney(need, symbol: false);
                          }
                        }
                        _edited();
                      },
              ),
            ),
            const SizedBox(width: 10),
            Expanded(
              flex: 5,
              child: TextField(
                controller: r.amount,
                enabled: !_busy,
                readOnly: _isEra(r), // nominal EraPay mengikuti tagihan
                keyboardType: const TextInputType.numberWithOptions(
                  decimal: true,
                ),
                inputFormatters: [const MoneyInputFormatter()],
                decoration: InputDecoration(labelText: l.payAmount),
                onChanged: (_) => _edited(),
              ),
            ),
            if (_rows.length > 1 || _credit)
              IconButton(
                onPressed: _busy
                    ? null
                    : () {
                        _rows.removeAt(i).dispose();
                        _edited();
                      },
                icon: const Icon(Icons.close),
              ),
          ],
        ),
        if (r.method.hasFee && parseInput(r.amount.text) > Decimal.zero)
          Padding(
            padding: const EdgeInsets.only(top: 6),
            child: Text(
              r.method.feeByCustomer
                  ? l.payFeeCustomer(
                      r.method.feeLabelFor(parseInput(r.amount.text)),
                      formatMoney(r.method.feeOf(parseInput(r.amount.text))),
                      formatMoney(
                        parseInput(r.amount.text) +
                            r.method.feeOf(parseInput(r.amount.text)),
                      ),
                    )
                  : l.payFeeStore(
                      r.method.feeLabelFor(parseInput(r.amount.text)),
                      formatMoney(r.method.feeOf(parseInput(r.amount.text))),
                    ),
              style: TextStyle(color: context.pal.warningText, fontSize: 12),
            ),
          ),
        if (r.method.isCash)
          Padding(
            padding: const EdgeInsets.only(top: 6),
            child: Wrap(
              spacing: 8,
              children: [
                ActionChip(
                  label: Text(l.payExact),
                  onPressed: _busy
                      ? null
                      : () {
                          final others = _rows
                              .where((x) => x != r)
                              .fold(
                                Decimal.zero,
                                (a, x) => a + parseInput(x.amount.text),
                              );
                          final need = _total - others;
                          r.amount.text = formatMoney(
                            need > Decimal.zero ? need : Decimal.zero,
                            symbol: false,
                          );
                          _edited();
                        },
                ),
                for (final v in quickCashAmounts(_needFor(r)))
                  ActionChip(
                    label: Text(formatMoney(v, symbol: false)),
                    onPressed: _busy
                        ? null
                        : () {
                            r.amount.text = formatMoney(v, symbol: false);
                            _edited();
                          },
                  ),
              ],
            ),
          )
        else if (_isEra(r))
          _eraPanel(context, r)
        else if (!r.method.isDeposit)
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: TextField(
              controller: r.ref,
              enabled: !_busy,
              decoration: InputDecoration(labelText: l.payRef),
              onChanged: (_) => _edited(),
            ),
          ),
      ],
    );
  }
}

/// Konfirmasi batal transaksi QRIS: PIN penyetuju `qris_force` diperiksa server sebelum keranjang dikosongkan.
class _CancelTxDialog extends ConsumerStatefulWidget {
  const _CancelTxDialog();

  @override
  ConsumerState<_CancelTxDialog> createState() => _CancelTxDialogState();
}

class _CancelTxDialogState extends ConsumerState<_CancelTxDialog> {
  final _fields = GlobalKey<ApproverFieldsState>();
  Approver? _approver;
  String _pin = '';
  bool _busy = false;
  ApiError? _error;

  Future<void> _confirm() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref.read(posRepositoryProvider).checkApproval(_approver!.id, _pin);
      if (mounted) Navigator.of(context).pop(true);
    } on ApiError catch (e) {
      if (!mounted) return;
      _fields.currentState?.clearPin();
      setState(() {
        _error = e;
        _busy = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final ready = _approver != null && RegExp(r'^\d{6}$').hasMatch(_pin);
    return AlertDialog(
      title: Text(l.payCancelTitle),
      content: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(l.payCancelBody),
            const SizedBox(height: 12),
            ApproverFields(
              key: _fields,
              purpose: 'qris_force',
              enabled: !_busy,
              onChanged: (a, p) => setState(() {
                _approver = a;
                _pin = p;
              }),
            ),
            if (_error != null)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(
                  _error!.message(l),
                  style: TextStyle(color: pal.dangerText, fontSize: 12.5),
                ),
              ),
          ],
        ),
      ),
      actions: [
        TextButton(
          onPressed: _busy ? null : () => Navigator.of(context).pop(false),
          child: Text(l.payCloseStay),
        ),
        FilledButton(
          onPressed: _busy || !ready ? null : _confirm,
          child: Text(l.payCancelConfirm),
        ),
      ],
    );
  }
}

/// Nominal tunai cepat di atas [need]: 50rb dan 100rb ditambah pecahan pembulatan ke atas (5rb, 10rb, 20rb, 50rb,
/// 100rb) yang paling dekat; paling banyak 4 pilihan, naik. Uang pas ditawarkan terpisah.
List<Decimal> quickCashAmounts(Decimal need) {
  if (need <= Decimal.zero) return const [];
  final out = <Decimal>{};
  for (final d in const [5000, 10000, 20000, 50000, 100000]) {
    final unit = Decimal.fromInt(d);
    final up =
        (need / unit).toDecimal(scaleOnInfinitePrecision: 6).ceil() * unit;
    if (up > need) out.add(up);
  }
  for (final fixed in const [50000, 100000]) {
    final v = Decimal.fromInt(fixed);
    if (v > need) out.add(v);
  }
  final sorted = out.toList()..sort();
  return sorted.take(4).toList();
}

/// Daftar barang yang akan dibeli (qty x nama + total baris) supaya kasir dan pelanggan memastikan sebelum membayar.
class _ItemsSummary extends StatelessWidget {
  const _ItemsSummary({required this.lines, required this.quote});

  final List<CartLine> lines;
  final Quote? quote;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final ql = quote != null && quote!.lines.length == lines.length
        ? quote!.lines
        : null;
    return Container(
      decoration: BoxDecoration(
        border: Border.all(color: pal.border),
        borderRadius: BorderRadius.circular(12),
      ),
      padding: const EdgeInsets.fromLTRB(12, 10, 12, 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            l.payItemsTitle,
            style: TextStyle(
              fontSize: 12.5,
              fontWeight: FontWeight.w700,
              color: pal.textTertiary,
            ),
          ),
          const SizedBox(height: 6),
          ConstrainedBox(
            constraints: const BoxConstraints(maxHeight: 150),
            child: ListView.builder(
              shrinkWrap: true,
              padding: EdgeInsets.zero,
              itemCount: lines.length,
              itemBuilder: (_, i) => Padding(
                padding: const EdgeInsets.symmetric(vertical: 3),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      '${formatQty(lines[i].qty)}x',
                      style: const TextStyle(fontWeight: FontWeight.w800),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        lines[i].options.isEmpty
                            ? lines[i].item.name
                            : '${lines[i].item.name} (${lines[i].optionText})',
                        maxLines: 2,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ),
                    if (ql != null) ...[
                      const SizedBox(width: 8),
                      Text(
                        formatMoney(ql[i].lineTotal),
                        style: const TextStyle(fontWeight: FontWeight.w600),
                      ),
                    ],
                  ],
                ),
              ),
            ),
          ),
          if (quote != null && quote!.serviceCharge > Decimal.zero)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 4),
              child: Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(
                    l.fnbServiceCharge(formatQty(quote!.servicePct)),
                    style: TextStyle(color: pal.textTertiary),
                  ),
                  Text(
                    formatMoney(quote!.serviceCharge),
                    style: const TextStyle(fontWeight: FontWeight.w600),
                  ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}
