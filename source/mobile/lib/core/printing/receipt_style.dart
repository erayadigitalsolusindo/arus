import 'dart:convert';
import 'dart:typed_data';

/// Desain struk per outlet — port dari `web/src/lib/pos/receiptStyle.ts`. Server menyimpan dan memvalidasi
/// (`outlet/receipt_style.go`); di sini hanya bentuk datanya, nilai bawaan, dan pengolah logo 1-bit.
const receiptBlockKeys = <String>[
  'logo',
  'store',
  'info',
  'items',
  'totals',
  'payments',
  'footer',
];

class ReceiptStyle {
  const ReceiptStyle({
    this.blocks = receiptBlockKeys,
    this.titleSize = 2,
    this.totalSize = 2,
    this.rule = 'dash',
    this.itemStyle = 'two',
    this.align = 'center',
    this.logoPct = 60,
  });

  /// Urutan blok yang dicetak; blok yang tidak ada = disembunyikan.
  final List<String> blocks;
  final int titleSize;
  final int totalSize;

  /// dash | equal | dot | none
  final String rule;

  /// two | one
  final String itemStyle;

  /// center | left (blok toko)
  final String align;

  /// Lebar logo, persen lebar kertas (20..100).
  final int logoPct;

  String get ruleChar => switch (rule) {
    'equal' => '=',
    'dot' => '.',
    'none' => '',
    _ => '-',
  };

  /// Gaya dari server (bisa `{}`/rusak) → gaya lengkap; nilai tak dikenal jatuh ke bawaan.
  factory ReceiptStyle.fromJson(Object? raw) {
    final r = raw is Map ? raw : const {};
    T pick<T>(Object? v, List<T> ok, T fallback) =>
        ok.contains(v) ? v as T : fallback;
    final blocks = r['blocks'] is List
        ? <String>{
            for (final b in r['blocks'] as List)
              if (receiptBlockKeys.contains(b)) b as String,
          }.toList()
        : receiptBlockKeys;
    final pct = r['logo_pct'];
    return ReceiptStyle(
      blocks: blocks,
      titleSize: pick(r['title_size'], const [1, 2], 2),
      totalSize: pick(r['total_size'], const [1, 2], 2),
      rule: pick(r['rule'], const ['dash', 'equal', 'dot', 'none'], 'dash'),
      itemStyle: pick(r['item_style'], const ['two', 'one'], 'two'),
      align: pick(r['align'], const ['center', 'left'], 'center'),
      logoPct: pct is num && pct >= 20 && pct <= 100 ? pct.round() : 60,
    );
  }
}

/// Logo 1-bit: [bits] = baris demi baris, tiap baris dibulatkan ke 8 titik ([w] kelipatan 8), bit 1 = hitam, MSB dulu.
class Logo {
  const Logo(this.w, this.h, this.bits);

  final int w;
  final int h;
  final Uint8List bits;

  static const maxW = 576;
  static const maxH = 300;
  static final _re = RegExp(r'^(\d{1,3})x(\d{1,3}):([A-Za-z0-9+/]+={0,2})$');

  /// "LEBARxTINGGI:base64" → Logo; null bila kosong/rusak.
  static Logo? parse(String s) {
    final m = _re.firstMatch(s);
    if (m == null) return null;
    final w = int.parse(m[1]!);
    final h = int.parse(m[2]!);
    try {
      final bits = base64Decode(m[3]!);
      final ok =
          w >= 8 &&
          w <= maxW &&
          w % 8 == 0 &&
          h >= 1 &&
          h <= maxH &&
          bits.length == (w ~/ 8) * h;
      return ok ? Logo(w, h, bits) : null;
    } catch (_) {
      return null;
    }
  }

  bool _black(int x, int y) =>
      ((bits[y * (w ~/ 8) + (x >> 3)] >> (7 - (x & 7))) & 1) == 1;

  /// Skala ke lebar [nw] (kelipatan 8) dengan rata-rata area lalu ambang 50%.
  Logo scaled(int nw) {
    nw = (nw / 8).round().clamp(1, 1000) * 8;
    if (nw == w) return this;
    final nh = ((h * nw) / w).round().clamp(1, 100000);
    final out = Uint8List((nw ~/ 8) * nh);
    final k = w / nw;
    for (var y = 0; y < nh; y++) {
      final y0 = (y * k).floor();
      final y1 = ((y + 1) * k).ceil().clamp(y0 + 1, h);
      for (var x = 0; x < nw; x++) {
        final x0 = (x * k).floor();
        final x1 = ((x + 1) * k).ceil().clamp(x0 + 1, w);
        var dark = 0;
        for (var yy = y0; yy < y1; yy++) {
          for (var xx = x0; xx < x1; xx++) {
            if (_black(xx, yy)) dark++;
          }
        }
        if (dark * 2 >= (y1 - y0) * (x1 - x0)) {
          out[y * (nw ~/ 8) + (x >> 3)] |= 0x80 >> (x & 7);
        }
      }
    }
    return Logo(nw, nh, out);
  }

  /// Titik cetak efektif: kertas 58 mm = 384, 80 mm = 576.
  Logo forPaper(int paperMm, int pct) =>
      scaled((paperMm == 80 ? 576 : 384) * pct ~/ 100);
}
