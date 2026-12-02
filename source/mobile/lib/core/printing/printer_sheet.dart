import 'package:flutter/material.dart';

import '../pay_voice.dart';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:print_bluetooth_thermal/print_bluetooth_thermal.dart';

import '../../l10n/gen/app_localizations.dart';
import '../theme/app_theme.dart';
import 'printer_service.dart';
import 'receipt_layout.dart';

/// Pengaturan printer Bluetooth (per perangkat): pilih printer yang sudah dipasangkan, lebar kertas, potong, cetak otomatis.
Future<void> showPrinterSheet(BuildContext context) =>
    showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (_) => const _PrinterSheet(),
    );

class _PrinterSheet extends ConsumerStatefulWidget {
  const _PrinterSheet();

  @override
  ConsumerState<_PrinterSheet> createState() => _PrinterSheetState();
}

class _PrinterSheetState extends ConsumerState<_PrinterSheet> {
  List<BluetoothInfo>? _paired;
  Object? _error;
  // Nama tampilan buatan kasir (kunci: MAC); nama Bluetooth dari Android tidak ikut berubah saat printer di-rename.
  final Map<String, String> _alias = {};
  bool _loading = false;
  bool _testing = false;
  String? _testMsg;
  bool _testOk = false;

  @override
  void initState() {
    super.initState();
    _loadPaired();
  }

  Future<void> _loadPaired() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final list = await ref.read(receiptPrinterProvider).paired();
      final p = await SharedPreferences.getInstance();
      for (final d in list) {
        final a = p.getString('print.alias.${d.macAdress}');
        if (a != null && a.isNotEmpty) _alias[d.macAdress] = a;
      }
      if (mounted) setState(() => _paired = list);
    } catch (e) {
      if (mounted) setState(() => _error = e);
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _rename(BluetoothInfo d, PrinterSettings s) async {
    final l = AppLocalizations.of(context);
    final c = TextEditingController(text: _alias[d.macAdress] ?? d.name);
    final v = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(l.printerRename),
        content: TextField(controller: c, autofocus: true, maxLength: 30),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx),
            child: Text(l.posClearCartNo),
          ),
          TextButton(
            onPressed: () => Navigator.pop(ctx, c.text.trim()),
            child: Text(l.save),
          ),
        ],
      ),
    );
    if (v == null) return;
    final name = v.isEmpty ? d.name : v; // kosong = kembali ke nama asli
    final p = await SharedPreferences.getInstance();
    if (v.isEmpty) {
      _alias.remove(d.macAdress);
      await p.remove('print.alias.${d.macAdress}');
    } else {
      _alias[d.macAdress] = v;
      await p.setString('print.alias.${d.macAdress}', v);
    }
    if (s.address == d.macAdress) await _update(s.copyWith(name: name));
    if (mounted) setState(() {});
  }

  Future<void> _update(PrinterSettings s) =>
      ref.read(printerSettingsProvider.notifier).save(s);

  Future<void> _test(PrinterSettings s) async {
    final l = AppLocalizations.of(context);
    setState(() {
      _testing = true;
      _testMsg = null;
    });
    try {
      await ref.read(receiptPrinterProvider).printTest(l, settings: s);
      if (mounted) {
        setState(() {
          _testOk = true;
          _testMsg = l.printerTestSent;
        });
      }
    } catch (e) {
      if (mounted) {
        setState(() {
          _testOk = false;
          _testMsg = printErrorMessage(l, e);
        });
      }
    } finally {
      if (mounted) setState(() => _testing = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final s =
        ref.watch(printerSettingsProvider).value ?? const PrinterSettings();
    final paired = _paired;

    return SafeArea(
      child: SingleChildScrollView(
        padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            Row(
              children: [
                Expanded(
                  child: Text(
                    l.printerTitle,
                    style: const TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w800,
                    ),
                  ),
                ),
                IconButton(
                  tooltip: l.printerRefresh,
                  onPressed: _loading ? null : _loadPaired,
                  icon: const Icon(Icons.refresh),
                ),
              ],
            ),
            Text(
              l.printerHint,
              style: TextStyle(color: pal.textTertiary, fontSize: 12.5),
            ),
            const SizedBox(height: 12),
            if (_loading)
              const Padding(
                padding: EdgeInsets.all(16),
                child: Center(child: CircularProgressIndicator()),
              )
            else if (_error != null)
              Text(
                printErrorMessage(l, _error!),
                style: TextStyle(color: pal.danger),
              )
            else if (paired != null && paired.isEmpty)
              Text(l.printerNonePaired, style: TextStyle(color: pal.danger))
            else if (paired != null)
              RadioGroup<String>(
                groupValue: s.address,
                onChanged: (mac) {
                  if (mac == null) return;
                  final d = paired.firstWhere((p) => p.macAdress == mac);
                  _update(
                    s.copyWith(
                      address: d.macAdress,
                      name: _alias[d.macAdress] ?? d.name,
                    ),
                  );
                },
                child: Column(
                  children: [
                    for (final d in paired)
                      RadioListTile<String>(
                        contentPadding: EdgeInsets.zero,
                        dense: true,
                        value: d.macAdress,
                        title: Text(_alias[d.macAdress] ?? d.name),
                        subtitle: Text(d.macAdress),
                        secondary: IconButton(
                          tooltip: l.printerRename,
                          icon: const Icon(Icons.edit, size: 18),
                          onPressed: () => _rename(d, s),
                        ),
                      ),
                  ],
                ),
              ),
            if (s.hasPrinter && (paired == null || _error != null))
              ListTile(
                contentPadding: EdgeInsets.zero,
                leading: const Icon(Icons.print),
                title: Text(s.name.isEmpty ? s.address : s.name),
                subtitle: Text(s.address),
              ),
            const Divider(height: 24),
            Text(
              l.printerPaper,
              style: const TextStyle(fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 8),
            SegmentedButton<Paper>(
              segments: [
                ButtonSegment(value: Paper.mm58, label: Text(l.printerPaper58)),
                ButtonSegment(value: Paper.mm80, label: Text(l.printerPaper80)),
              ],
              selected: {s.paper},
              onSelectionChanged: (v) => _update(s.copyWith(paper: v.first)),
            ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(l.printerCut),
              value: s.cut,
              onChanged: (v) => _update(s.copyWith(cut: v)),
            ),
            SwitchListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(l.printerAuto),
              value: s.auto,
              onChanged: (v) => _update(s.copyWith(auto: v)),
            ),
            const SizedBox(height: 8),
            Text(l.voiceKinds),
            const _VoiceKinds(),
            const SizedBox(height: 8),
            FilledButton.icon(
              onPressed: s.hasPrinter && !_testing ? () => _test(s) : null,
              icon: _testing
                  ? const SizedBox(
                      width: 16,
                      height: 16,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.print_outlined),
              label: Text(l.printerTest),
            ),
            if (_testMsg != null)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(
                  _testMsg!,
                  style: TextStyle(color: _testOk ? pal.success : pal.danger),
                ),
              ),
          ],
        ),
      ),
    );
  }
}

/// Tombol "Cetak struk" / "Cetak ulang" untuk satu nota. Belum ada printer → membuka pengaturan printer lebih dulu.
class PrintReceiptButton extends ConsumerStatefulWidget {
  const PrintReceiptButton({
    super.key,
    required this.saleId,
    this.reprint = false,
  });

  final String saleId;
  final bool reprint;

  @override
  ConsumerState<PrintReceiptButton> createState() => _PrintReceiptButtonState();
}

class _PrintReceiptButtonState extends ConsumerState<PrintReceiptButton> {
  bool _busy = false;
  String? _error;

  Future<void> _print() async {
    final l = AppLocalizations.of(context);
    var s = await ref.read(printerSettingsProvider.future);
    if (!s.hasPrinter) {
      if (!mounted) return;
      await showPrinterSheet(context);
      s = await ref.read(printerSettingsProvider.future);
      if (!s.hasPrinter) return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref
          .read(receiptPrinterProvider)
          .printSale(widget.saleId, l, reprint: widget.reprint);
    } catch (e) {
      if (mounted) setState(() => _error = printErrorMessage(l, e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Builder(
          builder: (_) {
            final icon = _busy
                ? const SizedBox(
                    width: 16,
                    height: 16,
                    child: CircularProgressIndicator(strokeWidth: 2),
                  )
                : const Icon(Icons.print_outlined);
            final label = Text(
              _busy
                  ? l.printPrinting
                  : (widget.reprint ? l.saleBtnPrint : l.printReceipt),
            );
            final onPressed = _busy ? null : _print;
            // Cetak ulang: garis tepi biru (bukan blok) agar tidak samar di daftar nota.
            return widget.reprint
                ? OutlinedButton.icon(
                    style: OutlinedButton.styleFrom(
                      foregroundColor: context.pal.primary,
                      side: BorderSide(color: context.pal.primary, width: 1.5),
                    ),
                    onPressed: onPressed,
                    icon: icon,
                    label: label,
                  )
                : OutlinedButton.icon(
                    onPressed: onPressed,
                    icon: icon,
                    label: label,
                  );
          },
        ),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(top: 6),
            child: Text(
              _error!,
              textAlign: TextAlign.center,
              style: TextStyle(color: context.pal.danger, fontSize: 12.5),
            ),
          ),
      ],
    );
  }
}

const _kindLabel = {
  'cash': 'Tunai',
  'transfer': 'Transfer',
  'debit': 'Debit / QRIS',
  'credit_card': 'Kartu kredit',
  'ewallet': 'E-money',
};

/// Pilih metode bayar yang nominalnya diucapkan (per perangkat).
class _VoiceKinds extends StatefulWidget {
  const _VoiceKinds();
  @override
  State<_VoiceKinds> createState() => _VoiceKindsState();
}

class _VoiceKindsState extends State<_VoiceKinds> {
  Set<String>? _on;
  @override
  void initState() {
    super.initState();
    loadVoiceKinds().then((v) {
      if (mounted) setState(() => _on = v);
    });
  }

  @override
  Widget build(BuildContext context) {
    final on = _on;
    if (on == null) return const SizedBox.shrink();
    return Wrap(
      spacing: 8,
      children: [
        for (final k in voiceKinds)
          FilterChip(
            label: Text(_kindLabel[k]!),
            selected: on.contains(k),
            onSelected: (v) {
              final next = {...on};
              v ? next.add(k) : next.remove(k);
              setState(() => _on = next);
              saveVoiceKinds(next);
            },
          ),
      ],
    );
  }
}
