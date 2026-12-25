import 'dart:async';

import 'package:decimal/decimal.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';

import '../../core/api/api_error.dart';
import '../../core/money/money.dart';
import '../../core/printing/printer_service.dart';
import '../../core/printing/printer_sheet.dart';
import '../../core/printing/recap_layout.dart';
import '../../core/session/session_controller.dart';
import '../../core/theme/app_theme.dart';
import '../../l10n/gen/app_localizations.dart';
import 'pos_controller.dart';
import 'pos_models.dart';
import 'pos_repository.dart';
import 'sales_models.dart';
import 'shift_dialog.dart';
import 'void_sale_dialog.dart';

/// Penjualan kasir ini pada rentang tanggal + jam + menit (default hari ini): daftar nota, laporan per metode bayar, cetak rekap
/// untuk cek fisik, dan detail nota (hanya baca; edit/batal tetap di web).
Future<void> showSalesTodayPage(BuildContext context) =>
    Navigator.of(context)
        .push<void>(MaterialPageRoute(builder: (_) => const _SalesTodayPage()));

class _SalesTodayPage extends ConsumerStatefulWidget {
  const _SalesTodayPage();

  @override
  ConsumerState<_SalesTodayPage> createState() => _SalesTodayPageState();
}

class _SalesTodayPageState extends ConsumerState<_SalesTodayPage> {
  final _search = TextEditingController();
  Timer? _debounce;
  int _seq = 0;
  SalesToday? _data;
  bool _loading = true;
  ApiError? _error;
  ShiftInfo? _shift;
  bool _printing = false;
  String? _actionError;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _search.dispose();
    super.dispose();
  }

  /// Penjualan shift berjalan; tanpa shift terbuka halaman menawarkan buka shift.
  Future<void> _load() async {
    final my = ++_seq;
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final shift = await ref.read(shiftProvider.future);
      if (my != _seq || !mounted) return;
      if (shift == null) {
        setState(() {
          _shift = null;
          _data = null;
        });
        return;
      }
      final r = await ref
          .read(posRepositoryProvider)
          .salesToday(shiftId: shift.id, q: _search.text.trim());
      if (my != _seq || !mounted) return;
      setState(() {
        _shift = shift;
        _data = r;
      });
    } on ApiError catch (e) {
      if (my == _seq && mounted) setState(() => _error = e);
    } finally {
      if (my == _seq && mounted) setState(() => _loading = false);
    }
  }

  Future<void> _openShift() async {
    if (await showOpenShiftDialog(context)) _load();
  }

  Future<void> _printRecap() async {
    final l = AppLocalizations.of(context);
    final d = _data;
    if (d == null) return;
    var settings = await ref.read(printerSettingsProvider.future);
    if (!settings.hasPrinter) {
      if (!mounted) return;
      await showPrinterSheet(context);
      settings = await ref.read(printerSettingsProvider.future);
      if (!settings.hasPrinter) return;
    }
    final session = ref.read(sessionProvider);
    final profile = session is SessionSignedIn ? session.profile : null;
    setState(() {
      _printing = true;
      _actionError = null;
    });
    try {
      // Rekap selalu seluruh shift, walau daftar sedang disaring dengan nomor nota.
      final full = _search.text.trim().isEmpty
          ? d
          : await ref
                .read(posRepositoryProvider)
                .salesToday(shiftId: _shift!.id);
      await ref
          .read(receiptPrinterProvider)
          .printLines(
            recapLines(
              full,
              settings.paper,
              l,
              tenant: profile?.tenant.name ?? '',
              outlet: profile?.outlet.name ?? '',
              cashier: profile?.user.name ?? '',
            ),
            settings,
          );
    } catch (e) {
      if (mounted) {
        setState(
          () => _actionError = e is ApiError
              ? e.message(l)
              : printErrorMessage(l, e),
        );
      }
    } finally {
      if (mounted) setState(() => _printing = false);
    }
  }

  void _onChanged(String _) {
    setState(() {});
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 300), _load);
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final d = _data;
    return Scaffold(
      appBar: AppBar(
        title: Text(l.salesTodayTitle),
        actions: [
          IconButton(
            tooltip: MaterialLocalizations.of(context)
                .refreshIndicatorSemanticLabel,
            icon: const Icon(Icons.refresh),
            onPressed: _loading ? null : _load,
          ),
        ],
      ),
      body: SafeArea(
        child: Column(
          children: [
            if (_shift != null)
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
                child: Text(
                  '${l.posPanelShift}: ${_shift!.docNo} · ${l.posShiftOpenedAt(DateFormat('d MMM HH:mm').format(_shift!.openedAt))}',
                  style: TextStyle(color: pal.textTertiary, fontSize: 12.5),
                ),
              ),
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
              child: TextField(
                controller: _search,
                onChanged: _onChanged,
                textInputAction: TextInputAction.search,
                decoration: InputDecoration(
                  hintText: l.salesTodaySearch,
                  prefixIcon: const Icon(Icons.search),
                  suffixIcon: _search.text.isEmpty
                      ? null
                      : IconButton(
                          icon: const Icon(Icons.close),
                          onPressed: () {
                            _search.clear();
                            _onChanged('');
                          },
                        ),
                  isDense: true,
                ),
              ),
            ),
            if (d != null) _Summary(data: d),
            if (d != null)
              _Actions(
                printing: _printing,
                onPrint: _printRecap,
                error: _actionError,
              ),
            if (_loading && d != null)
              const LinearProgressIndicator(minHeight: 2),
            Expanded(
              child: _error != null
                  ? Center(
                      child: Text(
                        _error!.message(l),
                        style: TextStyle(color: pal.danger),
                      ),
                    )
                  : !_loading && _shift == null
                  ? Center(
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Text(
                            l.posShiftNone,
                            style: TextStyle(color: pal.textTertiary),
                          ),
                          const SizedBox(height: 12),
                          FilledButton(
                            onPressed: _openShift,
                            child: Text(l.shiftOpenSubmit),
                          ),
                        ],
                      ),
                    )
                  : d == null
                  ? const Center(child: CircularProgressIndicator())
                  : d.rows.isEmpty
                  ? Center(
                      child: Text(
                        l.salesTodayEmpty,
                        style: TextStyle(color: pal.textTertiary),
                      ),
                    )
                  // Lazy: hanya nota yang terlihat dibangun (hasil sehari bisa ratusan).
                  : ListView.builder(
                      itemCount: 2 + d.rows.length,
                      itemBuilder: (_, i) {
                        if (i == 0) return _MethodReport(data: d);
                        if (i > d.rows.length) {
                          return d.truncated
                              ? Padding(
                                  padding: const EdgeInsets.all(16),
                                  child: Text(
                                    l.salesTodayTruncated,
                                    style: TextStyle(color: pal.warningText),
                                  ),
                                )
                              : const SizedBox.shrink();
                        }
                        final r = d.rows[i - 1];
                        return _SaleTile(
                          key: ValueKey(r.id),
                          row: r,
                          onVoided: _load,
                        );
                      },
                    ),
            ),
          ],
        ),
      ),
    );
  }
}

class _Summary extends StatelessWidget {
  const _Summary({required this.data});

  final SalesToday data;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.symmetric(horizontal: 16),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: pal.primarySoft,
        borderRadius: BorderRadius.circular(12),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            l.salesTodaySummary('${data.activeCount}', formatMoney(data.total)),
            style: TextStyle(fontWeight: FontWeight.w800, color: pal.primary),
          ),
          if (data.returnsCount > 0 && data.returnsTotal != null) ...[
            const SizedBox(height: 4),
            Text(
              '${l.salesReturnsRow('${data.returnsCount}')}: -${formatMoney(data.returnsTotal!)}'
              '  ·  ${l.salesNetTotal}: ${formatMoney(data.netTotal ?? data.total)}',
              style: const TextStyle(fontSize: 12.5),
            ),
          ],
        ],
      ),
    );
  }
}

class _Actions extends StatelessWidget {
  const _Actions({
    required this.printing,
    required this.onPrint,
    required this.error,
  });

  final bool printing;
  final VoidCallback onPrint;
  final String? error;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    Widget spin() => const SizedBox(
      width: 16,
      height: 16,
      child: CircularProgressIndicator(strokeWidth: 2),
    );
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 8, 16, 4),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: OutlinedButton.icon(
                  onPressed: printing ? null : onPrint,
                  icon: printing ? spin() : const Icon(Icons.print_outlined),
                  label: Text(l.salesPrintRecap),
                ),
              ),
            ],
          ),
          if (error != null)
            Padding(
              padding: const EdgeInsets.only(top: 4),
              child: Text(
                error!,
                style: TextStyle(color: pal.danger, fontSize: 12.5),
              ),
            ),
        ],
      ),
    );
  }
}

/// Laporan penjualan per metode bayar (tunai, QRIS, ...) + isi laci yang seharusnya ada (cek fisik) + uang lain.
class _MethodReport extends StatelessWidget {
  const _MethodReport({required this.data});

  final SalesToday data;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    if (data.byMethod.isEmpty && data.drawer.isEmpty) {
      return const SizedBox.shrink();
    }
    Widget line(String k, String v, {bool bold = false, String? sub}) =>
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 2),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      k,
                      style: TextStyle(
                        fontWeight: bold ? FontWeight.w800 : FontWeight.w500,
                      ),
                    ),
                    if (sub != null)
                      Text(
                        sub,
                        style: TextStyle(
                          fontSize: 11.5,
                          color: pal.textTertiary,
                        ),
                      ),
                  ],
                ),
              ),
              Text(
                v,
                style: TextStyle(
                  fontWeight: bold ? FontWeight.w800 : FontWeight.w600,
                ),
              ),
            ],
          ),
        );
    Widget title(String t) => Padding(
      padding: const EdgeInsets.only(top: 10, bottom: 2),
      child: Text(
        t,
        style: TextStyle(
          fontSize: 12,
          fontWeight: FontWeight.w700,
          color: pal.textTertiary,
        ),
      ),
    );
    String signed(Decimal v) =>
        '${v > Decimal.zero ? '+' : ''}${formatMoney(v)}';
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 4, 16, 4),
      child: Card(
        margin: EdgeInsets.zero,
        child: ExpansionTile(
          initiallyExpanded: true,
          shape: const Border(),
          collapsedShape: const Border(),
          leading: const Icon(Icons.account_balance_wallet_outlined),
          title: Text(
            l.salesMethodsTitle,
            style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 14.5),
          ),
          childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
          expandedCrossAxisAlignment: CrossAxisAlignment.start,
          children: [
            for (final m in data.byMethod)
              line(
                m.name,
                formatMoney(m.amount),
                sub: l.salesMethodNotes('${data.notesFor(m.name)}'),
              ),
            if (data.credit != null && data.credit! > Decimal.zero)
              line(l.salesCreditRow, formatMoney(data.credit!)),
            if (data.surcharge != null && data.surcharge! > Decimal.zero)
              line(l.salesSurchargeRow, formatMoney(data.surcharge!)),
            if (data.flows.isNotEmpty) ...[
              title(l.salesFlowsTitle),
              for (final f in data.flows)
                line('${flowLabel(l, f.source)} · ${f.name}', signed(f.amount)),
            ],
            if (data.drawer.isNotEmpty) ...[
              title(l.salesDrawerTitle),
              for (final m in data.drawer)
                line(m.name, formatMoney(m.amount), bold: m.kind == 'cash'),
            ],
          ],
        ),
      ),
    );
  }
}

class _SaleTile extends ConsumerStatefulWidget {
  const _SaleTile({super.key, required this.row, required this.onVoided});

  final SaleRow row;
  final VoidCallback onVoided;

  @override
  ConsumerState<_SaleTile> createState() => _SaleTileState();
}

class _SaleTileState extends ConsumerState<_SaleTile> {
  Future<SaleDetailInfo>? _detail;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final r = widget.row;
    final pays = [
      ...r.payNames,
      if (r.receivable > Decimal.zero) l.saleCreditBadge,
    ].join(', ');
    return ExpansionTile(
      key: PageStorageKey(r.id),
      onExpansionChanged: (open) {
        if (open && _detail == null) {
          final f = ref.read(posRepositoryProvider).saleDetail(r.id);
          setState(() {
            _detail = f;
          });
        }
      },
      title: Row(
        children: [
          Expanded(
            child: Text(
              r.docNo,
              style: TextStyle(
                fontWeight: FontWeight.w700,
                decoration: r.isVoid ? TextDecoration.lineThrough : null,
              ),
            ),
          ),
          Text(
            formatMoney(r.total),
            style: TextStyle(
              fontWeight: FontWeight.w800,
              color: r.isVoid ? pal.textTertiary : null,
            ),
          ),
        ],
      ),
      subtitle: Wrap(
        spacing: 8,
        children: [
          Text(
            DateFormat('dd/MM HH:mm').format(r.createdAt),
            style: TextStyle(color: pal.textTertiary, fontSize: 12),
          ),
          if (pays.isNotEmpty)
            Text(pays, style: TextStyle(color: pal.textTertiary, fontSize: 12)),
          if (r.isVoid)
            Text(
              l.saleVoidBadge,
              style: TextStyle(
                color: pal.danger,
                fontSize: 12,
                fontWeight: FontWeight.w800,
              ),
            ),
          if (r.returned > Decimal.zero)
            Text(
              l.saleReturnedBadge(formatMoney(r.returned)),
              style: TextStyle(color: pal.warningText, fontSize: 12),
            ),
        ],
      ),
      childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
      expandedCrossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (_detail != null)
          FutureBuilder<SaleDetailInfo>(
            future: _detail,
            builder: (context, snap) {
              if (snap.hasError) {
                final e = snap.error;
                return Text(
                  e is ApiError ? e.message(l) : l.errorUnknown,
                  style: TextStyle(color: pal.danger),
                );
              }
              if (!snap.hasData) {
                return const Padding(
                  padding: EdgeInsets.all(8),
                  child: LinearProgressIndicator(minHeight: 2),
                );
              }
              return SaleDetailBody(
                d: snap.data!,
                saleId: r.id,
                onVoided: widget.onVoided,
              );
            },
          ),
      ],
    );
  }
}

/// "Cek Status" nota QRIS EraPay yang disimpan paksa: server menanyakan EraPay sekarang (lunas → penanda hilang,
/// tidak lunas → nota dibatalkan otomatis, sama seperti penjadwal).
class _EraCheckButton extends ConsumerStatefulWidget {
  const _EraCheckButton({required this.saleId, this.onVoided});

  final String saleId;
  final VoidCallback? onVoided;

  @override
  ConsumerState<_EraCheckButton> createState() => _EraCheckButtonState();
}

class _EraCheckButtonState extends ConsumerState<_EraCheckButton> {
  bool _busy = false;
  String? _result; // paid | voided | settled setelah dicek; null = belum / masih menunggu

  Future<void> _check() async {
    final l = AppLocalizations.of(context);
    final messenger = ScaffoldMessenger.of(context);
    setState(() => _busy = true);
    try {
      final r = await ref
          .read(posRepositoryProvider)
          .checkEraPay(widget.saleId);
      if (!mounted) return;
      if (r == 'pending') {
        messenger.showSnackBar(SnackBar(content: Text(l.eraCheckStillPending)));
      } else {
        setState(() => _result = r);
        if (r == 'voided') widget.onVoided?.call();
      }
    } on ApiError catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.message(l))));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    if (_result != null) {
      final voided = _result == 'voided';
      return Padding(
        padding: const EdgeInsets.only(top: 6),
        child: Text(
          voided ? l.eraCheckVoided : l.eraCheckPaid,
          style: TextStyle(
            color: voided ? pal.danger : pal.success,
            fontWeight: FontWeight.w700,
          ),
        ),
      );
    }
    return OutlinedButton.icon(
      onPressed: _busy ? null : _check,
      icon: _busy
          ? const SizedBox(
              width: 16,
              height: 16,
              child: CircularProgressIndicator(strokeWidth: 2),
            )
          : const Icon(Icons.sync),
      label: Text(l.eraCheckStatus),
    );
  }
}

class SaleDetailBody extends ConsumerWidget {
  const SaleDetailBody({
    super.key,
    required this.d,
    required this.saleId,
    this.onVoided,
  });

  final SaleDetailInfo d;
  final String saleId;

  /// Bila diisi dan pengguna berizin, tombol Batalkan nota tampil; dipanggil setelah nota berhasil dibatalkan.
  final VoidCallback? onVoided;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final session = ref.watch(sessionProvider);
    // Sama dengan route server: POST /sales/{id}/void butuh izin hapus pada sales_orders; hanya nota 'completed' yang bisa batal.
    final canVoid =
        onVoided != null &&
        d.status == 'completed' &&
        session is SessionSignedIn &&
        session.profile.permissions.can('sales_orders', 'delete');
    Widget kv(String k, Decimal v, {bool bold = false}) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 1),
      child: Row(
        children: [
          Expanded(
            child: Text(
              k,
              style: TextStyle(fontWeight: bold ? FontWeight.w800 : null),
            ),
          ),
          Text(
            formatMoney(v),
            style: TextStyle(fontWeight: bold ? FontWeight.w800 : null),
          ),
        ],
      ),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          [
            l.saleDetailCashier(d.cashier),
            if (d.member.isNotEmpty) l.saleDetailMember(d.member),
          ].join(' · '),
          style: TextStyle(color: pal.textTertiary, fontSize: 12.5),
        ),
        if (d.voidReason.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(top: 4),
            child: Text(
              l.saleVoidReason(d.voidReason),
              style: TextStyle(color: pal.danger, fontSize: 12.5),
            ),
          ),
        const SizedBox(height: 8),
        for (final ln in d.lines)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 3),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        ln.name,
                        style: const TextStyle(fontWeight: FontWeight.w600),
                      ),
                      Text(
                        '${formatQty(ln.qty)} ${ln.unit} × ${formatMoney(ln.unitPrice)}'
                        '${ln.discount > Decimal.zero ? ' − ${formatMoney(ln.discount)}' : ''}',
                        style: TextStyle(color: pal.textTertiary, fontSize: 12),
                      ),
                    ],
                  ),
                ),
                Text(
                  formatMoney(ln.lineTotal),
                  style: const TextStyle(fontWeight: FontWeight.w600),
                ),
              ],
            ),
          ),
        const Divider(height: 18),
        kv(l.saleSubtotal, d.subtotal),
        if (d.discount > Decimal.zero) kv(l.saleDiscount, d.discount),
        if (d.serviceCharge > Decimal.zero)
          kv(l.fnbServiceCharge(formatQty(d.servicePct)), d.serviceCharge),
        if (d.tax > Decimal.zero) kv(l.saleTax, d.tax),
        if (d.otherCost > Decimal.zero) kv(l.saleOtherCost, d.otherCost),
        kv(l.saleTotal, d.total, bold: true),
        const SizedBox(height: 6),
        for (final p in d.payments) kv(p.name, p.amount),
        if (d.change > Decimal.zero) kv(l.saleChange, d.change),
        if (d.receivable > Decimal.zero) kv(l.saleReceivable, d.receivable),
        const SizedBox(height: 10),
        if (d.eraPending && d.status == 'completed')
          Center(
            child: _EraCheckButton(saleId: saleId, onVoided: onVoided),
          ),
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(
              child: PrintReceiptButton(saleId: saleId, reprint: true),
            ),
            if (canVoid) ...[
              const SizedBox(width: 10),
              Expanded(
                child: OutlinedButton.icon(
                  style: OutlinedButton.styleFrom(
                    foregroundColor: pal.danger,
                    side: BorderSide(color: pal.danger, width: 1.5),
                  ),
                  icon: const Icon(Icons.block),
                  label: Text(l.saleBtnVoid),
                  onPressed: () async {
                    final done = await showVoidSaleDialog(
                      context,
                      saleId: saleId,
                      docNo: d.docNo,
                    );
                    if (done) onVoided!();
                  },
                ),
              ),
            ],
          ],
        ),
      ],
    );
  }
}
