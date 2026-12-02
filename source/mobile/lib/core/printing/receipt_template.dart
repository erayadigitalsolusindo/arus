import 'receipt_layout.dart';

/// Penafsir template struk bertag — port dari `web/src/lib/pos/receiptTemplate.ts` (sintaks dan penjelasan tag ada di
/// sana; editor ada di web). Satu baris template = satu baris struk; template kosong = desain blok bawaan.
class TemplateCtx {
  const TemplateCtx({
    required this.w,
    required this.rule,
    required this.titleSize,
    required this.vars,
    required this.items,
    required this.payments,
    required this.logo,
    required this.blocks,
  });

  final int w;
  final String rule;
  final int titleSize;
  final Map<String, String> vars;
  final List<Map<String, String>> items;
  final List<Map<String, String>> payments;
  final List<ReceiptLine> Function() logo;

  /// info | items | totals | payments
  final Map<String, List<ReceiptLine> Function()> blocks;
}

final _directive = RegExp(
  r'^\{((?:center|right|bold|big|title|opt|lr)(?: (?:center|right|bold|big|title|opt|lr))*)\}',
);
final _var = RegExp(r'\{([a-z_]+(?:\.[a-z_]+)?)\}');
final _each = RegExp(r'^\{each (items|payments)\}$');
final _block = RegExp(r'^\{@(info|items|totals|payments)\}$');

List<ReceiptLine> renderTemplate(String tpl, TemplateCtx ctx) {
  final out = <ReceiptLine>[];
  final lines = tpl.replaceAll(RegExp(r'\r\n?'), '\n').split('\n');
  if (lines.isNotEmpty && lines.last.isEmpty) lines.removeLast();

  void emit(String line, Map<String, String> vars) {
    final trimmed = line.trim();
    if (trimmed == '{rule}') {
      if (ctx.rule.isNotEmpty) out.add(ReceiptLine(ctx.rule * ctx.w));
      return;
    }
    if (trimmed == '{logo}') {
      out.addAll(ctx.logo());
      return;
    }
    final block = _block.firstMatch(trimmed);
    if (block != null) {
      out.addAll(ctx.blocks[block[1]!]!());
      return;
    }

    final flags = <String>{};
    var rest = line;
    for (
      var m = _directive.firstMatch(rest);
      m != null;
      m = _directive.firstMatch(rest)
    ) {
      flags.addAll(m[1]!.split(' '));
      rest = rest.substring(m[0]!.length);
    }
    var missing = false;
    final text = rest.replaceAllMapped(_var, (m) {
      final key = m[1]!;
      if (!vars.containsKey(key)) return m[0]!;
      if (vars[key]!.isEmpty) missing = true;
      return vars[key]!;
    });
    if (flags.contains('opt') && (missing || text.trim().isEmpty)) return;

    final bold = flags.contains('bold') || flags.contains('title');
    final big = flags.contains('big');
    if (flags.contains('lr')) {
      final cut = text.indexOf('|');
      final l = cut < 0 ? text : text.substring(0, cut);
      final r = cut < 0 ? '' : text.substring(cut + 1);
      out.add(
        ReceiptLine(lr(l.trimRight(), r.trim(), ctx.w), bold: bold, big: big),
      );
      return;
    }
    // Baris yang muat dicetak apa adanya (spasi awal/tengah dipertahankan); hanya yang kepanjangan dipecah per kata.
    for (final l in text.length <= ctx.w ? [text] : wrap(text, ctx.w)) {
      final placed = flags.contains('center')
          ? center(l, ctx.w)
          : flags.contains('right')
          ? l.padLeft(ctx.w)
          : l;
      out.add(
        ReceiptLine(
          placed,
          bold: bold,
          big: big,
          title: flags.contains('title') && ctx.titleSize == 2,
          left: flags.contains('title') && !flags.contains('center'),
        ),
      );
    }
  }

  for (var i = 0; i < lines.length; i++) {
    final each = _each.firstMatch(lines[i].trim());
    if (each == null) {
      emit(lines[i], ctx.vars);
      continue;
    }
    final body = <String>[];
    for (i++; i < lines.length && lines[i].trim() != '{/each}'; i++) {
      body.add(lines[i]);
    }
    for (final row in each[1] == 'items' ? ctx.items : ctx.payments) {
      for (final l in body) {
        emit(l, {...ctx.vars, ...row});
      }
    }
  }
  return out;
}
