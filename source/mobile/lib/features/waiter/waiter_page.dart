import 'dart:async';

import 'package:decimal/decimal.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/api/api_error.dart';
import '../../core/money/money.dart';
import '../../core/outlet/outlet_switcher.dart';
import '../../core/session/session_controller.dart';
import '../../core/settings/settings_button.dart';
import '../../core/theme/app_theme.dart';
import '../../l10n/gen/app_localizations.dart';
import '../pos/fnb.dart';
import '../pos/pos_controller.dart';
import 'order_page.dart';
import 'orders.dart';

/// Layar pelayan (FR-RES-05): meja, pesanan terbuka, dan yang siap diantar. Tanpa pembayaran.
class WaiterPage extends ConsumerStatefulWidget {
  const WaiterPage({super.key});

  @override
  ConsumerState<WaiterPage> createState() => _WaiterPageState();
}

class _WaiterPageState extends ConsumerState<WaiterPage> {
  // shortcut: dimuat ulang tiap 10 detik selama aplikasi di layar; pakai SSE /kitchen/stream bila perangkat pelayan banyak.
  static const _every = Duration(seconds: 10);
  Timer? _timer;

  /// Keranjang yang belum terkirim, per meja/pesanan.
  Map<String, CartState> _drafts = const {};

  @override
  void initState() {
    super.initState();
    _timer = Timer.periodic(_every, (_) {
      final s = WidgetsBinding.instance.lifecycleState;
      if (s == null || s == AppLifecycleState.resumed) unawaited(_refresh());
    });
    WidgetsBinding.instance.addPostFrameCallback((_) {
      ref.invalidate(fnbProvider); // pilihan yang habis/berubah
      _loadDrafts();
    });
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  Future<void> _loadDrafts() async {
    final d = await ref.read(cartProvider.notifier).drafts();
    if (mounted) setState(() => _drafts = d);
  }

  Future<void> _refresh() async {
    final fresh = await ref.read(floorProvider.notifier).refresh();
    if (!mounted || fresh.isEmpty) return;
    HapticFeedback.heavyImpact();
    unawaited(SystemSound.play(SystemSoundType.alert));
    final l = AppLocalizations.of(context);
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        backgroundColor: context.pal.success,
        duration: const Duration(seconds: 6),
        content: Text(
          [
            for (final t in fresh)
              l.waiterNowReady(
                t.title(l),
                t.lines.map((x) => x.name).join(', '),
              ),
          ].join('\n'),
          style: const TextStyle(color: Colors.white),
        ),
      ),
    );
  }

  Future<void> _open({FnbTable? table, OrderInfo? order}) async {
    var start = order;
    if (table != null && order != null) {
      // Meja ini punya kiriman yang belum jelas nasibnya: selesaikan dulu dengan kunci yang sama. Bila server ternyata sudah
      // menerimanya, kirim ulang hanya mengembalikan pesanan itu.
      final d = _drafts[tableSlot(table.id)];
      if (d != null && d.locked) {
        start = null;
      } else if (d != null) {
        // Meja keburu dibuka perangkat lain: item yang belum terkirim ikut ke pesanannya.
        await ref
            .read(cartProvider.notifier)
            .moveDraft(tableSlot(table.id), orderSlot(order.id));
        if (!mounted) return;
      }
    }
    await Navigator.of(context).push<void>(
      MaterialPageRoute(
        builder: (_) => OrderPage(table: table, order: start),
      ),
    );
    if (!mounted) return;
    unawaited(_loadDrafts());
    unawaited(_refresh());
  }

  /// Buka lagi keranjang yang belum terkirim.
  void _openDraft(String slot, Floor f) {
    final id = slot.substring(slot.indexOf('.') + 1);
    if (slot == newSlot) return unawaited(_open());
    if (slot.startsWith('table.')) {
      final table = f.tables.where((t) => t.id == id).firstOrNull;
      return unawaited(
        _open(
          table: table ?? FnbTable(id: id, name: ''),
          order: f.orderAt(id),
        ),
      );
    }
    final order = f.orders.where((o) => o.id == id).firstOrNull;
    unawaited(
      _open(
        order:
            order ??
            OrderInfo(
              id: id,
              queueNo: 0,
              label: '',
              tableId: null,
              tableName: '',
              status: '',
              lineCount: 0,
            ),
      ),
    );
  }

  String _draftTitle(String slot, Floor f, AppLocalizations l) {
    final id = slot.substring(slot.indexOf('.') + 1);
    if (slot.startsWith('table.')) {
      return f.tables.where((t) => t.id == id).firstOrNull?.name ??
          l.waiterTables;
    }
    return f.orders.where((o) => o.id == id).firstOrNull?.title(l) ??
        l.waiterTabOrder;
  }

  Future<void> _serve(KitchenTicket t) async {
    final l = AppLocalizations.of(context);
    final messenger = ScaffoldMessenger.of(context);
    try {
      await ref.read(ordersRepositoryProvider).serve([
        for (final x in t.lines) x.id,
      ]);
    } on ApiError catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(e.message(l))));
    }
    if (mounted) await _refresh();
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final session = ref.watch(sessionProvider);
    if (session is! SessionSignedIn) return const SizedBox.shrink();
    final only = session.profile.permissions.waiterOnly;
    final floor = ref.watch(floorProvider);
    final fnbOff = ref.watch(fnbProvider).value?.enabled == false;
    ref.listen(sessionProvider, (prev, next) {
      if (prev is SessionSignedIn &&
          next is SessionSignedIn &&
          prev.profile.outlet.id != next.profile.outlet.id) {
        _loadDrafts();
      }
    });

    return Scaffold(
      appBar: AppBar(
        leading: only
            ? null
            : IconButton(
                tooltip: l.posBackHome,
                icon: const Icon(Icons.arrow_back),
                onPressed: () => context.go('/'),
              ),
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              l.waiterTitle,
              style: const TextStyle(fontSize: 17, fontWeight: FontWeight.w700),
            ),
            Text(
              session.profile.outlet.name,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(fontSize: 12, color: pal.textTertiary),
            ),
          ],
        ),
        actions: [
          IconButton(
            tooltip: l.outletSwitch,
            icon: const Icon(Icons.swap_horiz),
            onPressed: () => showOutletSwitcher(context, pos: true),
          ),
          const SettingsButton(),
          if (only)
            IconButton(
              tooltip: l.logout,
              icon: const Icon(Icons.logout),
              onPressed: () => ref.read(sessionProvider.notifier).logout(),
            ),
        ],
      ),
      floatingActionButton: fnbOff || !floor.hasValue
          ? null
          : FloatingActionButton.extended(
              onPressed: _open,
              icon: const Icon(Icons.takeout_dining_outlined),
              label: Text(l.fnbTakeaway),
            ),
      body: RefreshIndicator(
        onRefresh: () async {
          ref.invalidate(fnbProvider);
          await _refresh();
        },
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.fromLTRB(12, 8, 12, 96),
          children: switch (floor) {
            _ when fnbOff => [_Notice(text: l.errorFnbDisabled, danger: true)],
            AsyncValue(:final value?, hasError: false) => _content(value),
            AsyncValue(:final error?) => [
              _Notice(
                text: error is ApiError ? error.message(l) : l.errorUnknown,
                danger: true,
              ),
              TextButton(
                onPressed: () => ref.invalidate(floorProvider),
                child: Text(l.commonRetry),
              ),
            ],
            _ => const [
              Padding(
                padding: EdgeInsets.all(40),
                child: Center(child: CircularProgressIndicator()),
              ),
            ],
          },
        ),
      ),
    );
  }

  List<Widget> _content(Floor f) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final ready = f.ready;
    final areas = <String, List<FnbTable>>{};
    for (final t in f.tables) {
      (areas[t.area] ??= []).add(t);
    }
    final loose = f.orders.where((o) => o.tableId == null).toList();
    Widget head(String s) => Padding(
      padding: const EdgeInsets.fromLTRB(4, 14, 4, 6),
      child: Text(
        s,
        style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w800),
      ),
    );

    return [
      if (f.stale) _Notice(text: l.waiterStale, danger: true),
      if (_drafts.isNotEmpty) ...[
        head(l.waiterUnsentList),
        for (final e in _drafts.entries)
          Card(
            color: pal.warningSoft,
            child: ListTile(
              leading: Icon(Icons.cloud_off, color: pal.warningText),
              title: Text(
                e.key == newSlot ? l.fnbTakeaway : _draftTitle(e.key, f, l),
                style: const TextStyle(fontWeight: FontWeight.w700),
              ),
              subtitle: Text(
                l.waiterUnsentCount(e.value.lines.length),
                style: TextStyle(color: pal.warningText),
              ),
              trailing: const Icon(Icons.chevron_right),
              onTap: () => _openDraft(e.key, f),
            ),
          ),
      ],
      if (ready.isNotEmpty) ...[
        head(l.waiterReady(ready.fold(0, (n, t) => n + t.lines.length))),
        for (final t in ready)
          Card(
            color: pal.primarySoft,
            child: ListTile(
              title: Text(
                t.title(l),
                style: const TextStyle(fontWeight: FontWeight.w700),
              ),
              subtitle: Text(
                [
                  for (final x in t.lines)
                    '${formatQty(x.qty)}x ${x.name}'
                        '${x.detail.isEmpty ? '' : ' (${x.detail})'}',
                ].join('\n'),
              ),
              trailing: FilledButton(
                style: FilledButton.styleFrom(minimumSize: const Size(0, 44)),
                onPressed: () => _serve(t),
                child: Text(l.waiterServed),
              ),
            ),
          ),
      ],
      if (f.tables.isEmpty) _Notice(text: l.waiterNoTables),
      for (final a in areas.entries) ...[
        head(a.key.isEmpty ? l.waiterTables : a.key),
        GridView.extent(
          shrinkWrap: true,
          physics: const NeverScrollableScrollPhysics(),
          maxCrossAxisExtent: 170,
          mainAxisExtent: 92,
          mainAxisSpacing: 8,
          crossAxisSpacing: 8,
          children: [
            for (final t in a.value)
              _TableTile(
                table: t,
                order: f.orderAt(t.id),
                onTap: () => _open(table: t, order: f.orderAt(t.id)),
              ),
          ],
        ),
      ],
      if (loose.isNotEmpty) ...[
        head(l.waiterOtherOrders),
        for (final o in loose)
          Card(
            child: ListTile(
              title: Text(
                o.title(l),
                style: const TextStyle(fontWeight: FontWeight.w700),
              ),
              subtitle: o.paid == null && o.deposit == null
                  ? null
                  : Text(
                      [
                        if (o.paid != null)
                          '${l.waiterPaid} ${formatMoney(o.paid!)}',
                        if (o.deposit != null)
                          '${l.waiterDeposit} ${formatMoney(o.deposit!)}',
                      ].join(' · '),
                    ),
              trailing: o.total == null ? null : Text(formatMoney(o.total!)),
              onTap: () => _open(order: o),
            ),
          ),
      ],
    ];
  }
}

class _TableTile extends StatelessWidget {
  const _TableTile({
    required this.table,
    required this.order,
    required this.onTap,
  });

  final FnbTable table;
  final OrderInfo? order;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final o = order;
    final small = TextStyle(fontSize: 12, color: pal.textTertiary);
    return Material(
      color: o == null ? pal.surface : pal.primarySoft,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(12),
        side: BorderSide(color: o == null ? pal.border : pal.primary),
      ),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.all(10),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                table.name,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(
                  fontSize: 16,
                  fontWeight: FontWeight.w800,
                ),
              ),
              const Spacer(),
              if (o == null)
                Text(l.waiterFree, style: small)
              else ...[
                Text(
                  l.receiptQueue(o.queueNo),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: small,
                ),
                Text(
                  o.total == null
                      ? ''
                      : o.paid == null && o.deposit == null
                      ? formatMoney(o.total!)
                      : '${l.waiterRemaining} ${formatMoney(o.due(o.total! - (o.paid ?? Decimal.zero)))}',
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _Notice extends StatelessWidget {
  const _Notice({required this.text, this.danger = false});

  final String text;
  final bool danger;

  @override
  Widget build(BuildContext context) {
    final pal = context.pal;
    return Container(
      margin: const EdgeInsets.symmetric(vertical: 6),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: danger ? pal.dangerSoft : pal.sunken,
        borderRadius: BorderRadius.circular(12),
      ),
      child: Text(
        text,
        style: TextStyle(color: danger ? pal.dangerText : pal.textTertiary),
      ),
    );
  }
}
