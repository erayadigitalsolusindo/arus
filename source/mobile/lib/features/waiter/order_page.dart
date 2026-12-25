import 'dart:async';

import 'package:decimal/decimal.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:uuid/uuid.dart';

import '../../core/api/api_error.dart';
import '../../core/money/money.dart';
import '../../core/theme/app_theme.dart';
import '../../l10n/gen/app_localizations.dart';
import '../pos/pos_controller.dart';
import '../pos/pos_models.dart';
import '../pos/pos_page.dart';
import '../pos/void_sale_dialog.dart';
import 'orders.dart';

/// Satu keranjang pelayan per tujuan, supaya item satu meja tidak tercampur ke meja lain.
String tableSlot(String id) => 'table.$id';
String orderSlot(String id) => 'order.$id';
const newSlot = 'new';

/// Pesanan satu meja: [order] null = pesanan baru di [table] (atau tanpa meja). Item baru dikirim ke dapur; pembayaran di
/// kasir.
class OrderPage extends ConsumerStatefulWidget {
  const OrderPage({super.key, this.table, this.order});

  final FnbTable? table;
  final OrderInfo? order;

  @override
  ConsumerState<OrderPage> createState() => _OrderPageState();
}

class _OrderPageState extends ConsumerState<OrderPage> {
  late OrderInfo? _order = widget.order;
  late final _label = TextEditingController();
  bool _busy = false;
  ApiError? _error;

  static const _maxLabel = 60;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) async {
      final o = _order;
      final table = widget.table;
      await ref
          .read(cartProvider.notifier)
          .restore(
            slot: o != null
                ? orderSlot(o.id)
                : table != null
                ? tableSlot(table.id)
                : newSlot,
            service: table != null ? 'dine_in' : 'takeaway',
          );
      if (!mounted) return;
      _label.text = ref.read(cartProvider).note;
      if (o != null) await _reload();
    });
  }

  @override
  void dispose() {
    _label.dispose();
    super.dispose();
  }

  /// Isi terbaru dari server. Pesanan yang sudah dibayar/digabung/dibatalkan perangkat lain tidak punya quote.
  Future<void> _reload() async {
    final id = _order?.id;
    if (id == null) return;
    try {
      final o = await ref.read(ordersRepositoryProvider).get(id);
      if (!mounted || _order?.id != id) return;
      setState(() {
        _order = o;
        if (o.quote == null) _error = ApiError(code: 'ORDER_CLOSED');
      });
    } on ApiError catch (e) {
      if (mounted) setState(() => _error = e);
    }
  }

  /// Jalankan satu aksi ke server; galat ditampilkan dan isi pesanan dimuat ulang (perangkat lain mungkin mengubahnya).
  Future<bool> _run(Future<void> Function() action) async {
    if (_busy) return false;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await action();
      return true;
    } on ApiError catch (e) {
      if (!e.isNetwork) await _reload();
      if (mounted) setState(() => _error = e);
      return false;
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  void _done(String text) {
    ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(text)));
    Navigator.of(context).pop();
  }

  Future<void> _send() async {
    final l = AppLocalizations.of(context);
    final ctrl = ref.read(cartProvider.notifier);
    final cart = ref.read(cartProvider);
    final key = cart.sendKey ?? const Uuid().v4();
    OrderInfo? sent;
    await _run(() async {
      await ctrl.setSendKey(key);
      try {
        sent = await ref
            .read(ordersRepositoryProvider)
            .send(
              cart.draft(),
              orderId: _order?.id,
              tableId: widget.table?.id,
              label: cart.note,
              idempotencyKey: key,
            );
      } on ApiError catch (e) {
        // Isi boleh diubah lagi hanya bila server pasti belum mencatatnya: kiriman pertama ditolak, atau kiriman ulang ditolak
        // setelah server memeriksa kuncinya (400/404/409/422; bukan 401/403/429 yang ditolak sebelum itu).
        if (!e.isUncertain &&
            (!cart.locked || const {400, 404, 409, 422}.contains(e.status))) {
          await ctrl.setSendKey(null);
        }
        rethrow;
      }
      ctrl.clear();
    });
    if (sent == null || !mounted) return;
    HapticFeedback.mediumImpact();
    _done(l.waiterSent(sent!.title(l)));
  }

  Future<void> _discard() async {
    final l = AppLocalizations.of(context);
    final locked = ref.read(cartProvider).locked;
    final ok = await _confirm(
      l.waiterDiscard,
      locked ? l.waiterDiscardAsk : null,
    );
    if (ok) ref.read(cartProvider.notifier).clear();
  }

  Future<bool> _confirm(String title, String? body) async =>
      await showDialog<bool>(
        context: context,
        builder: (ctx) {
          final m = MaterialLocalizations.of(ctx);
          return AlertDialog(
            title: Text(title),
            content: body == null ? null : Text(body),
            actions: [
              TextButton(
                onPressed: () => Navigator.of(ctx).pop(false),
                child: Text(m.cancelButtonLabel),
              ),
              FilledButton(
                style: FilledButton.styleFrom(minimumSize: const Size(0, 44)),
                onPressed: () => Navigator.of(ctx).pop(true),
                child: Text(m.okButtonLabel),
              ),
            ],
          );
        },
      ) ??
      false;

  Future<T?> _pick<T>(String title, String hint, List<(T, String)> items) =>
      showModalBottomSheet<T>(
        context: context,
        showDragHandle: true,
        isScrollControlled: true,
        useSafeArea: true,
        builder: (ctx) => ListView(
          shrinkWrap: true,
          children: [
            ListTile(
              title: Text(
                title,
                style: const TextStyle(fontWeight: FontWeight.w800),
              ),
              subtitle: Text(hint),
            ),
            for (final (v, text) in items)
              ListTile(
                title: Text(text),
                onTap: () => Navigator.of(ctx).pop(v),
              ),
          ],
        ),
      );

  Future<void> _move() async {
    final l = AppLocalizations.of(context);
    final f = ref.read(floorProvider).value;
    if (f == null) return;
    final t = await _pick(l.waiterMove, l.waiterMoveHint, [
      for (final t in f.tables)
        if (f.orderAt(t.id) == null)
          (t, [t.name, if (t.area.isNotEmpty) t.area].join(' · ')),
    ]);
    if (t == null || !mounted) return;
    final ok = await _run(
      () => ref.read(ordersRepositoryProvider).move(_order!.id, t.id),
    );
    if (ok && mounted) _done(l.waiterMoved(t.name));
  }

  Future<void> _merge() async {
    final l = AppLocalizations.of(context);
    final messenger = ScaffoldMessenger.of(context);
    if (!ref.read(cartProvider).isEmpty) {
      messenger.showSnackBar(SnackBar(content: Text(l.waiterUnsentFirst)));
      return;
    }
    // Pesanan yang sudah dibayar sebagian tidak bisa digabung (server: ORDER_PARTLY_PAID).
    final others = [
      for (final o in ref.read(floorProvider).value?.orders ?? <OrderInfo>[])
        if (o.id != _order!.id && o.paid == null) (o, o.title(l)),
    ];
    if (others.isEmpty) {
      messenger.showSnackBar(SnackBar(content: Text(l.waiterMergeEmpty)));
      return;
    }
    final into = await _pick(l.waiterMerge, l.waiterMergeHint, others);
    if (into == null || !mounted) return;
    final target = into.title(l);
    if (!await _confirm(
          l.waiterMerge,
          l.waiterMergeAsk(_order!.title(l), target),
        ) ||
        !mounted) {
      return;
    }
    final ok = await _run(
      () => ref.read(ordersRepositoryProvider).merge(_order!.id, into.id),
    );
    if (ok && mounted) _done(l.waiterMerged(target));
  }

  Future<void> _cancelLine(QuoteLine line) async {
    final l = AppLocalizations.of(context);
    final repo = ref.read(ordersRepositoryProvider);
    final id = _order!.id;
    final key = const Uuid().v4();
    await showCancelDialog(
      context,
      title: l.waiterCancelItem(line.name),
      confirm: l.waiterCancelItem(line.name),
      hint: l.waiterCancelHint,
      submit: (reason, approverId, pin) => repo.cancelLine(
        id,
        line,
        reason: reason,
        approverId: approverId,
        pin: pin,
        idempotencyKey: key,
      ),
    );
    // Gagal pun bisa berarti pesanannya baru diubah perangkat lain.
    if (mounted) await _reload();
  }

  Future<void> _serve(String lineId) => _run(() async {
    await ref.read(ordersRepositoryProvider).serve([lineId]);
    await ref.read(floorProvider.notifier).refresh();
  });

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final o = _order;
    final cart = ref.watch(cartProvider);
    final wide = MediaQuery.sizeOf(context).width >= 840;
    // Perangkat lain mengubah pesanan ini: ambil isi terbarunya.
    ref.listen(floorProvider, (prev, next) {
      OrderInfo? mine(AsyncValue<Floor>? v) =>
          v?.value?.orders.where((x) => x.id == _order?.id).firstOrNull;
      final a = mine(prev), b = mine(next);
      if (_order == null || _busy || next.value?.stale != false) return;
      if (a?.total != b?.total ||
          a?.paid != b?.paid ||
          a?.deposit != b?.deposit ||
          a?.lineCount != b?.lineCount ||
          a?.tableId != b?.tableId) {
        _reload();
      }
    });

    final open = o != null && o.quote != null;
    final menu = AbsorbPointer(
      absorbing: cart.locked || _busy,
      child: Opacity(
        opacity: cart.locked ? 0.4 : 1,
        child: const ProductPane(waiter: true),
      ),
    );
    final detail = Column(
      children: [
        Expanded(child: _detail(cart)),
        _SendBar(busy: _busy, onSend: _send, onDiscard: _discard),
      ],
    );
    final actions = [
      if (open)
        PopupMenuButton<VoidCallback>(
          enabled: !_busy,
          onSelected: (f) => f(),
          itemBuilder: (_) => [
            PopupMenuItem(value: _move, child: Text(l.waiterMove)),
            if (o.paid == null)
              PopupMenuItem(value: _merge, child: Text(l.waiterMerge)),
          ],
        ),
    ];
    final title = Text(
      o != null && o.queueNo > 0
          ? o.title(l)
          : widget.table?.name ?? l.waiterTabOrder,
      overflow: TextOverflow.ellipsis,
    );
    if (wide) {
      return Scaffold(
        appBar: AppBar(title: title, actions: actions),
        body: Row(
          children: [
            Expanded(child: menu),
            VerticalDivider(width: 1, color: context.pal.border),
            SizedBox(width: 380, child: detail),
          ],
        ),
      );
    }
    return DefaultTabController(
      length: 2,
      // Pesanan yang sudah ada dibuka di isinya; pesanan baru langsung ke menu.
      initialIndex: o == null ? 0 : 1,
      child: Scaffold(
        appBar: AppBar(
          title: title,
          actions: actions,
          bottom: TabBar(
            tabs: [
              Tab(text: l.waiterTabMenu),
              Tab(
                child: Badge(
                  isLabelVisible: !cart.isEmpty,
                  label: Text(formatQty(cart.itemCount)),
                  offset: const Offset(18, -6),
                  child: Text(l.waiterTabOrder),
                ),
              ),
            ],
          ),
        ),
        body: TabBarView(children: [menu, detail]),
      ),
    );
  }

  Widget _detail(CartState cart) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final o = _order;
    final q = cart.quote;
    final sent = o?.quote;
    final floor = ref.watch(floorProvider).value;
    Widget head(String s) => Padding(
      padding: const EdgeInsets.only(top: 14, bottom: 4),
      child: Text(s, style: const TextStyle(fontWeight: FontWeight.w800)),
    );
    Widget kv(String k, Decimal v, {bool bold = false}) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 2),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.spaceBetween,
        children: [
          Expanded(
            child: Text(
              k,
              style: TextStyle(color: bold ? null : pal.textTertiary),
            ),
          ),
          Text(
            formatMoney(v),
            style: TextStyle(fontWeight: bold ? FontWeight.w800 : null),
          ),
        ],
      ),
    );

    return ListView(
      padding: const EdgeInsets.fromLTRB(14, 8, 14, 14),
      children: [
        if (cart.locked && !_busy)
          _Warn(text: l.waiterUnsent, icon: Icons.cloud_off),
        if (_error != null && !(cart.locked && _error!.isNetwork))
          _Warn(text: _error!.message(l), icon: Icons.error_outline),
        if (o == null) ...[
          if (widget.table == null && cart.service.isNotEmpty) ...[
            const SizedBox(height: 6),
            ServicePicker(
              value: cart.service,
              onChanged: cart.locked
                  ? null
                  : ref.read(cartProvider.notifier).setService,
            ),
          ],
          const SizedBox(height: 10),
          TextField(
            controller: _label,
            enabled: !cart.locked && !_busy,
            maxLength: _maxLabel,
            decoration: InputDecoration(
              labelText: l.waiterGuest,
              counterText: '',
            ),
            onChanged: ref.read(cartProvider.notifier).setNote,
          ),
        ],
        if (cart.isEmpty && sent == null && _error == null && o == null)
          Padding(
            padding: const EdgeInsets.all(28),
            child: Text(
              l.waiterEmpty,
              textAlign: TextAlign.center,
              style: TextStyle(color: pal.textTertiary),
            ),
          ),
        if (!cart.isEmpty) ...[
          head(l.waiterNewItems),
          for (final (i, line) in cart.lines.indexed)
            CartRow(
              line: line,
              waiter: true,
              quote: q != null && q.lines.length == cart.lines.length
                  ? q.lines[i]
                  : null,
            ),
          if (cart.quoteError != null)
            Text(
              cart.quoteError!.message(l),
              style: TextStyle(color: pal.dangerText),
            )
          else if (q != null)
            kv(l.waiterEstimate, q.total),
        ],
        if (sent != null) ...[
          head(l.waiterOrdered),
          for (final x in sent.lines)
            _SentRow(
              line: x,
              status: floor?.statusOf(x.lineId) ?? '',
              onServe: _busy ? null : () => _serve(x.lineId),
              onCancel: _busy ? null : () => _cancelLine(x),
            ),
          const Divider(),
          if (sent.serviceCharge > Decimal.zero)
            kv(
              l.fnbServiceCharge(formatQty(sent.servicePct)),
              sent.serviceCharge,
            ),
          if (o!.paid != null || o.deposit != null) ...[
            kv(l.waiterTotal, (o.paid ?? Decimal.zero) + sent.total),
            if (o.paid != null) kv(l.waiterPaid, o.paid!),
            if (o.deposit != null) kv(l.waiterDeposit, o.deposit!),
            kv(l.waiterRemaining, o.due(sent.total), bold: true),
          ] else
            kv(l.waiterTotal, sent.total, bold: true),
        ],
        for (final c in o?.cancels ?? const <OrderCancel>[])
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  '${formatQty(c.qty)}x ${c.name}',
                  style: TextStyle(
                    color: pal.textTertiary,
                    decoration: TextDecoration.lineThrough,
                  ),
                ),
                Text(
                  '${c.reason} · ${l.waiterCancelledBy(c.by, c.approvedBy)}',
                  style: TextStyle(fontSize: 12, color: pal.textTertiary),
                ),
              ],
            ),
          ),
      ],
    );
  }
}

/// Item yang sudah dikirim: status dapur, tandai tersaji, dan batal (dengan PIN penyetuju).
class _SentRow extends StatelessWidget {
  const _SentRow({
    required this.line,
    required this.status,
    required this.onServe,
    required this.onCancel,
  });

  final QuoteLine line;
  final String status;
  final VoidCallback? onServe;
  final VoidCallback? onCancel;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final detail = [
      if (line.options.isNotEmpty) line.options,
      if (line.note.isNotEmpty) line.note,
    ].join(' · ');
    final (label, color) = switch (status) {
      'new' => (l.waiterStatusNew, pal.textTertiary),
      'cooking' => (l.waiterStatusCooking, pal.warningText),
      'ready' => (l.waiterStatusReady, pal.success),
      'served' => (l.waiterServed, pal.textTertiary),
      _ => ('', pal.textTertiary),
    };
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  '${formatQty(line.qty ?? Decimal.one)}x ${line.name}',
                  style: const TextStyle(fontWeight: FontWeight.w600),
                ),
                if (detail.isNotEmpty)
                  Text(
                    detail,
                    style: TextStyle(fontSize: 12.5, color: pal.textTertiary),
                  ),
                if (label.isNotEmpty)
                  Text(
                    label,
                    style: TextStyle(
                      fontSize: 12.5,
                      fontWeight: FontWeight.w700,
                      color: color,
                    ),
                  ),
                if (status == 'ready')
                  FilledButton(
                    style: FilledButton.styleFrom(
                      minimumSize: const Size(0, 40),
                    ),
                    onPressed: onServe,
                    child: Text(l.waiterServed),
                  ),
              ],
            ),
          ),
          Text(formatMoney(line.lineTotal)),
          IconButton(
            tooltip: l.waiterCancelItem(line.name),
            icon: Icon(Icons.close, size: 20, color: pal.dangerText),
            onPressed: onCancel,
          ),
        ],
      ),
    );
  }
}

class _SendBar extends ConsumerWidget {
  const _SendBar({
    required this.busy,
    required this.onSend,
    required this.onDiscard,
  });

  final bool busy;
  final VoidCallback onSend;
  final VoidCallback onDiscard;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = AppLocalizations.of(context);
    final cart = ref.watch(cartProvider);
    if (cart.isEmpty) return const SizedBox.shrink();
    return Material(
      color: context.pal.surface,
      elevation: 8,
      child: SafeArea(
        top: false,
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Row(
            children: [
              IconButton(
                tooltip: l.waiterDiscard,
                icon: const Icon(Icons.delete_outline),
                onPressed: busy ? null : onDiscard,
              ),
              const SizedBox(width: 8),
              Expanded(
                child: FilledButton(
                  onPressed: !busy && (cart.locked || cart.canPay)
                      ? onSend
                      : null,
                  child: Text(
                    busy
                        ? l.waiterSending
                        : cart.locked
                        ? l.waiterResend
                        : l.waiterSend(cart.lines.length),
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _Warn extends StatelessWidget {
  const _Warn({required this.text, required this.icon});

  final String text;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    final pal = context.pal;
    return Container(
      margin: const EdgeInsets.symmetric(vertical: 4),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: pal.dangerSoft,
        borderRadius: BorderRadius.circular(12),
      ),
      child: Row(
        children: [
          Icon(icon, color: pal.dangerText),
          const SizedBox(width: 10),
          Expanded(
            child: Text(
              text,
              style: TextStyle(
                color: pal.dangerText,
                fontWeight: FontWeight.w700,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
