import '../../core/settings/app_mode.dart';
import '../../core/settings/settings_button.dart';

import 'dart:async';
import 'dart:math' as math;

import 'package:decimal/decimal.dart';
import 'package:flutter/material.dart';
import 'package:flutter_staggered_grid_view/flutter_staggered_grid_view.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/intl.dart';

import '../../core/api/api_error.dart';
import '../../core/money/money.dart';
import '../../core/update/app_update.dart';
import '../../core/push/inbox.dart';
import '../../core/session/session_controller.dart';
import '../../core/theme/app_theme.dart';
import '../../l10n/gen/app_localizations.dart';
import '../../core/outlet/outlet_switcher.dart';
import '../../core/printing/printer_service.dart';
import '../../core/printing/printer_sheet.dart';
import 'empty_cart.dart';
import 'fnb.dart';
import 'costs_sheet.dart';
import 'item_thumb.dart';
import 'line_adjust_sheet.dart';
import 'member_picker.dart';
import 'option_sheet.dart';
import 'pay_sheet.dart';
import 'pending_controller.dart';
import 'pending_sheet.dart';
import 'outbox_button.dart';
import 'pos_controller.dart';
import 'pos_models.dart';
import 'pos_repository.dart';
import 'sales_today_page.dart';
import 'salesperson_picker.dart';
import 'shortcuts_strip.dart';
import 'scan_page.dart';
import 'shift_close_page.dart';
import 'shift_dialog.dart';

const _wideBreakpoint = 840.0;

/// Layar kasir. Meniru kasir web: pencarian + kisi barang di tengah, keranjang di kanan, panel info outlet
/// ("MAIN") di kiri yang TERTUTUP secara bawaan (laci di HP, panel lipat di layar lebar).
class PosPage extends ConsumerStatefulWidget {
  const PosPage({super.key});

  @override
  ConsumerState<PosPage> createState() => _PosPageState();
}

class _PosPageState extends ConsumerState<PosPage> with WidgetsBindingObserver {
  final _scaffold = GlobalKey<ScaffoldState>();
  bool _panelOpen =
      false; // panel kiri di layar lebar; tertutup sendiri saat halaman dibuka
  bool _shiftPrompted = false;

  // Aplikasi kembali ke layar (mis. kasir mengetuk notifikasi "QRIS lunas"): cek tagihan QRISGate yang menunggu sekarang juga.
  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      unawaited(ref.read(pendingProvider.notifier).checkAll());
    }
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      ref.invalidate(fnbProvider); // varian yang habis/berubah sejak terakhir dibuka
      ref.read(cartProvider.notifier).restore();
      ref.read(pendingProvider.notifier).load();
      _ensureShift();
    });
  }

  Future<void> _ensureShift() async {
    if (_shiftPrompted || !mounted) return;
    _shiftPrompted = true;
    try {
      final shift = await ref.read(shiftProvider.future);
      if (shift == null && mounted) await showOpenShiftDialog(context);
    } on ApiError {
      // Galat dimuat ulang lewat panel info; bayar tetap menegakkan SHIFT_REQUIRED di server.
    }
  }

  /// Tutup shift berjalan. Setelah ditutup, kasir bisa langsung membuka shift baru; keranjang dikosongkan.
  Future<void> _closeShift() async {
    final shift = ref.read(shiftProvider).asData?.value;
    if (shift == null) {
      await showOpenShiftDialog(context);
      return;
    }
    final openNew = await showCloseShiftPage(context, shift.id);
    if (openNew == null || !mounted) return;
    ref.read(cartProvider.notifier).clear();
    if (openNew) await showOpenShiftDialog(context);
  }

  // Memakai context halaman (bukan laci yang sudah ditutup).
  void _switchOutlet() => showOutletSwitcher(context, pos: true);

  void _togglePanel(bool wide) {
    if (wide) {
      setState(() => _panelOpen = !_panelOpen);
    } else {
      _scaffold.currentState?.openDrawer();
    }
  }

  Future<void> _pending() async {
    final opened = await showPendingSheet(context);
    // Nota QRISGate yang dibuka: langsung ke layar bayar dengan tagihannya.
    if (opened && mounted && ref.read(pendingProvider.notifier).hasResume) {
      _pay();
    }
  }

  Future<void> _pay() async {
    final pending = ref.read(pendingProvider.notifier);
    // Nota pending QRISGate yang baru dibuka: layar bayar memakai ulang tagihannya.
    final result = await showPaySheet(context, resume: pending.takeResume());
    pending.endResume();
    if (result == null || !mounted) return;
    // Stok berubah di server: muat ulang katalog supaya angka stok di kisi tidak basi.
    ref.read(catalogVersionProvider.notifier).bump();
    if (!result.offline) unawaited(_autoPrint(result));
    await _showSuccess(result);
  }

  /// Cetak otomatis setelah bayar bila diaktifkan dan printer sudah dipilih. Gagal cetak tidak membatalkan nota:
  /// kasir diberi tahu dan bisa mencetak ulang dari dialog sukses.
  Future<void> _autoPrint(SaleResult r) async {
    final l = AppLocalizations.of(context);
    final messenger = ScaffoldMessenger.of(context);
    final printer = ref.read(receiptPrinterProvider);
    final s = await ref.read(printerSettingsProvider.future);
    if (!s.auto || !s.hasPrinter) return;
    try {
      await printer.printSale(r.id, l);
    } catch (e) {
      messenger.showSnackBar(SnackBar(content: Text(printErrorMessage(l, e))));
    }
  }

  Future<void> _showSuccess(SaleResult r) {
    final l = AppLocalizations.of(context);
    return showDialog<void>(
      context: context,
      barrierDismissible: false,
      builder: (ctx) => AlertDialog(
        icon: Icon(Icons.check_circle, size: 48, color: context.pal.success),
        title: Text(l.paySuccessTitle),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(l.paySuccessDoc(r.docNo)),
            const SizedBox(height: 8),
            Text(
              formatMoney(r.total),
              style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w800),
            ),
            if (r.uniqueCode != null) ...[
              const SizedBox(height: 6),
              Text(
                '${l.payEraBreakCode} +${formatMoney(r.uniqueCode!)}',
                style: TextStyle(color: context.pal.textTertiary),
              ),
              Text(
                '${l.payEraBreakPay} ${formatMoney(r.qrisPaid!)}',
                style: const TextStyle(fontWeight: FontWeight.w700),
              ),
            ],
            if (r.receivable > Decimal.zero) ...[
              const SizedBox(height: 6),
              Text(
                l.paySuccessReceivable(formatMoney(r.receivable)),
                style: TextStyle(
                  color: context.pal.danger,
                  fontWeight: FontWeight.w800,
                ),
              ),
              if (DateTime.tryParse(r.dueDate ?? '') != null)
                Text(
                  l.paySuccessDue(
                    DateFormat('d MMM yyyy').format(DateTime.parse(r.dueDate!)),
                  ),
                  style: TextStyle(color: context.pal.textTertiary),
                ),
            ],
            if (r.surcharge > Decimal.zero) ...[
              const SizedBox(height: 6),
              Text(
                l.paySurchargeDone(
                  formatMoney(r.surcharge),
                  formatMoney(r.total + r.surcharge),
                ),
                style: TextStyle(color: context.pal.warningText),
              ),
            ],
            if (r.change > Decimal.zero) ...[
              const SizedBox(height: 6),
              Text(
                l.payChangeDue(formatMoney(r.change)),
                style: TextStyle(
                  color: context.pal.success,
                  fontWeight: FontWeight.w700,
                ),
              ),
            ],
            if (r.offline) ...[
              const SizedBox(height: 10),
              Text(
                l.outboxSavedOffline,
                textAlign: TextAlign.center,
                style: TextStyle(color: context.pal.warningText),
              ),
              if (r.serviceWaived) ...[
                const SizedBox(height: 6),
                Text(
                  l.outboxServiceWaived,
                  textAlign: TextAlign.center,
                  style: TextStyle(
                    color: context.pal.warningText,
                    fontWeight: FontWeight.w700,
                  ),
                ),
              ],
            ],
            if (r.erapayPending) ...[
              const SizedBox(height: 10),
              Text(
                l.payEraPendingTitle,
                style: TextStyle(
                  color: context.pal.warningText,
                  fontWeight: FontWeight.w800,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                l.payEraPendingNotice,
                style: TextStyle(color: context.pal.textTertiary, fontSize: 12),
              ),
            ],
          ],
        ),
        actionsPadding: const EdgeInsets.fromLTRB(24, 8, 24, 20),
        actions: [
          // Tombol bertumpuk, selebar dialog, dengan jarak di antaranya.
          Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              if (!r.offline) PrintReceiptButton(saleId: r.id),
              const SizedBox(height: 12),
              FilledButton(
                onPressed: () => Navigator.of(ctx).pop(),
                child: Text(l.payNewSale),
              ),
            ],
          ),
        ],
      ),
    );
  }

  void _openCartSheet() {
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (ctx) => DraggableScrollableSheet(
        expand: false,
        initialChildSize: 0.85,
        minChildSize: 0.4,
        maxChildSize: 0.95,
        builder: (_, scroll) => CartPane(
          scrollController: scroll,
          onPay: () {
            Navigator.of(ctx).pop();
            _pay();
          },
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final wide = MediaQuery.sizeOf(context).width >= _wideBreakpoint;
    final session = ref.watch(sessionProvider);
    final tenantName = session is SessionSignedIn
        ? session.profile.tenant.name
        : '';
    final outletId = session is SessionSignedIn
        ? session.profile.outlet.id
        : '';

    // Tunggu bayar QRISGate: parkir / lunas diberitahukan di bagian ATAS layar (tidak menutupi tombol bayar di bawah).
    ref.listen(eraNoticeProvider, (_, e) {
      if (e == null) return;
      final m = ScaffoldMessenger.of(context);
      m.hideCurrentMaterialBanner();
      m.showMaterialBanner(
        MaterialBanner(
          backgroundColor: e.paid ? pal.success : pal.sunken,
          content: Text(
            e.paid
                ? l.pendingEraPaidToast(
                    e.name.isEmpty ? l.pendingNo(e.no) : e.name,
                    formatMoney(e.amount ?? Decimal.zero),
                  )
                : l.pendingEraParked(e.no),
            style: TextStyle(color: e.paid ? Colors.white : null),
          ),
          actions: [
            TextButton(
              onPressed: m.hideCurrentMaterialBanner,
              child: Text(
                MaterialLocalizations.of(context).closeButtonLabel,
                style: TextStyle(color: e.paid ? Colors.white : null),
              ),
            ),
          ],
        ),
      );
      Timer(const Duration(seconds: 6), () {
        if (mounted) m.hideCurrentMaterialBanner();
      });
    });

    // Cabang berganti: keranjang cabang tujuan dipulihkan (yang lama tersimpan di kuncinya sendiri), shift dimuat ulang, katalog dimuat ulang (ProductPane ber-key).
    ref.listen(sessionProvider, (prev, next) {
      if (prev is SessionSignedIn &&
          next is SessionSignedIn &&
          prev.profile.outlet.id != next.profile.outlet.id) {
        ref
            .read(cartProvider.notifier)
            .restore(); // keranjang milik cabang tujuan (kosong bila tak ada)
        ref
            .read(pendingProvider.notifier)
            .load(); // nota pending milik cabang tujuan
        ref.invalidate(
          shortcutsProvider,
        ); // harga pintasan = harga efektif cabang aktif
        ref.invalidate(shiftProvider);
        _shiftPrompted = false;
        _ensureShift();
      }
    });

    return Scaffold(
      key: _scaffold,
      drawer: wide
          ? null
          : Drawer(
              width: 300,
              child: SafeArea(
                child: OutletPanel(
                  onClose: () => Navigator.of(context).pop(),
                  onPending: _pending,
                  onSalesToday: () => showSalesTodayPage(context),
                  onPrinter: () => showPrinterSheet(context),
                  onCloseShift: _closeShift,
                  onSwitchOutlet: _switchOutlet,
                ),
              ),
            ),
      appBar: AppBar(
        leading: IconButton(
          tooltip: l.posPanelToggle,
          icon: Badge(
            isLabelVisible: ref.watch(inboxUnreadProvider) > 0,
            smallSize: 9,
            child: Icon(wide && _panelOpen ? Icons.menu_open : Icons.menu),
          ),
          onPressed: () => _togglePanel(wide),
        ),
        titleSpacing: 0,
        // Nama usaha (PT/toko) menggantikan tulisan "Kasir" + kode cabang.
        title: Text(
          tenantName.isEmpty ? l.posTitle : tenantName,
          overflow: TextOverflow.ellipsis,
          style: const TextStyle(fontWeight: FontWeight.w700),
        ),
        actions: [
          const OutboxButton(),
          const ModeButton(),
          const SettingsButton(),
        ],
      ),
      body: wide
          ? Row(
              children: [
                // Panel info outlet: lebar 0 saat tertutup (bawaan).
                AnimatedContainer(
                  duration: const Duration(milliseconds: 220),
                  curve: Curves.easeOutCubic,
                  width: _panelOpen ? 260 : 0,
                  decoration: BoxDecoration(
                    border: Border(
                      right: BorderSide(
                        color: _panelOpen ? pal.border : Colors.transparent,
                      ),
                    ),
                  ),
                  clipBehavior: Clip.hardEdge,
                  child: OverflowBox(
                    alignment: Alignment.centerLeft,
                    minWidth: 260,
                    maxWidth: 260,
                    child: OutletPanel(
                      onClose: () => setState(() => _panelOpen = false),
                      onPending: _pending,
                      onSalesToday: () => showSalesTodayPage(context),
                      onPrinter: () => showPrinterSheet(context),
                      onCloseShift: _closeShift,
                          onSwitchOutlet: _switchOutlet,
                    ),
                  ),
                ),
                Expanded(child: ProductPane(key: ValueKey(outletId))),
                Container(
                  width: 380,
                  decoration: BoxDecoration(
                    border: Border(left: BorderSide(color: pal.border)),
                  ),
                  child: CartPane(onPay: _pay),
                ),
              ],
            )
          : Column(
              children: [
                Expanded(child: ProductPane(key: ValueKey(outletId))),
                _CartBar(onOpen: _openCartSheet, onPay: _pay),
              ],
            ),
    );
  }
}

// ------------------------------------------------------------------ panel info outlet ("MAIN")

class OutletPanel extends ConsumerWidget {
  const OutletPanel({
    super.key,
    required this.onClose,
    required this.onPending,
    required this.onSalesToday,
    required this.onPrinter,
    required this.onCloseShift,
    required this.onSwitchOutlet,
  });

  final VoidCallback onClose;
  final VoidCallback onPending;
  final VoidCallback onSalesToday;
  final VoidCallback onPrinter;
  final VoidCallback onCloseShift;
  final VoidCallback onSwitchOutlet;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final session = ref.watch(sessionProvider);
    final shift = ref.watch(shiftProvider);
    if (session is! SessionSignedIn) return const SizedBox.shrink();
    final p = session.profile;

    Widget kv(String k, String v) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            k.toUpperCase(),
            style: TextStyle(
              fontSize: 10.5,
              letterSpacing: 0.5,
              fontWeight: FontWeight.w600,
              color: pal.textTertiary,
            ),
          ),
          const SizedBox(height: 2),
          Text(v, style: const TextStyle(fontWeight: FontWeight.w600)),
        ],
      ),
    );

    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        Container(
          padding: const EdgeInsets.all(14),
          decoration: BoxDecoration(
            color: pal.primarySoft,
            borderRadius: BorderRadius.circular(14),
          ),
          child: Row(
            children: [
              Icon(Icons.storefront, color: pal.primary),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      p.outlet.code,
                      style: TextStyle(
                        fontSize: 18,
                        fontWeight: FontWeight.w800,
                        color: pal.primary,
                      ),
                    ),
                    Text(
                      p.outlet.name,
                      style: TextStyle(color: pal.textTertiary, fontSize: 12.5),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 8),
        kv(l.posPanelBusiness, p.tenant.name),
        kv(l.posPanelCashier, p.user.name),
        kv(l.posPanelVersion, ref.watch(appVersionProvider).value ?? '-'),
        shift.when(
          data: (s) => kv(
            l.posPanelShift,
            s == null
                ? l.posShiftNone
                : '${s.docNo}\n${l.posShiftOpenedAt(DateFormat('d MMM HH:mm').format(s.openedAt))}',
          ),
          loading: () => kv(l.posPanelShift, '...'),
          error: (e, _) => kv(
            l.posPanelShift,
            e is ApiError ? e.message(l) : l.errorUnknown,
          ),
        ),
        const SizedBox(height: 16),
        _PanelAction(
          icon: Icons.notifications_outlined,
          label: l.notifTitle,
          count: ref.watch(inboxUnreadProvider),
          outline: context.pal.success,
          onTap: () {
            onClose();
            showInboxSheet(context, ref);
          },
        ),
        const SizedBox(height: 4),
        _PanelAction(
          icon: Icons.pending_actions_outlined,
          label: l.pendingListTooltip,
          filled: true,
          count: ref.watch(pendingProvider.select((p) => p.length)),
          onTap: () {
            onClose();
            onPending();
          },
        ),
        const SizedBox(height: 8),
        _PanelAction(
          icon: Icons.receipt_long,
          label: l.posSalesTodayTooltip,
          filled: true,
          onTap: () {
            onClose();
            onSalesToday();
          },
        ),
        const SizedBox(height: 8),
        _PanelAction(
          icon: Icons.print_outlined,
          label: l.printerMenu,
          filled: true,
          onTap: () {
            onClose();
            onPrinter();
          },
        ),
        const SizedBox(height: 8),
        _PanelAction(
          icon: Icons.lock_clock,
          label: l.posShiftCloseTooltip,
          filled: true,
          onTap: () {
            onClose();
            onCloseShift();
          },
        ),
        const Padding(
          padding: EdgeInsets.symmetric(vertical: 12),
          child: Divider(height: 1),
        ),
        _PanelAction(
          icon: Icons.swap_horiz,
          label: l.outletSwitch,
          onTap: () {
            onClose();
            onSwitchOutlet();
          },
        ),
        // Akun "Hanya Kasir" terkunci di layar kasir (router memantulkan '/'), jadi satu-satunya jalan keluar = logout.
        if (p.permissions.posOnly)
          _PanelAction(
            icon: Icons.logout,
            label: l.logout,
            onTap: () {
              onClose();
              ref.read(sessionProvider.notifier).logout();
            },
          )
        else
          _PanelAction(
            icon: Icons.arrow_back,
            label: l.posBackHome,
            onTap: () {
              onClose();
              context.go('/');
            },
          ),
      ],
    );
  }
}

// ------------------------------------------------------------------ pencarian + kisi barang

class ProductPane extends ConsumerStatefulWidget {
  const ProductPane({super.key, this.waiter = false});

  /// Layar pelayan: tanpa pintasan kasir (server menolaknya bagi akun pelayan).
  final bool waiter;

  @override
  ConsumerState<ProductPane> createState() => _ProductPaneState();
}

class _ProductPaneState extends ConsumerState<ProductPane> {
  final _search = TextEditingController();
  final _focus = FocusNode();
  Timer? _debounce;
  int _seq = 0;

  List<PosItem> _items = const [];
  bool _loading = true;
  ApiError? _error;

  // Halaman berikutnya (keyset): dimuat saat gulir mendekati dasar kisi.
  final _scroll = ScrollController();
  String _cursor = '';
  bool _loadingMore = false;

  @override
  void initState() {
    super.initState();
    _scroll.addListener(_onScroll);
    _load('');
    _loadCategories();
  }

  void _onScroll() {
    if (_scroll.hasClients &&
        _scroll.position.extentAfter < 600 &&
        _cursor.isNotEmpty &&
        !_loadingMore &&
        !_loading) {
      _loadMore();
    }
  }

  Future<void> _loadMore() async {
    final my = _seq;
    final cursor = _cursor;
    setState(() => _loadingMore = true);
    try {
      final r = await ref
          .read(posRepositoryProvider)
          .searchPage(
            _search.text.trim(),
            categoryId: _categoryId,
            cursor: cursor,
          );
      if (my != _seq || !mounted) return;
      // Barang bisa bergeser antar-halaman; buang duplikat berdasarkan id.
      final seen = {for (final i in _items) i.id};
      setState(() {
        _items = [
          ..._items,
          for (final i in r.items)
            if (seen.add(i.id)) i,
        ];
        _cursor = r.nextCursor;
      });
    } on ApiError {
      // Gagal memuat lanjutan: kisi tetap utuh; gulir lagi untuk mencoba ulang.
    } finally {
      if (mounted) setState(() => _loadingMore = false);
    }
  }

  /// Tarik-untuk-muat-ulang: katalog (stok/harga terbaru), kategori, dan pintasan.
  Future<void> _refresh() async {
    ref.invalidate(shortcutsProvider);
    ref.invalidate(fnbProvider);
    _loadCategories();
    await _load(_search.text.trim());
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _scroll.dispose();
    _search.dispose();
    _focus.dispose();
    super.dispose();
  }

  String? _categoryId;
  List<Salesperson> _categories = const [];

  Future<void> _loadCategories() async {
    try {
      final c = await ref.read(posRepositoryProvider).categories();
      if (mounted) setState(() => _categories = c);
    } on ApiError {
      // Tanpa daftar kategori, katalog tetap bisa dicari; filter saja yang tidak tampil.
    }
  }

  Future<void> _load(String q) async {
    final my = ++_seq;
    setState(() {
      _loading = true;
      _loadingMore = false;
      _error = null;
    });
    try {
      final r = await ref
          .read(posRepositoryProvider)
          .searchPage(q, categoryId: _categoryId);
      if (my != _seq || !mounted) return;
      setState(() {
        _items = r.items;
        _cursor = r.nextCursor;
      });
    } on ApiError catch (e) {
      if (my == _seq && mounted) setState(() => _error = e);
    } finally {
      if (my == _seq && mounted) setState(() => _loading = false);
    }
  }

  void _onChanged(String q) {
    setState(() {}); // tombol hapus pada kotak cari
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 300), () => _load(q.trim()));
  }

  /// Enter (juga dari pemindai barcode HID): kode/barcode persis → langsung masuk keranjang.
  Future<void> _onSubmit(String raw) async {
    final q = raw.trim();
    if (q.isEmpty) return _focus.requestFocus();
    _debounce?.cancel();
    try {
      final exact = await ref.read(posRepositoryProvider).exact(q);
      if (!mounted) return;
      if (exact.length == 1) {
        _search.clear();
        _load('');
        await addToCart(context, ref, exact.first);
      } else {
        await _load(q);
      }
    } on ApiError catch (e) {
      if (mounted) setState(() => _error = e);
    }
    _focus.requestFocus();
  }

  /// Kamera: tiap kode yang terbaca dicari persis di server; satu barang cocok → masuk keranjang.
  Future<void> _scan() async {
    final l = AppLocalizations.of(context);
    await showScanPage(
      context,
      onCode: (code) async {
        try {
          final exact = await ref.read(posRepositoryProvider).exact(code);
          if (exact.length == 1 && mounted) {
            final name = exact.first.name;
            return await addToCart(context, ref, exact.first)
                ? ScanOutcome(ok: true, text: l.scanAdded(name))
                : ScanOutcome(ok: false, text: name);
          }
          return ScanOutcome(
            ok: false,
            text: exact.isEmpty ? l.scanNotFound(code) : l.scanAmbiguous(code),
          );
        } on ApiError catch (e) {
          return ScanOutcome(ok: false, text: e.message(l));
        }
      },
    );
    if (mounted) _focus.requestFocus();
  }

  Widget _searchField(AppLocalizations l, AppPalette pal) => TextField(
    controller: _search,
    focusNode: _focus,
    textInputAction: TextInputAction.search,
    onChanged: _onChanged,
    onSubmitted: _onSubmit,
    decoration: InputDecoration(
      hintText: l.posSearchHint,
      prefixIcon: Icon(Icons.search, color: pal.textTertiary),
      suffixIcon: _search.text.isEmpty
          ? IconButton(
              tooltip: l.posScanTooltip,
              icon: const Icon(Icons.qr_code_scanner),
              onPressed: _scan,
            )
          : IconButton(
              icon: const Icon(Icons.close, size: 18),
              onPressed: () {
                _search.clear();
                _load('');
                setState(() {});
              },
            ),
    ),
  );

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    ref.listen(catalogVersionProvider, (_, _) => _load(_search.text.trim()));
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 12, 12, 8),
          child: Row(
            children: [
              Expanded(child: _searchField(l, pal)),
              if (!ref.watch(cartProvider.select((c) => c.isEmpty)))
                IconButton(
                  tooltip: l.posClearCart,
                  icon: const Icon(Icons.delete_sweep_outlined),
                  onPressed: () => _confirmClearCart(context, ref),
                ),
            ],
          ),
        ),
        if (_categories.isNotEmpty)
          SizedBox(
            height: 40,
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.symmetric(horizontal: 12),
              itemCount: _categories.length + 1,
              separatorBuilder: (_, _) => const SizedBox(width: 8),
              itemBuilder: (_, i) {
                final c = i == 0 ? null : _categories[i - 1];
                return ChoiceChip(
                  label: Text(c?.name ?? l.categoryAll),
                  selected: _categoryId == c?.id,
                  onSelected: (_) {
                    setState(() => _categoryId = c?.id);
                    _load(_search.text.trim());
                  },
                );
              },
            ),
          ),
        if (!widget.waiter && _search.text.isEmpty && _categoryId == null)
          const ShortcutsStrip(),
        Expanded(
          child: RefreshIndicator(
            onRefresh: _refresh,
            child: _error != null
                ? _scrollableMessage(
                    Text(
                      _error!.message(l),
                      style: TextStyle(color: pal.danger),
                    ),
                  )
                : _loading && _items.isEmpty
                ? const Center(child: CircularProgressIndicator())
                : _items.isEmpty
                ? _scrollableMessage(
                    Text(
                      l.posSearchEmpty,
                      style: TextStyle(color: pal.textTertiary),
                    ),
                  )
                // Gaya kanban/masonry: tinggi kartu mengikuti panjang nama, tanpa dipotong.
                : MasonryGridView.builder(
                    controller: _scroll,
                    physics: const AlwaysScrollableScrollPhysics(),
                    padding: const EdgeInsets.fromLTRB(12, 4, 12, 12),
                    gridDelegate:
                        const SliverSimpleGridDelegateWithMaxCrossAxisExtent(
                          maxCrossAxisExtent: 190,
                        ),
                    crossAxisSpacing: 10,
                    mainAxisSpacing: 10,
                    itemCount: _items.length,
                    itemBuilder: (_, i) => _ProductCard(item: _items[i]),
                  ),
          ),
        ),
        if (_loadingMore) const LinearProgressIndicator(minHeight: 2),
      ],
    );
  }

  /// Pesan di tengah yang tetap bisa ditarik (RefreshIndicator butuh isi yang bisa digulir).
  Widget _scrollableMessage(Widget child) => LayoutBuilder(
    builder: (_, c) => ListView(
      physics: const AlwaysScrollableScrollPhysics(),
      children: [
        SizedBox(
          height: c.maxHeight,
          child: Center(child: child),
        ),
      ],
    ),
  );
}

class _ProductCard extends ConsumerStatefulWidget {
  const _ProductCard({required this.item});

  final PosItem item;

  @override
  ConsumerState<_ProductCard> createState() => _ProductCardState();
}

class _ProductCardState extends ConsumerState<_ProductCard>
    with SingleTickerProviderStateMixin {
  // Umpan balik saat ditambahkan: kartu "membal" sebentar dan lencana centang muncul lalu memudar.
  late final AnimationController _fx = AnimationController(
    vsync: this,
    duration: const Duration(milliseconds: 650),
  );

  PosItem get item => widget.item;

  @override
  void dispose() {
    _fx.dispose();
    super.dispose();
  }

  Future<void> _add() async {
    if (!await addToCart(context, ref, item, askQty: true) || !mounted) return;
    HapticFeedback.lightImpact();
    _fx.forward(from: 0);
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    // Sisa stok hanya tampil di Mode Persediaan; Mode Penjualan menampilkan satuan saja.
    final showStock =
        item.isGoods && ref.watch(appModeProvider) == AppMode.inventory;
    final out = showStock && item.stockDisplay <= Decimal.zero;
    // Jumlah barang ini di keranjang (akumulasi semua input), tampil terus di pojok kartu.
    final inCart = ref.watch(
      cartProvider.select(
        (c) => c.lines
            .where((x) => x.item.id == item.id)
            .fold(Decimal.zero, (a, x) => a + x.qty),
      ),
    );
    return AnimatedBuilder(
      animation: _fx,
      builder: (context, child) {
        final t = _fx.value;
        // Membal 1 -> 1.06 -> 1 pada 30% pertama, lalu centang memudar di sisa durasi.
        final bump = t < 0.3
            ? 1 + 0.06 * Curves.easeOut.transform(t / 0.3)
            : 1 + 0.06 * (1 - Curves.easeIn.transform((t - 0.3) / 0.7));
        return Transform.scale(
          scale: bump,
          child: Stack(
            children: [
              child!,
              if (inCart > Decimal.zero)
                Positioned(
                  top: 6,
                  right: 6,
                  child: IgnorePointer(
                    child: Container(
                      padding: const EdgeInsets.symmetric(
                        horizontal: 7,
                        vertical: 3,
                      ),
                      decoration: BoxDecoration(
                        color: pal.success,
                        borderRadius: BorderRadius.circular(10),
                      ),
                      child: Text(
                        l.posInCart(formatQty(inCart), item.unit).trim(),
                        textAlign: TextAlign.center,
                        style: const TextStyle(
                          color: Colors.white,
                          fontSize: 12,
                          fontWeight: FontWeight.w800,
                        ),
                      ),
                    ),
                  ),
                ),
            ],
          ),
        );
      },
      child: Material(
        color: pal.surface,
        borderRadius: BorderRadius.circular(14),
        child: InkWell(
          borderRadius: BorderRadius.circular(14),
          onTap: _add,
          child: Container(
            padding: const EdgeInsets.all(10),
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: pal.border),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                ClipRRect(
                  borderRadius: BorderRadius.circular(9),
                  child: AspectRatio(
                    aspectRatio: 1,
                    child: ItemThumb(
                      itemId: item.id,
                      imageId: item.mainImageId,
                      name: item.name,
                    ),
                  ),
                ),
                const SizedBox(height: 8),
                Text(
                  item.name,
                  style: const TextStyle(
                    fontWeight: FontWeight.w600,
                    fontSize: 13,
                    height: 1.25,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  formatMoney(item.price),
                  style: TextStyle(
                    fontWeight: FontWeight.w800,
                    color: pal.accent,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  showStock
                      ? l.posStock(formatQty(item.stockDisplay))
                      : item.unit,
                  style: TextStyle(
                    fontSize: 11,
                    color: out ? pal.danger : pal.textTertiary,
                    fontWeight: out ? FontWeight.w600 : FontWeight.w400,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

// ------------------------------------------------------------------ keranjang

/// Kosongkan keranjang setelah kasir mengonfirmasi (hindari hilang karena salah ketuk).
Future<void> _confirmClearCart(BuildContext context, WidgetRef ref) async {
  HapticFeedback.mediumImpact();
  final ok = await showDialog<bool>(
    context: context,
    builder: (_) => const _ClearCartDialog(),
  );
  if (ok != true) return;
  HapticFeedback.mediumImpact();
  ref.read(cartProvider.notifier).clear();
}

/// Dialog konfirmasi: ikon tong sampah bergoyang, ringkasan isi yang akan dihapus, dua tombol sejajar.
class _ClearCartDialog extends ConsumerWidget {
  const _ClearCartDialog();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final cart = ref.watch(cartProvider);
    final count = int.tryParse(formatQty(cart.itemCount)) ?? cart.lines.length;
    final total = cart.quote?.total;
    return Dialog(
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(24)),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(20, 24, 20, 20),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            // Tutup tong sampah membuka dan bergoyang saat dialog muncul.
            TweenAnimationBuilder<double>(
              tween: Tween(begin: 0, end: 1),
              duration: const Duration(milliseconds: 700),
              builder: (_, t, child) {
                final shake = math.sin(t * math.pi * 6) * (1 - t) * 0.35;
                final pop = Curves.elasticOut.transform(t.clamp(0.0, 1.0));
                return Transform.scale(
                  scale: 0.5 + 0.5 * pop,
                  child: Transform.rotate(angle: shake, child: child),
                );
              },
              child: Container(
                width: 72,
                height: 72,
                decoration: BoxDecoration(
                  color: pal.danger.withValues(alpha: 0.12),
                  shape: BoxShape.circle,
                ),
                child: Icon(
                  Icons.delete_sweep_rounded,
                  size: 38,
                  color: pal.danger,
                ),
              ),
            ),
            const SizedBox(height: 16),
            Text(
              l.posClearCartAsk,
              textAlign: TextAlign.center,
              style: const TextStyle(fontSize: 19, fontWeight: FontWeight.w800),
            ),
            const SizedBox(height: 12),
            Container(
              width: double.infinity,
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
              decoration: BoxDecoration(
                color: pal.sunken,
                borderRadius: BorderRadius.circular(12),
              ),
              child: Row(
                children: [
                  Icon(
                    Icons.shopping_cart_outlined,
                    size: 20,
                    color: pal.textTertiary,
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      l.posItemsCount(count),
                      style: const TextStyle(fontWeight: FontWeight.w600),
                    ),
                  ),
                  if (total != null)
                    Text(
                      formatMoney(total),
                      style: const TextStyle(fontWeight: FontWeight.w800),
                    ),
                ],
              ),
            ),
            const SizedBox(height: 10),
            Text(
              l.posClearCartAskBody,
              textAlign: TextAlign.center,
              style: TextStyle(color: pal.textTertiary, fontSize: 13),
            ),
            const SizedBox(height: 18),
            Row(
              children: [
                Expanded(
                  child: OutlinedButton(
                    style: OutlinedButton.styleFrom(
                      minimumSize: const Size.fromHeight(46),
                    ),
                    onPressed: () => Navigator.of(context).pop(false),
                    child: Text(l.posClearCartNo),
                  ),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: FilledButton(
                    style: FilledButton.styleFrom(
                      minimumSize: const Size.fromHeight(46),
                      backgroundColor: pal.danger,
                      foregroundColor: Colors.white,
                    ),
                    onPressed: () => Navigator.of(context).pop(true),
                    child: Text(l.posClearCartYes),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _CartBar extends ConsumerWidget {
  const _CartBar({required this.onOpen, required this.onPay});

  final VoidCallback onOpen;
  final VoidCallback onPay;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final cart = ref.watch(cartProvider);
    return Material(
      color: pal.surface,
      elevation: 8,
      child: SafeArea(
        top: false,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(14, 10, 14, 10),
          child: Row(
            children: [
              Expanded(
                child: InkWell(
                  onTap: onOpen,
                  borderRadius: BorderRadius.circular(10),
                  child: Padding(
                    padding: const EdgeInsets.symmetric(vertical: 4),
                    child: Row(
                      children: [
                        // Kunci per jumlah: tiap perubahan memutar ulang animasi membal.
                        TweenAnimationBuilder<double>(
                          key: ValueKey(cart.itemCount),
                          tween: Tween(begin: 1.35, end: 1),
                          duration: const Duration(milliseconds: 350),
                          curve: Curves.easeOutBack,
                          builder: (_, v, child) =>
                              Transform.scale(scale: v, child: child),
                          child: Badge(
                            isLabelVisible: !cart.isEmpty,
                            label: Text(formatQty(cart.itemCount)),
                            child: const Icon(
                              Icons.shopping_cart_outlined,
                              size: 28,
                            ),
                          ),
                        ),
                        const SizedBox(width: 12),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                l.posViewCart,
                                style: TextStyle(
                                  fontSize: 11,
                                  color: pal.textTertiary,
                                ),
                              ),
                              Text(
                                cart.isEmpty
                                    ? '—'
                                    : (cart.quote == null
                                          ? '...'
                                          : formatMoney(cart.quote!.total)),
                                style: const TextStyle(
                                  fontSize: 18,
                                  fontWeight: FontWeight.w800,
                                ),
                              ),
                            ],
                          ),
                        ),
                        const Icon(Icons.keyboard_arrow_up),
                      ],
                    ),
                  ),
                ),
              ),
              const SizedBox(width: 4),
              SizedBox(
                width: 120,
                child: FilledButton(
                  onPressed: cart.canPay ? onPay : null,
                  child: Text(l.posConfirm),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class CartPane extends ConsumerWidget {
  const CartPane({super.key, required this.onPay, this.scrollController});

  final VoidCallback onPay;
  final ScrollController? scrollController;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final cart = ref.watch(cartProvider);
    final ctrl = ref.read(cartProvider.notifier);
    final q = cart.quote;

    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 8, 4),
          child: Row(
            children: [
              Expanded(
                child: Row(
                  children: [
                    Flexible(
                      child: Text(
                        l.posCartTitle,
                        overflow: TextOverflow.ellipsis,
                        style: const TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ),
                    const SizedBox(width: 8),
                    if (!cart.isEmpty)
                      Flexible(
                        child: Text(
                          l.posItemsCount(
                            int.tryParse(formatQty(cart.itemCount)) ??
                                cart.lines.length,
                          ),
                          overflow: TextOverflow.ellipsis,
                          style: TextStyle(
                            color: pal.textTertiary,
                            fontSize: 12.5,
                          ),
                        ),
                      ),
                  ],
                ),
              ),
              if (!cart.isEmpty)
                IconButton(
                  tooltip: l.pendingHoldTooltip,
                  icon: const Icon(Icons.pause_circle_outline),
                  onPressed: () async {
                    final held = await showHoldDialog(context, ref);
                    if (held && scrollController != null && context.mounted) {
                      Navigator.of(context)
                          .pop(); // tutup lembar keranjang di HP
                    }
                  },
                ),
            ],
          ),
        ),
        const _MemberBar(),
        if (cart.service.isNotEmpty)
          Padding(
            padding: const EdgeInsets.fromLTRB(12, 0, 12, 6),
            child: ServicePicker(
              value: cart.service,
              onChanged: ctrl.setService,
            ),
          ),
        Expanded(
          child: cart.isEmpty
              ? const EmptyCart()
              : ListView.separated(
                  controller: scrollController,
                  padding: const EdgeInsets.symmetric(horizontal: 12),
                  itemCount: cart.lines.length,
                  separatorBuilder: (_, _) =>
                      Divider(height: 1, color: pal.border),
                  itemBuilder: (_, i) {
                    final line = cart.lines[i];
                    final ql = q != null && q.lines.length == cart.lines.length
                        ? q.lines[i]
                        : null;
                    return CartRow(line: line, quote: ql);
                  },
                ),
        ),
        Material(
          color: pal.surface,
          child: Container(
            padding: const EdgeInsets.fromLTRB(16, 10, 16, 14),
            decoration: BoxDecoration(
              border: Border(top: BorderSide(color: pal.border)),
            ),
            child: SafeArea(
              top: false,
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  SwitchListTile(
                    dense: true,
                    contentPadding: EdgeInsets.zero,
                    title: Text(
                      l.posTaxToggle,
                      style: const TextStyle(fontSize: 13),
                    ),
                    value: cart.applyTax,
                    onChanged: ctrl.setTax,
                  ),
                  if (!cart.isEmpty)
                    Align(
                      alignment: Alignment.centerLeft,
                      child: TextButton.icon(
                        style: TextButton.styleFrom(
                          minimumSize: const Size(0, 36),
                          padding: EdgeInsets.zero,
                        ),
                        onPressed: () => showCostsSheet(context),
                        icon: Icon(
                          cart.costs.isNotEmpty || cart.note.isNotEmpty
                              ? Icons.edit_note
                              : Icons.add_circle_outline,
                          size: 18,
                        ),
                        label: Text(
                          cart.costs.isNotEmpty || cart.note.isNotEmpty
                              ? [
                                  if (cart.note.isNotEmpty) cart.note,
                                  if (cart.costs.isNotEmpty)
                                    '${l.posOtherCost} ${formatMoney(cart.costsTotal)}',
                                ].join(' · ')
                              : l.posCostsButton,
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                    ),
                  if (q != null) ...[
                    _sum(l.posSubtotal, formatMoney(q.subtotal), pal),
                    if (q.discount > Decimal.zero)
                      _sum(l.posDiscount, '- ${formatMoney(q.discount)}', pal),
                    if (q.redeemAmount > Decimal.zero)
                      _sum(
                        l.memberRedeemTitle,
                        '- ${formatMoney(q.redeemAmount)}',
                        pal,
                      ),
                    if (q.serviceCharge > Decimal.zero)
                      _sum(
                        l.fnbServiceCharge(formatQty(q.servicePct)),
                        formatMoney(q.serviceCharge),
                        pal,
                      ),
                    if (q.taxStore > Decimal.zero)
                      _sum(
                        l.posTaxStore(formatQty(q.taxStorePct)),
                        formatMoney(q.taxStore),
                        pal,
                      ),
                    if (q.taxGov > Decimal.zero)
                      _sum(
                        l.posTaxGov(formatQty(q.taxGovPct)),
                        formatMoney(q.taxGov),
                        pal,
                      ),
                    if (q.otherCost > Decimal.zero)
                      _sum(l.posOtherCost, formatMoney(q.otherCost), pal),
                  ],
                  if (cart.quoteError != null)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 4),
                      child: Text(
                        cart.quoteError!.fields.containsKey('redeem_points')
                            ? l.errorRedeemInvalid
                            : cart.quoteError!.message(l),
                        style: TextStyle(color: pal.danger, fontSize: 12.5),
                      ),
                    ),
                  Row(
                    mainAxisAlignment: MainAxisAlignment.spaceBetween,
                    children: [
                      Text(
                        l.posTotal,
                        style: const TextStyle(fontWeight: FontWeight.w700),
                      ),
                      Row(
                        children: [
                          if (cart.quoting)
                            const SizedBox(
                              width: 14,
                              height: 14,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            ),
                          const SizedBox(width: 8),
                          Text(
                            q == null ? '—' : formatMoney(q.total),
                            style: const TextStyle(
                              fontSize: 22,
                              fontWeight: FontWeight.w800,
                            ),
                          ),
                        ],
                      ),
                    ],
                  ),
                  const SizedBox(height: 10),
                  FilledButton(
                    onPressed: cart.canPay ? onPay : null,
                    child: Text(l.posConfirm),
                  ),
                ],
              ),
            ),
          ),
        ),
      ],
    );
  }

  Widget _sum(String k, String v, AppPalette pal) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 2),
    child: Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: [
        Text(k, style: TextStyle(color: pal.textTertiary, fontSize: 13)),
        Text(v, style: const TextStyle(fontSize: 13)),
      ],
    ),
  );
}

/// Baris member di atas keranjang: pelanggan umum / member terpilih (poin, deposit, poin yang akan didapat) + tombol tukar poin.
class _MemberBar extends ConsumerWidget {
  const _MemberBar();

  Widget _salesperson(BuildContext context, WidgetRef ref) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final sp = ref.watch(cartProvider.select((c) => c.salesperson));
    return InkWell(
      borderRadius: BorderRadius.circular(8),
      onTap: () => showSalespersonPicker(context),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(4, 6, 4, 0),
        child: Row(
          children: [
            Icon(Icons.badge_outlined, size: 16, color: pal.textTertiary),
            const SizedBox(width: 6),
            Text(
              '${l.salespersonLabel}: ',
              style: TextStyle(fontSize: 12, color: pal.textTertiary),
            ),
            Flexible(
              child: Text(
                sp?.name ?? l.salespersonNone,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  fontSize: 12,
                  fontWeight: sp == null ? FontWeight.w400 : FontWeight.w700,
                  color: sp == null ? pal.textTertiary : pal.primary,
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final cart = ref.watch(cartProvider);
    final m = cart.member;
    final qm = cart.quote?.member;
    final earn = cart.quote?.pointsEarn ?? 0;

    String detail() {
      if (m == null) return '';
      final parts = <String>[
        if (m.level.isNotEmpty) m.level,
        if (qm != null)
          l.memberPointsAndDeposit(qm.points, formatMoney(qm.deposit)),
        if (earn > 0) l.memberEarn(earn),
      ];
      return parts.join(' · ');
    }

    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 0, 12, 6),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Material(
            color: m == null ? pal.sunken : pal.primarySoft,
            borderRadius: BorderRadius.circular(12),
            child: InkWell(
              borderRadius: BorderRadius.circular(12),
              onTap: () => showMemberPicker(context),
              child: Padding(
                padding: const EdgeInsets.fromLTRB(12, 8, 4, 8),
                child: Row(
                  children: [
                    Icon(
                      m == null ? Icons.person_outline : Icons.person,
                      color: m == null ? pal.textTertiary : pal.primary,
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            m == null
                                ? l.memberGeneral
                                : '${m.name} [${m.code}]',
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: TextStyle(
                              fontWeight: FontWeight.w600,
                              fontSize: 13.5,
                              color: m == null ? pal.textTertiary : null,
                            ),
                          ),
                          if (m != null)
                            Text(
                              detail(),
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(
                                fontSize: 11.5,
                                color: pal.textTertiary,
                              ),
                            ),
                        ],
                      ),
                    ),
                    if (m != null && !cart.isEmpty)
                      IconButton(
                        tooltip: l.memberRedeemTitle,
                        onPressed: () => showRedeemDialog(context),
                        icon: Badge(
                          isLabelVisible: cart.redeemPoints > 0,
                          label: Text('-${cart.redeemPoints}'),
                          child: const Icon(Icons.loyalty_outlined),
                        ),
                      )
                    else
                      Padding(
                        padding: const EdgeInsets.only(right: 8),
                        child: Text(
                          m == null ? l.memberChoose : l.memberChange,
                          style: TextStyle(
                            fontSize: 12,
                            fontWeight: FontWeight.w600,
                            color: pal.primary,
                          ),
                        ),
                      ),
                  ],
                ),
              ),
            ),
          ),
          _salesperson(context, ref),
        ],
      ),
    );
  }
}

/// Pilihan makan di tempat / bawa pulang (Mode Restoran).
class ServicePicker extends StatelessWidget {
  const ServicePicker({super.key, required this.value, required this.onChanged});

  final String value;
  final ValueChanged<String>? onChanged;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final change = onChanged;
    return SegmentedButton<String>(
      showSelectedIcon: false,
      segments: [
        ButtonSegment(
          value: 'dine_in',
          icon: const Icon(Icons.restaurant, size: 18),
          label: Text(l.fnbDineIn),
        ),
        ButtonSegment(
          value: 'takeaway',
          icon: const Icon(Icons.takeout_dining_outlined, size: 18),
          label: Text(l.fnbTakeaway),
        ),
      ],
      selected: {value},
      onSelectionChanged: change == null ? null : (s) => change(s.first),
    );
  }
}

/// Satu baris keranjang. [waiter] = layar pelayan: tanpa ubah harga/potongan.
class CartRow extends ConsumerWidget {
  const CartRow({
    super.key,
    required this.line,
    required this.quote,
    this.waiter = false,
  });

  final CartLine line;
  final QuoteLine? quote;
  final bool waiter;

  Future<void> _editQty(BuildContext context, WidgetRef ref) async {
    final v = await showDialog<Decimal>(
      context: context,
      builder: (_) => _QtyDialog(line: line),
    );
    if (v != null) ref.read(cartProvider.notifier).setQty(line.key, v);
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final ctrl = ref.read(cartProvider.notifier);
    final issue = quote?.issue;
    final unit = quote?.unitPrice ?? line.price;
    final fnb = ref.watch(cartProvider.select((c) => c.service.isNotEmpty));
    final locked = ref.watch(cartProvider.select((c) => c.locked));
    final approval = ref.watch(cartProvider.select((c) => c.approval));
    final total = quote?.lineTotal ?? (line.price * line.qty);

    return Dismissible(
      key: ValueKey(line.key),
      direction: locked ? DismissDirection.none : DismissDirection.endToStart,
      background: Container(
        alignment: Alignment.centerRight,
        padding: const EdgeInsets.only(right: 20),
        color: pal.dangerSoft,
        child: Icon(Icons.delete_outline, color: pal.dangerText),
      ),
      onDismissed: (_) => ctrl.remove(line.key),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 10),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Expanded(
                  child: Text(
                    line.item.name,
                    style: const TextStyle(
                      fontWeight: FontWeight.w600,
                      fontSize: 13.5,
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                Text(
                  formatMoney(total),
                  style: const TextStyle(fontWeight: FontWeight.w700),
                ),
              ],
            ),
            if (line.options.isNotEmpty)
              Text(
                line.optionText,
                style: TextStyle(fontSize: 12.5, color: pal.textTertiary),
              ),
            if (fnb)
              InkWell(
                onTap: locked ? null : () => editLineNote(context, ref, line),
                child: Padding(
                  padding: const EdgeInsets.symmetric(vertical: 6),
                  child: Row(
                    children: [
                      Icon(Icons.edit_note, size: 18, color: pal.textTertiary),
                      const SizedBox(width: 4),
                      Expanded(
                        child: Text(
                          line.note.isEmpty ? l.lineNote : line.note,
                          style: TextStyle(
                            fontSize: 12.5,
                            fontStyle: FontStyle.italic,
                            color: line.note.isEmpty
                                ? pal.textTertiary
                                : pal.warningText,
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            const SizedBox(height: 6),
            Row(
              children: [
                Flexible(
                  child: Text(
                    '${formatMoney(unit)} / ${line.item.unit}',
                    overflow: TextOverflow.ellipsis,
                    style: TextStyle(fontSize: 12, color: pal.textTertiary),
                  ),
                ),
                if (!waiter) InkWell(
                  borderRadius: BorderRadius.circular(8),
                  onTap: () => showLineAdjustSheet(
                    context,
                    line: line,
                    listPrice: quote?.listPrice ?? line.price,
                  ),
                  child: Padding(
                    padding: const EdgeInsets.all(6),
                    child: Icon(
                      Icons.edit_outlined,
                      size: 17,
                      semanticLabel: l.adjustEditTooltip,
                      color: line.adjusted ? pal.warningText : pal.textTertiary,
                    ),
                  ),
                ),
                const Spacer(),
                _QtyBtn(
                  icon: Icons.remove,
                  onTap: () =>
                      ctrl.setQty(line.key, line.qty - Decimal.one),
                ),
                InkWell(
                  onTap: () => _editQty(context, ref),
                  borderRadius: BorderRadius.circular(8),
                  child: Container(
                    constraints: const BoxConstraints(minWidth: 44),
                    padding: const EdgeInsets.symmetric(
                      horizontal: 8,
                      vertical: 6,
                    ),
                    alignment: Alignment.center,
                    child: Text(
                      formatQty(line.qty),
                      style: const TextStyle(
                        fontWeight: FontWeight.w700,
                        fontSize: 15,
                      ),
                    ),
                  ),
                ),
                _QtyBtn(
                  icon: Icons.add,
                  onTap: () =>
                      ctrl.setQty(line.key, line.qty + Decimal.one),
                ),
              ],
            ),
            if (line.adjusted)
              Padding(
                padding: const EdgeInsets.only(top: 6),
                child: Text(
                  [
                    if (line.overridePrice != null) l.adjustBadgePrice,
                    if (line.discountForServer != null)
                      l.adjustBadgeDiscount(
                        formatMoney(line.discountForServer!),
                      ),
                    if (approval != null) l.adjustApprovedBy(approval.name),
                  ].join(' · '),
                  style: TextStyle(
                    fontSize: 11.5,
                    fontWeight: FontWeight.w600,
                    color: pal.warningText,
                  ),
                ),
              ),
            if (issue == 'STOCK_INSUFFICIENT')
              _Issue(
                text: l.posStockShort(
                  formatQty(quote?.available ?? Decimal.zero),
                ),
                pal: pal,
              )
            else if (issue == 'BELOW_COST')
              _Issue(text: l.posBelowCost, pal: pal)
            else if (issue == 'SOLD_OUT')
              _Issue(text: l.fnbSoldOut, pal: pal),
          ],
        ),
      ),
    );
  }
}

class _QtyBtn extends StatelessWidget {
  const _QtyBtn({required this.icon, required this.onTap});

  final IconData icon;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Material(
    color: context.pal.sunken,
    shape: CircleBorder(side: BorderSide(color: context.pal.border)),
    child: InkWell(
      customBorder: const CircleBorder(),
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.all(7),
        child: Icon(icon, size: 18),
      ),
    ),
  );
}

class _Issue extends StatelessWidget {
  const _Issue({required this.text, required this.pal});

  final String text;
  final AppPalette pal;

  @override
  Widget build(BuildContext context) => Container(
    margin: const EdgeInsets.only(top: 6),
    padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
    decoration: BoxDecoration(
      color: pal.dangerSoft,
      borderRadius: BorderRadius.circular(8),
    ),
    child: Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(Icons.warning_amber_rounded, size: 14, color: pal.dangerText),
        const SizedBox(width: 4),
        Flexible(
          child: Text(
            text,
            style: TextStyle(fontSize: 11.5, color: pal.dangerText),
          ),
        ),
      ],
    ),
  );
}

/// Dialog ubah qty; controller dimiliki dialog agar dibuang setelah animasi tutup selesai.
class _QtyDialog extends StatefulWidget {
  const _QtyDialog({required this.line});

  final CartLine line;

  @override
  State<_QtyDialog> createState() => _QtyDialogState();
}

class _QtyDialogState extends State<_QtyDialog> {
  late final TextEditingController _c = TextEditingController(
    text: formatQty(widget.line.qty),
  );

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  void _submit() => Navigator.of(context).pop(parseInput(_c.text));

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: Text(widget.line.item.name),
      content: TextField(
        controller: _c,
        autofocus: true,
        keyboardType: const TextInputType.numberWithOptions(decimal: true),
        onSubmitted: (_) => _submit(),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(MaterialLocalizations.of(context).cancelButtonLabel),
        ),
        FilledButton(
          style: FilledButton.styleFrom(minimumSize: const Size(0, 44)),
          onPressed: _submit,
          child: Text(MaterialLocalizations.of(context).okButtonLabel),
        ),
      ],
    );
  }
}

/// Baris aksi di panel samping: rata kiri, tinggi seragam. [filled] untuk aksi utama (latar lembut).
class _PanelAction extends StatelessWidget {
  const _PanelAction({
    required this.icon,
    required this.label,
    required this.onTap,
    this.filled = false,
    this.count = 0,
    this.outline,
  });

  final IconData icon;
  final String label;
  final VoidCallback onTap;
  final bool filled;
  final int count;
  final Color? outline;

  @override
  Widget build(BuildContext context) {
    final pal = context.pal;
    return Material(
      color: filled ? pal.primarySoft : Colors.transparent,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(12),
        side: outline == null
            ? BorderSide.none
            : BorderSide(color: outline!, width: 1.5),
      ),
      child: InkWell(
        borderRadius: BorderRadius.circular(12),
        onTap: onTap,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 48),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
            child: Row(
              children: [
                Icon(icon, size: 20, color: filled ? pal.primary : null),
                const SizedBox(width: 12),
                Expanded(
                  child: Text(
                    label,
                    style: TextStyle(
                      fontWeight: filled ? FontWeight.w700 : FontWeight.w500,
                      color: filled ? pal.primary : null,
                    ),
                  ),
                ),
                if (count > 0) Badge(label: Text('$count')),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
