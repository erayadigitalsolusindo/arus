import 'package:decimal/decimal.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/money/money.dart';
import '../../core/theme/app_theme.dart';
import '../../l10n/gen/app_localizations.dart';
import 'fnb.dart';
import 'pos_controller.dart';
import 'pos_models.dart';
import 'qty_sheet.dart';

/// Satu-satunya jalan barang masuk keranjang dari layar: menu dengan varian/tambahan menanyakan pilihannya dulu (server
/// menolak pilihan wajib yang kosong). [askQty] = tanyakan jumlah juga. false = dibatalkan.
Future<bool> addToCart(
  BuildContext context,
  WidgetRef ref,
  PosItem item, {
  bool askQty = false,
}) async {
  final groups = ref.read(fnbProvider).value?.optionsFor(item.id) ?? const [];
  final cart = ref.read(cartProvider.notifier);
  if (groups.isNotEmpty) {
    final r = await showModalBottomSheet<_Picked>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      showDragHandle: true,
      builder: (_) => _OptionSheet(item: item, groups: groups),
    );
    if (r == null) return false;
    cart.add(item, qty: r.qty, options: r.options);
    return true;
  }
  final qty = askQty ? await showQtyDialog(context, item) : Decimal.one;
  if (qty == null) return false;
  cart.add(item, qty: qty);
  return true;
}

typedef _Picked = ({List<OptionChoice> options, Decimal qty});

class _OptionSheet extends StatefulWidget {
  const _OptionSheet({required this.item, required this.groups});

  final PosItem item;
  final List<OptionGroup> groups;

  @override
  State<_OptionSheet> createState() => _OptionSheetState();
}

class _OptionSheetState extends State<_OptionSheet> {
  final _picked = <String>{};
  Decimal _qty = Decimal.one;

  int _count(OptionGroup g) =>
      g.choices.where((c) => _picked.contains(c.id)).length;

  bool get _ready => widget.groups.every((g) => _count(g) >= g.min);

  List<OptionChoice> get _options => [
    for (final g in widget.groups)
      for (final c in g.choices)
        if (_picked.contains(c.id)) c,
  ];

  void _toggle(OptionGroup g, OptionChoice c) {
    HapticFeedback.selectionClick();
    setState(() {
      if (_picked.remove(c.id)) return;
      if (g.max == 1) _picked.removeAll(g.choices.map((x) => x.id));
      if (_count(g) < g.max) _picked.add(c.id);
    });
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final options = _options;
    final price = CartLine(
      item: widget.item,
      qty: _qty,
      options: options,
    ).price;
    return ConstrainedBox(
      constraints: BoxConstraints(
        maxHeight: MediaQuery.sizeOf(context).height * 0.85,
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
            child: Text(
              widget.item.name,
              style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w800),
            ),
          ),
          Flexible(
            child: ListView(
              shrinkWrap: true,
              padding: const EdgeInsets.symmetric(horizontal: 12),
              children: [
                for (final g in widget.groups) ...[
                  Padding(
                    padding: const EdgeInsets.fromLTRB(8, 10, 8, 2),
                    child: Row(
                      children: [
                        Expanded(
                          child: Text(
                            g.name,
                            style: const TextStyle(fontWeight: FontWeight.w700),
                          ),
                        ),
                        Text(
                          g.min > 0
                              ? l.optionRequired(g.min)
                              : l.optionOptional(g.max),
                          style: TextStyle(
                            fontSize: 12,
                            fontWeight: FontWeight.w600,
                            color: g.min > _count(g)
                                ? pal.dangerText
                                : pal.textTertiary,
                          ),
                        ),
                      ],
                    ),
                  ),
                  if (g.choices.isEmpty)
                    Padding(
                      padding: const EdgeInsets.all(8),
                      child: Text(
                        l.optionSoldOut,
                        style: TextStyle(color: pal.dangerText),
                      ),
                    ),
                  for (final c in g.choices)
                    CheckboxListTile(
                      dense: true,
                      controlAffinity: ListTileControlAffinity.leading,
                      checkboxShape: g.max == 1 ? const CircleBorder() : null,
                      value: _picked.contains(c.id),
                      enabled:
                          _picked.contains(c.id) ||
                          g.max == 1 ||
                          _count(g) < g.max,
                      onChanged: (_) => _toggle(g, c),
                      title: Text(c.name),
                      secondary: c.price == Decimal.zero
                          ? null
                          : Text(
                              '${c.price > Decimal.zero ? '+' : ''}${formatMoney(c.price)}',
                            ),
                    ),
                ],
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 10, 16, 16),
            child: Row(
              children: [
                IconButton.filledTonal(
                  tooltip: '−1',
                  icon: const Icon(Icons.remove),
                  onPressed: _qty > Decimal.one
                      ? () => setState(() => _qty -= Decimal.one)
                      : null,
                ),
                SizedBox(
                  width: 44,
                  child: Text(
                    formatQty(_qty),
                    textAlign: TextAlign.center,
                    style: const TextStyle(
                      fontSize: 18,
                      fontWeight: FontWeight.w800,
                    ),
                  ),
                ),
                IconButton.filledTonal(
                  tooltip: '+1',
                  icon: const Icon(Icons.add),
                  onPressed: () => setState(() => _qty += Decimal.one),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: FilledButton(
                    onPressed: _ready
                        ? () =>
                              Navigator.of(context)
                                  .pop<_Picked>((options: options, qty: _qty))
                        : null,
                    child: Text(
                      '${l.posQtyAdd} · ${formatMoney(price * _qty)}',
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}

/// Catatan dapur untuk satu baris keranjang.
Future<void> editLineNote(
  BuildContext context,
  WidgetRef ref,
  CartLine line,
) async {
  final note = await showDialog<String>(
    context: context,
    builder: (_) => _NoteDialog(initial: line.note),
  );
  if (note != null) ref.read(cartProvider.notifier).setLineNote(line.key, note);
}

class _NoteDialog extends StatefulWidget {
  const _NoteDialog({required this.initial});

  final String initial;

  @override
  State<_NoteDialog> createState() => _NoteDialogState();
}

class _NoteDialogState extends State<_NoteDialog> {
  late final _c = TextEditingController(text: widget.initial);

  @override
  void dispose() {
    _c.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    return AlertDialog(
      title: Text(l.lineNote),
      content: TextField(
        controller: _c,
        autofocus: true,
        maxLength: CartLine.maxNote,
        decoration: InputDecoration(hintText: l.lineNoteHint),
        onSubmitted: (v) => Navigator.of(context).pop(v),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(),
          child: Text(l.commonCancel),
        ),
        FilledButton(
          style: FilledButton.styleFrom(minimumSize: const Size(0, 44)),
          onPressed: () => Navigator.of(context).pop(_c.text),
          child: Text(l.commonSave),
        ),
      ],
    );
  }
}
