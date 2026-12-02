import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';

import '../../core/money/money.dart';
import '../../core/theme/app_theme.dart';
import '../../l10n/gen/app_localizations.dart';
import 'pending_controller.dart';
import 'pos_controller.dart';

/// Tunda keranjang sekarang dengan keterangan (usulan: nama member). Mengembalikan true bila berhasil ditunda.
Future<bool> showHoldDialog(BuildContext context, WidgetRef ref) async {
  final l = AppLocalizations.of(context);
  final cart = ref.read(cartProvider);
  final pending = ref.read(pendingProvider.notifier);
  if (cart.isEmpty) return false;
  if (pending.isFull) {
    ScaffoldMessenger.of(context)
        .showSnackBar(SnackBar(content: Text(l.pendingFull(maxPending))));
    return false;
  }
  final text = await showDialog<String>(
    context: context,
    builder: (_) => _HoldDialog(initial: cart.member?.name ?? ''),
  );
  if (text == null || !context.mounted) return false;
  final no = pending.hold(text);
  if (no == null) return false;
  ScaffoldMessenger.of(context)
      .showSnackBar(SnackBar(content: Text(l.pendingSaved(no))));
  return true;
}

class _HoldDialog extends StatefulWidget {
  const _HoldDialog({required this.initial});

  final String initial;

  @override
  State<_HoldDialog> createState() => _HoldDialogState();
}

class _HoldDialogState extends State<_HoldDialog> {
  late final TextEditingController _label = TextEditingController(
    text: widget.initial,
  );

  @override
  void dispose() {
    _label.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    return AlertDialog(
      title: Text(l.pendingHoldTitle),
      content: TextField(
        controller: _label,
        autofocus: true,
        maxLength: maxPendingLabel,
        textInputAction: TextInputAction.done,
        onSubmitted: (_) => Navigator.of(context).pop(_label.text),
        decoration: InputDecoration(
          labelText: l.pendingLabel,
          hintText: l.pendingLabelHint,
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(MaterialLocalizations.of(context).cancelButtonLabel),
        ),
        FilledButton(
          style: FilledButton.styleFrom(minimumSize: const Size(0, 44)),
          onPressed: () => Navigator.of(context).pop(_label.text),
          child: Text(l.pendingHold),
        ),
      ],
    );
  }
}

/// Daftar nota pending kasir + cabang ini. Mengembalikan true bila sebuah nota dibuka ke keranjang.
Future<bool> showPendingSheet(BuildContext context) async {
  final r = await Navigator.of(context).push<bool>(
    MaterialPageRoute(builder: (_) => const _PendingSheet()),
  );
  return r == true;
}

class _PendingSheet extends ConsumerStatefulWidget {
  const _PendingSheet();

  @override
  ConsumerState<_PendingSheet> createState() => _PendingSheetState();
}

class _PendingSheetState extends ConsumerState<_PendingSheet> {
  final Set<String> _checking = {};
  Timer? _tick;

  @override
  void initState() {
    super.initState();
    // Hitung mundur batas tunggu bayar QRISGate.
    _tick = Timer.periodic(const Duration(seconds: 1), (_) {
      if (mounted) setState(() {});
    });
  }

  @override
  void dispose() {
    _tick?.cancel();
    super.dispose();
  }

  Future<void> _check(PendingNote n) async {
    final l = AppLocalizations.of(context);
    final m = ScaffoldMessenger.of(context);
    setState(() => _checking.add(n.id));
    final r = await ref.read(pendingProvider.notifier).checkEra(n);
    if (!mounted) return;
    setState(() => _checking.remove(n.id));
    final label = n.label.isEmpty ? l.pendingNo(n.no) : n.label;
    if (r == EraCheck.failed) {
      m.showSnackBar(SnackBar(content: Text(l.pendingEraCheckFailed)));
    } else if (r == EraCheck.notYet) {
      m.showSnackBar(SnackBar(content: Text(l.pendingEraNotYet(label))));
    }
  }

  String _left(PendingNote n) {
    final s = n.eraDeadline.difference(DateTime.now()).inSeconds;
    final v = s < 0 ? 0 : s;
    return '${v ~/ 60}:${(v % 60).toString().padLeft(2, '0')}';
  }

  Widget _eraLine(AppLocalizations l, AppPalette pal, PendingNote n) {
    final e = n.era!;
    final paid = e.isPaid;
    final dead = e.isFinal && !paid;
    final over = !e.isFinal && DateTime.now().isAfter(n.eraDeadline);
    final color = paid
        ? pal.success
        : dead
        ? pal.danger
        : pal.warningText;
    final text = paid
        ? l.pendingEraPaid
        : dead
        ? l.pendingEraDead
        : '${l.pendingEraWaiting(formatMoney(e.payAmount ?? e.amount))} · ${over ? l.pendingEraOver : l.pendingEraLeft(_left(n))}';
    return Padding(
      padding: const EdgeInsets.only(top: 2),
      child: Text(
        text,
        style: TextStyle(
          color: color,
          fontWeight: FontWeight.w600,
          fontSize: 12,
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final list = ref.watch(pendingProvider);
    return Scaffold(
      appBar: AppBar(title: Text(l.pendingTitle(list.length, maxPending))),
      body: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
            child: Text(
              l.pendingHint,
              style: TextStyle(color: pal.textTertiary, fontSize: 12.5),
            ),
          ),
          if (list.any((n) => n.era != null))
            Container(
              margin: const EdgeInsets.fromLTRB(20, 0, 20, 8),
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                border: Border.all(color: pal.warningText),
                borderRadius: BorderRadius.circular(10),
              ),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Icon(Icons.schedule, size: 16, color: pal.warningText),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      l.pendingEraLimit,
                      style: TextStyle(color: pal.textTertiary, fontSize: 12),
                    ),
                  ),
                ],
              ),
            ),
          Expanded(
            child: list.isEmpty
                ? Center(
                    child: Text(
                      l.pendingEmpty,
                      style: TextStyle(color: pal.textTertiary),
                    ),
                  )
                : ListView.separated(
                    itemCount: list.length,
                    separatorBuilder: (_, _) =>
                        Divider(height: 1, color: pal.border),
                    itemBuilder: (_, i) {
                      final n = list[i];
                      return InkWell(
                        onTap: () {
                          final swapped = ref
                              .read(pendingProvider.notifier)
                              .open(n);
                          ScaffoldMessenger.of(context).showSnackBar(
                            SnackBar(
                              content: Text(
                                swapped == null
                                    ? l.pendingOpened(n.no)
                                    : l.pendingOpenedSwapped(n.no, swapped),
                              ),
                            ),
                          );
                          Navigator.of(context).pop(true);
                        },
                        child: Padding(
                          padding: const EdgeInsets.fromLTRB(16, 4, 4, 8),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              // Satu baris lurus: nama, total, refresh, hapus.
                              Row(
                                children: [
                                  Expanded(
                                    child: Text(
                                      n.label.isEmpty
                                          ? l.pendingNo(n.no)
                                          : '${l.pendingNo(n.no)} · ${n.label}',
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      style: const TextStyle(
                                        fontWeight: FontWeight.w600,
                                      ),
                                    ),
                                  ),
                                  if (n.total != null)
                                    Text(
                                      formatMoney(n.total!),
                                      style: const TextStyle(
                                        fontWeight: FontWeight.w700,
                                      ),
                                    ),
                                  if (n.era != null && !n.era!.isFinal)
                                    IconButton(
                                      tooltip: l.pendingEraCheck,
                                      icon: _checking.contains(n.id)
                                          ? const SizedBox(
                                              width: 18,
                                              height: 18,
                                              child: CircularProgressIndicator(
                                                strokeWidth: 2,
                                              ),
                                            )
                                          : const Icon(Icons.refresh),
                                      onPressed: _checking.contains(n.id)
                                          ? null
                                          : () => _check(n),
                                    ),
                                  IconButton(
                                    tooltip: l.pendingDelete,
                                    icon: Icon(
                                      Icons.delete_outline,
                                      color: pal.danger,
                                    ),
                                    onPressed: () =>
                                        _confirmDelete(context, ref, n),
                                  ),
                                ],
                              ),
                              Padding(
                                padding: const EdgeInsets.only(right: 12),
                                child: Text(
                                  [
                                    l.pendingLines(n.lineCount),
                                    n.cart.member?.name ?? l.memberGeneral,
                                    DateFormat('d MMM HH:mm').format(n.at),
                                  ].join(' · '),
                                  maxLines: 1,
                                  overflow: TextOverflow.ellipsis,
                                  style: TextStyle(color: pal.textTertiary),
                                ),
                              ),
                              if (n.era != null) _eraLine(l, pal, n),
                            ],
                          ),
                        ),
                      );
                    },
                  ),
          ),
        ],
      ),
    );
  }

  Future<void> _confirmDelete(
    BuildContext context,
    WidgetRef ref,
    PendingNote n,
  ) async {
    final l = AppLocalizations.of(context);
    final liveEra =
        n.era != null &&
        n.era!.status != 'failed' &&
        n.era!.status != 'cancelled';
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        content: Text(
          liveEra ? l.pendingEraDeleteAsk(n.no) : l.pendingDeleteAsk(n.no),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(ctx).pop(false),
            child: Text(MaterialLocalizations.of(ctx).cancelButtonLabel),
          ),
          FilledButton(
            style: FilledButton.styleFrom(minimumSize: const Size(0, 44)),
            onPressed: () => Navigator.of(ctx).pop(true),
            child: Text(l.pendingDelete),
          ),
        ],
      ),
    );
    if (ok == true) ref.read(pendingProvider.notifier).delete(n);
  }
}
