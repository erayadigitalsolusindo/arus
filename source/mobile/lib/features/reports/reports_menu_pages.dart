import 'package:decimal/decimal.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';

import '../../core/api/api_error.dart';
import '../../core/money/money.dart';
import '../../core/outlet/outlet_switcher.dart';
import '../../core/theme/app_theme.dart';
import '../../l10n/gen/app_localizations.dart';
import '../pos/pos_repository.dart';

// Menu Laporan: halaman penuh (bukan modal bawah) dan semuanya stateless; satu-satunya state (rentang tanggal)
// ada di provider, bukan di State widget.

Future<void> showReportsMenuPage(BuildContext context) => _push(
  context,
  (l) => _MenuPage(
    title: l.menuSales,
    tiles: [
      _Tile(
        Icons.inventory_2_outlined,
        l.reportItems,
        // Laporan Barang sengaja kosong dulu.
        (c) => _push(c, (l) => _ComingSoonPage(title: l.reportItems)),
      ),
      _Tile(
        Icons.receipt_long_outlined,
        l.reportSales,
        (c) => _push(c, (_) => const _SalesMenuPage()),
      ),
    ],
  ),
);

Future<void> _push(BuildContext c, Widget Function(AppLocalizations) b) =>
    Navigator.of(c).push<void>(
      MaterialPageRoute(builder: (ctx) => b(AppLocalizations.of(ctx))),
    );

class _Tile {
  const _Tile(this.icon, this.title, this.onTap);
  final IconData icon;
  final String title;
  final void Function(BuildContext) onTap;
}

class _MenuPage extends StatelessWidget {
  const _MenuPage({required this.title, required this.tiles});

  final String title;
  final List<_Tile> tiles;

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: Text(title)),
    body: SafeArea(
      child: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          for (final t in tiles)
            Card(
              margin: const EdgeInsets.only(bottom: 12),
              child: ListTile(
                leading: Icon(t.icon),
                title: Text(t.title),
                trailing: const Icon(Icons.chevron_right),
                onTap: () => t.onTap(context),
              ),
            ),
        ],
      ),
    ),
  );
}

class _SalesMenuPage extends StatelessWidget {
  const _SalesMenuPage();

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    return _MenuPage(
      title: l.reportSales,
      tiles: [
        _Tile(
          Icons.description_outlined,
          l.reportPerInvoice,
          (c) => _push(c, (_) => const _InvoicesPage()),
        ),
        _Tile(
          Icons.trending_up,
          l.reportTopItems,
          (c) => _push(c, (_) => const _TopItemsPage()),
        ),
        _Tile(
          Icons.person_outline,
          l.reportCashiers,
          (c) => _push(c, (_) => const _CashiersPage()),
        ),
        _Tile(
          Icons.groups_outlined,
          l.reportCustomers,
          (c) => _push(c, (_) => const _CustomersPage(withInvoices: false)),
        ),
        _Tile(
          Icons.people_alt_outlined,
          l.reportCustomerInvoices,
          (c) => _push(c, (_) => const _CustomersPage(withInvoices: true)),
        ),
        _Tile(
          Icons.calendar_today_outlined,
          l.reportByDate,
          (c) => _push(c, (_) => const _ByDatePage()),
        ),
        _Tile(
          Icons.list_alt_outlined,
          l.reportSalesDetail,
          (c) => _push(c, (_) => const _DetailPage()),
        ),
      ],
    );
  }
}

class _ComingSoonPage extends StatelessWidget {
  const _ComingSoonPage({required this.title});

  final String title;

  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: Text(title)),
    body: Center(
      child: Text(
        AppLocalizations.of(context).reportComingSoon,
        style: TextStyle(color: context.pal.textTertiary),
      ),
    ),
  );
}

// ── Data: indeks preset + satu FutureProvider per laporan ────────────────────

class _Preset extends Notifier<int> {
  @override
  int build() => 0;
  void pick(int i) => state = i;
}

/// Filter cabang laporan: null = cabang aktif, '' = semua cabang, selain itu id outlet.
class _OutletFilter extends Notifier<String?> {
  @override
  String? build() => null;
  void pick(String? v) => state = v;
}

/// Filter lanjutan laporan: kunci `status` | `category_id` | `q` (kosong = tidak difilter).
class _Filters extends Notifier<Map<String, String>> {
  @override
  Map<String, String> build() => const {};
  void set(String k, String v) => state = {...state, k: v};
  void clear() => state = const {};
}

final _filtersProvider =
    NotifierProvider.autoDispose<_Filters, Map<String, String>>(_Filters.new);

final _categoriesProvider = FutureProvider.autoDispose(
  (ref) => ref.read(posRepositoryProvider).categories(),
);

final _outletFilterProvider =
    NotifierProvider.autoDispose<_OutletFilter, String?>(_OutletFilter.new);

final _presetProvider = NotifierProvider.autoDispose<_Preset, int>(_Preset.new);

/// Rentang tanggal kustom (dipakai bila preset = 4).
class _Range extends Notifier<DateTimeRange?> {
  @override
  DateTimeRange? build() => null;
  void pick(DateTimeRange? v) => state = v;
}

final _rangeProvider =
    NotifierProvider.autoDispose<_Range, DateTimeRange?>(_Range.new);

/// Halaman data laporan berbasis cursor (keyset): halaman pertama dimuat sesuai rentang, [more] menambah
/// halaman berikutnya sampai `next_cursor` kosong. Tanpa total/OFFSET agar aman untuk data besar.
class _Pager extends AsyncNotifier<List<Map<String, dynamic>>> {
  _Pager(this.path);

  final String path;
  String cursor = '';
  bool busy = false;
  Map<String, dynamic>? summary; // total seluruh data cocok filter (dari server, halaman pertama)

  Future<List<Map<String, dynamic>>> _fetch(String cur) async {
    final i = ref.read(_presetProvider);
    final f = DateFormat('yyyy-MM-dd');
    final n = DateTime.now();
    final today = DateTime(n.year, n.month, n.day);
    final (from, to) = switch (i) {
      1 => (today.subtract(const Duration(days: 6)), today),
      2 => (DateTime(n.year, n.month), today),
      3 => (DateTime(n.year, n.month - 1), DateTime(n.year, n.month, 0)),
      4 when ref.read(_rangeProvider) != null => (
        ref.read(_rangeProvider)!.start,
        ref.read(_rangeProvider)!.end,
      ),
      _ => (today, today),
    };
    final m = await ref
        .read(posRepositoryProvider)
        .salesReportRaw(
          path,
          from: f.format(from),
          to: f.format(to),
          cursor: cur,
          extra: {
            ...switch (ref.read(_outletFilterProvider)) {
              null => const {},
              '' => const {'all_outlets': 'true'},
              final id => {'outlet_id': id},
            },
            for (final e in ref.read(_filtersProvider).entries)
              if (e.value.isNotEmpty) e.key: e.value,
          },
        );
    cursor = '${m['next_cursor'] ?? ''}';
    final rows = _list(m['data'] ?? m['customers']);
    if (cur.isEmpty) {
      summary = m['summary'] is Map
          ? (m['summary'] as Map).cast<String, dynamic>()
          : null;
      // by-date tidak punya ringkasan server (tidak berhalaman): jumlahkan barisnya.
      if (summary == null && path.contains('/by-date')) {
        var t = Decimal.zero, n = Decimal.zero;
        for (final r in rows) {
          t += dec(r['total']);
          n += dec(r['sale_count']);
        }
        summary = {'sale_count': '$n', 'total': '$t'};
      }
    }
    return rows;
  }

  @override
  Future<List<Map<String, dynamic>>> build() {
    ref.watch(_presetProvider);
    ref.watch(_rangeProvider);
    ref.watch(_outletFilterProvider);
    ref.watch(_filtersProvider);
    cursor = '';
    return _fetch('');
  }

  Future<void> more() async {
    final prev = state.value;
    if (busy || cursor.isEmpty || prev == null) return;
    busy = true;
    state = AsyncData([
      ...prev,
    ]); // salinan baru memicu rebuild agar tombol menampilkan loading
    try {
      state = AsyncData([...prev, ...await _fetch(cursor)]);
    } on ApiError {
      state = AsyncData(prev); // tombol tetap ada untuk coba lagi
    } finally {
      busy = false;
    }
  }
}

final _pagerProvider = AsyncNotifierProvider.autoDispose
    .family<_Pager, List<Map<String, dynamic>>, String>(_Pager.new);

/// Kerangka halaman laporan: chip rentang + status muat/galat/kosong; [rows] membangun isi dari JSON.
class _ReportShell extends ConsumerWidget {
  const _ReportShell({
    required this.title,
    required this.path,
    required this.rows,
    this.filters = const {},
  });

  final String title;
  final String path;

  /// Filter lanjutan yang tersedia di laporan ini: `status`, `category`, `q`.
  final Set<String> filters;
  final List<Widget> Function(BuildContext, List<Map<String, dynamic>>) rows;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final sel = ref.watch(_presetProvider);
    final data = ref.watch(_pagerProvider(path));
    final range = ref.watch(_rangeProvider);
    final fd = DateFormat('d MMM yy');
    final labels = [
      l.reportToday,
      l.report7Days,
      l.reportThisMonth,
      l.reportLastMonth,
      range == null
          ? l.reportCustomRange
          : '${fd.format(range.start)} – ${fd.format(range.end)}',
    ];
    return Scaffold(
      appBar: AppBar(
        title: Text(title),
        actions: [
          if ((ref.watch(accessibleOutletsProvider).value?.length ?? 0) > 1)
            PopupMenuButton<String>(
              icon: const Icon(Icons.store_outlined),
              onSelected: (v) => ref
                  .read(_outletFilterProvider.notifier)
                  .pick(v),
              itemBuilder: (_) => [
                CheckedPopupMenuItem(
                  value: '',
                  checked: ref.read(_outletFilterProvider) == '',
                  child: Text(l.reportAllOutlets),
                ),
                for (final o in ref.read(accessibleOutletsProvider).value!)
                  CheckedPopupMenuItem(
                    value: o.id,
                    checked: ref.read(_outletFilterProvider) == o.id,
                    child: Text(o.name),
                  ),
              ],
            ),
        ],
      ),
      body: SafeArea(
        child: RefreshIndicator(
          onRefresh: () => ref.refresh(_pagerProvider(path).future),
          child: ListView(
            physics: const AlwaysScrollableScrollPhysics(),
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 24),
            children: [
              SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: Row(
                  children: [
                    for (var i = 0; i < labels.length; i++)
                      Padding(
                        padding: const EdgeInsets.only(right: 8),
                        child: ChoiceChip(
                          label: Text(labels[i]),
                          selected: sel == i,
                          onSelected: (_) async {
                            if (i == 4) {
                              final now = DateTime.now();
                              final r = await showDateRangePicker(
                                context: context,
                                firstDate: DateTime(now.year - 5),
                                lastDate: now,
                                initialDateRange: range,
                              );
                              if (r == null) return;
                              ref.read(_rangeProvider.notifier).pick(r);
                            }
                            ref.read(_presetProvider.notifier).pick(i);
                          },
                        ),
                      ),
                  ],
                ),
              ),
              if (filters.isNotEmpty) _FilterPanel(filters: filters),
              const SizedBox(height: 12),
              if (data.value != null)
                _SummaryCard(ref.read(_pagerProvider(path).notifier).summary),
              ...switch (data.value) {
                null when data.hasError => [
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 24),
                    child: Text(
                      data.error is ApiError
                          ? (data.error as ApiError).message(l)
                          : '${data.error}',
                      textAlign: TextAlign.center,
                      style: TextStyle(color: pal.danger),
                    ),
                  ),
                ],
                null => [
                  const Padding(
                    padding: EdgeInsets.symmetric(vertical: 48),
                    child: Center(child: CircularProgressIndicator()),
                  ),
                ],
                final v => [
                  ...rows(context, v),
                  if (v.isEmpty)
                    Padding(
                      padding: const EdgeInsets.symmetric(vertical: 48),
                      child: Text(
                        l.reportEmpty,
                        textAlign: TextAlign.center,
                        style: TextStyle(color: pal.textTertiary),
                      ),
                    ),
                  if (ref.read(_pagerProvider(path).notifier).cursor.isNotEmpty)
                    Padding(
                      padding: const EdgeInsets.only(top: 4),
                      child: OutlinedButton(
                        onPressed: ref.read(_pagerProvider(path).notifier).busy
                            ? null
                            : () => ref
                                  .read(_pagerProvider(path).notifier)
                                  .more(),
                        child: ref.read(_pagerProvider(path).notifier).busy
                            ? const SizedBox(
                                width: 18,
                                height: 18,
                                child: CircularProgressIndicator(
                                  strokeWidth: 2,
                                ),
                              )
                            : Text(l.reportLoadMore),
                      ),
                    ),
                ],
              },
            ],
          ),
        ),
      ),
    );
  }
}

List<Map<String, dynamic>> _list(Object? v) => (v as List? ?? const [])
    .map((e) => (e as Map).cast<String, dynamic>())
    .toList();

String _money(Object? v) => formatMoney(dec(v));

Widget _card(BuildContext context, Widget child) => Card(
  margin: const EdgeInsets.only(bottom: 10),
  child: Padding(padding: const EdgeInsets.all(12), child: child),
);

/// Ringkasan total seluruh data yang cocok filter (bukan hanya halaman termuat), supaya tak perlu hitung manual.
class _SummaryCard extends StatelessWidget {
  const _SummaryCard(this.summary);

  final Map<String, dynamic>? summary;

  @override
  Widget build(BuildContext context) {
    final s = summary;
    if (s == null) return const SizedBox.shrink();
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    // (kunci server, label, apakah uang)
    final defs = <(String, String, bool)>[
      ('sale_count', l.reportSumSales, false),
      ('invoice_count', l.reportSumSales, false),
      ('customer_count', l.reportSumCustomers, false),
      ('item_count', l.reportSumItems, false),
      ('void_count', l.reportSumVoid, false),
      ('subtotal', l.saleSubtotal, true),
      ('gross', l.saleSubtotal, true),
      ('discount', l.saleDiscount, true),
      ('paid', l.reportSumPaid, true),
      ('receivable', l.saleReceivable, true),
      ('sales_total', l.saleTotal, true),
      ('net', l.saleTotal, true),
    ];
    final tiles = <Widget>[];
    for (final (k, label, money) in defs) {
      if (!s.containsKey(k)) continue;
      if (k == 'void_count' && dec(s[k]) == Decimal.zero) continue;
      tiles.add(
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 2),
          child: Row(
            children: [
              Expanded(child: Text(label)),
              Text(
                money ? _money(s[k]) : '${dec(s[k])}',
                style: const TextStyle(fontWeight: FontWeight.w600),
              ),
            ],
          ),
        ),
      );
    }
    if (s.containsKey('total')) {
      tiles.add(const Divider(height: 14));
      tiles.add(
        Row(
          children: [
            Expanded(
              child: Text(
                l.reportSumGrandTotal,
                style: const TextStyle(fontWeight: FontWeight.w800),
              ),
            ),
            Text(
              _money(s['total']),
              style: TextStyle(
                fontWeight: FontWeight.w800,
                fontSize: 17,
                color: pal.primary,
              ),
            ),
          ],
        ),
      );
    }
    if (tiles.isEmpty) return const SizedBox.shrink();
    return Card(
      color: pal.primarySoft,
      margin: const EdgeInsets.only(bottom: 12),
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(children: tiles),
      ),
    );
  }
}

/// Panel filter lanjutan (status, kategori, pencarian) sesuai yang didukung tiap laporan di server.
class _FilterPanel extends ConsumerStatefulWidget {
  const _FilterPanel({required this.filters});

  final Set<String> filters;

  @override
  ConsumerState<_FilterPanel> createState() => _FilterPanelState();
}

class _FilterPanelState extends ConsumerState<_FilterPanel> {
  final _q = TextEditingController();

  @override
  void dispose() {
    _q.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final f = ref.watch(_filtersProvider);
    final n = ref.read(_filtersProvider.notifier);
    final active = f.values.where((v) => v.isNotEmpty).length;
    final cats = widget.filters.contains('category')
        ? ref.watch(_categoriesProvider).value
        : null;
    return Card(
      margin: const EdgeInsets.only(top: 8),
      child: ExpansionTile(
        shape: const Border(),
        collapsedShape: const Border(),
        leading: const Icon(Icons.filter_list),
        title: Text(
          active == 0 ? l.reportFilter : '${l.reportFilter} ($active)',
        ),
        childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
        expandedCrossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (widget.filters.contains('status'))
            Wrap(
              spacing: 8,
              children: [
                for (final (v, label) in [
                  ('', l.reportStatusAll),
                  ('completed', l.reportStatusCompleted),
                  ('void', l.saleVoidBadge),
                ])
                  ChoiceChip(
                    label: Text(label),
                    selected: (f['status'] ?? '') == v,
                    onSelected: (_) => n.set('status', v),
                  ),
              ],
            ),
          if (cats != null)
            Padding(
              padding: const EdgeInsets.only(top: 8),
              child: DropdownButtonFormField<String>(
                initialValue: f['category_id'] ?? '',
                isExpanded: true,
                decoration: InputDecoration(labelText: l.reportCategory),
                items: [
                  DropdownMenuItem(value: '', child: Text(l.reportStatusAll)),
                  for (final c in cats)
                    DropdownMenuItem(value: c.id, child: Text(c.name)),
                ],
                onChanged: (v) => n.set('category_id', v ?? ''),
              ),
            ),
          if (widget.filters.contains('q'))
            Padding(
              padding: const EdgeInsets.only(top: 8),
              child: TextField(
                controller: _q,
                textInputAction: TextInputAction.search,
                decoration: InputDecoration(
                  labelText: l.reportSearch,
                  prefixIcon: const Icon(Icons.search),
                ),
                onSubmitted: (v) => n.set('q', v.trim()),
              ),
            ),
          Align(
            alignment: Alignment.centerRight,
            child: TextButton(
              onPressed: () {
                _q.clear();
                n.clear();
              },
              child: Text(l.reportFilterReset),
            ),
          ),
        ],
      ),
    );
  }
}

// ── Per faktur ───────────────────────────────────────────────────────────────

class _InvoicesPage extends StatelessWidget {
  const _InvoicesPage();

  @override
  Widget build(BuildContext context) => _ReportShell(
    title: AppLocalizations.of(context).reportPerInvoice,
    path: '/reports/sales/invoices?limit=100',
    filters: const {'status', 'q'},
    rows: (context, data) {
      final pal = context.pal;
      return [
        for (final e in data)
          _card(
            context,
            Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        '${e['doc_no']}',
                        style: TextStyle(
                          fontWeight: FontWeight.w700,
                          decoration: e['status'] == 'void'
                              ? TextDecoration.lineThrough
                              : null,
                        ),
                      ),
                      Text(
                        '${e['date'] ?? ''} ${e['time'] ?? ''} · ${e['cashier_name'] ?? ''}',
                        style: TextStyle(fontSize: 12, color: pal.textTertiary),
                      ),
                    ],
                  ),
                ),
                Text(
                  _money(e['total']),
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
              ],
            ),
          ),
      ];
    },
  );
}

// ── Barang terlaris ──────────────────────────────────────────────────────────

class _TopItemsPage extends StatelessWidget {
  const _TopItemsPage();

  @override
  Widget build(BuildContext context) => _ReportShell(
    title: AppLocalizations.of(context).reportTopItems,
    path: '/reports/sales/items?sort=qty&limit=50',
    filters: const {'category', 'q'},
    rows: (context, data) {
      final pal = context.pal;
      return [
        for (var i = 0; i < data.length; i++)
          _card(
            context,
            Row(
              children: [
                SizedBox(
                  width: 28,
                  child: Text(
                    '${i + 1}',
                    style: TextStyle(
                      fontWeight: FontWeight.w700,
                      color: pal.textTertiary,
                    ),
                  ),
                ),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        '${data[i]['name']}',
                        style: const TextStyle(fontWeight: FontWeight.w600),
                      ),
                      Text(
                        '${dec(data[i]['qty'])} ${data[i]['unit_name'] ?? ''}',
                        style: TextStyle(fontSize: 12, color: pal.textTertiary),
                      ),
                    ],
                  ),
                ),
                Text(_money(data[i]['net'])),
              ],
            ),
          ),
      ];
    },
  );
}

// ── Penjualan detail ─────────────────────────────────────────────────────────

class _DetailPage extends StatelessWidget {
  const _DetailPage();

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    return _ReportShell(
      title: l.reportSalesDetail,
      path: '/reports/sales/detail?limit=100',
      filters: const {'status', 'category'},
      rows: (context, data) => [
        for (final day in data)
          for (final s in _list(day['sales']))
            _DetailSaleTile(
              key: ValueKey(s['id']),
              sale: s,
              date: '${day['date']}',
            ),
      ],
    );
  }
}

/// Satu nota di laporan detail. Baris barang, metode bayar dan total sudah ada di respons laporan, jadi
/// dibuka tanpa request tambahan (tidak butuh izin daftar penjualan kasir).
class _DetailSaleTile extends StatelessWidget {
  const _DetailSaleTile({super.key, required this.sale, required this.date});

  final Map<String, dynamic> sale;
  final String date;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final s = sale;
    final isVoid = s['status'] == 'void';
    Widget kv(String k, Object? v, {bool bold = false}) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 2),
      child: Row(
        children: [
          Expanded(child: Text(k)),
          Text(
            _money(v),
            style: TextStyle(fontWeight: bold ? FontWeight.w800 : null),
          ),
        ],
      ),
    );
    return Card(
      margin: const EdgeInsets.only(bottom: 10),
      child: ExpansionTile(
        shape: const Border(),
        collapsedShape: const Border(),
        title: Row(
          children: [
            Expanded(
              child: Text(
                '${s['doc_no']}',
                style: TextStyle(
                  fontWeight: FontWeight.w700,
                  decoration: isVoid ? TextDecoration.lineThrough : null,
                ),
              ),
            ),
            Text(
              _money(s['total']),
              style: TextStyle(
                fontWeight: FontWeight.w700,
                color: isVoid ? pal.textTertiary : null,
              ),
            ),
          ],
        ),
        subtitle: Wrap(
          spacing: 8,
          children: [
            Text(
              '$date ${s['time'] ?? ''} · ${s['cashier_name'] ?? ''}',
              style: TextStyle(fontSize: 12, color: pal.textTertiary),
            ),
            if (isVoid)
              Text(
                l.saleVoidBadge,
                style: TextStyle(
                  color: pal.danger,
                  fontSize: 12,
                  fontWeight: FontWeight.w800,
                ),
              ),
          ],
        ),
        childrenPadding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
        expandedCrossAxisAlignment: CrossAxisAlignment.start,
        children: [
          for (final ln in _list(s['lines']))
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
                          '${ln['name']}',
                          style: const TextStyle(fontWeight: FontWeight.w600),
                        ),
                        Text(
                          '${dec(ln['qty'])} ${ln['unit_name'] ?? ''} × ${_money(ln['unit_price'])}',
                          style: TextStyle(
                            fontSize: 12,
                            color: pal.textTertiary,
                          ),
                        ),
                      ],
                    ),
                  ),
                  Text(_money(ln['line_total'])),
                ],
              ),
            ),
          const Divider(height: 18),
          kv(l.saleSubtotal, s['subtotal']),
          if (dec(s['discount']) > Decimal.zero)
            kv(l.saleDiscount, s['discount']),
          if (dec(s['tax_store']) + dec(s['tax_gov']) > Decimal.zero)
            kv(l.saleTax, dec(s['tax_store']) + dec(s['tax_gov'])),
          if (dec(s['other_cost']) > Decimal.zero)
            kv(l.saleOtherCost, s['other_cost']),
          kv(l.saleTotal, s['total'], bold: true),
          for (final m in _list(s['methods'])) kv('${m['name']}', m['amount']),
          if (dec(s['change']) > Decimal.zero) kv(l.saleChange, s['change']),
          if (dec(s['receivable']) > Decimal.zero)
            kv(l.saleReceivable, s['receivable']),
        ],
      ),
    );
  }
}

// ── Per tanggal ──────────────────────────────────────────────────────────────

class _ByDatePage extends StatelessWidget {
  const _ByDatePage();

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    return _ReportShell(
      title: l.reportByDate,
      path: '/reports/sales/by-date',
      rows: (context, data) {
        final pal = context.pal;
        return [
          for (final d in data)
            _card(
              context,
              Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: Text(
                          '${d['date']}',
                          style: const TextStyle(fontWeight: FontWeight.w700),
                        ),
                      ),
                      Text(
                        _money(d['total']),
                        style: const TextStyle(fontWeight: FontWeight.w700),
                      ),
                    ],
                  ),
                  Text(
                    l.salesMethodNotes('${d['sale_count']}') +
                        (dec(d['void_count']) > Decimal.zero
                            ? ' · ${l.saleVoidBadge} ${d['void_count']}'
                            : ''),
                    style: TextStyle(fontSize: 12, color: pal.textTertiary),
                  ),
                  const Divider(height: 16),
                  _kv(l.saleSubtotal, d['subtotal']),
                  if (dec(d['discount']) > Decimal.zero)
                    _kv(l.saleDiscount, d['discount']),
                  if (dec(d['tax_store']) + dec(d['tax_gov']) > Decimal.zero)
                    _kv(l.saleTax, dec(d['tax_store']) + dec(d['tax_gov'])),
                  for (final m in _list(d['methods']))
                    _kv('${m['name']}', m['amount']),
                  if (dec(d['receivable']) > Decimal.zero)
                    _kv(l.saleReceivable, d['receivable']),
                ],
              ),
            ),
        ];
      },
    );
  }
}

Widget _kv(String k, Object? v, {bool bold = false}) => Padding(
  padding: const EdgeInsets.symmetric(vertical: 1),
  child: Row(
    children: [
      Expanded(
        child: Text(
          k,
          style: TextStyle(
            fontSize: 13,
            fontWeight: bold ? FontWeight.w700 : null,
          ),
        ),
      ),
      Text(
        _money(v),
        style: TextStyle(
          fontSize: 13,
          fontWeight: bold ? FontWeight.w700 : null,
        ),
      ),
    ],
  ),
);

// ── Per kasir (shift) ────────────────────────────────────────────────────────

class _CashiersPage extends StatelessWidget {
  const _CashiersPage();

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    return _ReportShell(
      title: l.reportCashiers,
      path: '/reports/sales/cashiers?limit=100',
      rows: (context, data) {
        final pal = context.pal;
        return [
          for (final e in data)
            _card(
              context,
              Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: Text(
                          '${e['cashier_name']}',
                          style: const TextStyle(fontWeight: FontWeight.w700),
                        ),
                      ),
                      Text(
                        _money(e['sales_total']),
                        style: const TextStyle(fontWeight: FontWeight.w700),
                      ),
                    ],
                  ),
                  Text(
                    '${e['doc_no']} · ${e['opened_date'] ?? ''} ${e['opened_time'] ?? ''}'
                    ' · ${l.salesMethodNotes('${e['sale_count']}')}',
                    style: TextStyle(fontSize: 12, color: pal.textTertiary),
                  ),
                  const Divider(height: 16),
                  _kv(l.reportExpected, e['cash_expected']),
                  _kv(l.reportCounted, e['cash_counted']),
                  _kv(l.reportDiff, e['cash_diff'], bold: true),
                ],
              ),
            ),
        ];
      },
    );
  }
}

// ── Omset pelanggan / pelanggan per faktur ───────────────────────────────────

class _CustomersPage extends StatelessWidget {
  const _CustomersPage({required this.withInvoices});

  /// true = laporan "Pelanggan per faktur": tiap pelanggan memuat daftar fakturnya.
  final bool withInvoices;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    return _ReportShell(
      title: withInvoices ? l.reportCustomerInvoices : l.reportCustomers,
      path: withInvoices
          ? '/reports/sales/customer-invoices?limit=50&with_items=true'
          : '/reports/sales/customers?limit=100',
      rows: (context, data) {
        final pal = context.pal;
        return [
          for (final c in data)
            _card(
              context,
              Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Row(
                    children: [
                      Expanded(
                        child: Text(
                          '${c['name']}',
                          style: const TextStyle(fontWeight: FontWeight.w700),
                        ),
                      ),
                      Text(
                        _money(c['total']),
                        style: const TextStyle(fontWeight: FontWeight.w700),
                      ),
                    ],
                  ),
                  Text(
                    '${c['code'] ?? ''} · ${l.reportInvoiceCount('${c['invoice_count']}')}',
                    style: TextStyle(fontSize: 12, color: pal.textTertiary),
                  ),
                  if (withInvoices) ...[
                    const Divider(height: 16),
                    for (final s in _list(c['sales']))
                      Padding(
                        padding: const EdgeInsets.only(bottom: 6),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Row(
                              children: [
                                Expanded(
                                  child: Text(
                                    '${s['doc_no']}  ${s['date'] ?? ''}',
                                    style: const TextStyle(
                                      fontSize: 13,
                                      fontWeight: FontWeight.w600,
                                    ),
                                  ),
                                ),
                                Text(
                                  _money(s['total']),
                                  style: const TextStyle(fontSize: 13),
                                ),
                              ],
                            ),
                            for (final ln in _list(s['lines']))
                              Text(
                                '${ln['name']}  ${dec(ln['qty'])} × ${_money(ln['unit_price'])}',
                                style: TextStyle(
                                  fontSize: 12,
                                  color: pal.textTertiary,
                                ),
                              ),
                          ],
                        ),
                      ),
                  ],
                ],
              ),
            ),
        ];
      },
    );
  }
}
