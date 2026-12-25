import 'package:decimal/decimal.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/money/money.dart';
import '../../core/session/session_controller.dart';
import 'pos_repository.dart';

/// Satu pilihan menu (varian/tambahan). [price] = selisih harga; hanya tampilan, server memakai harga master.
class OptionChoice {
  const OptionChoice({
    required this.id,
    required this.name,
    required this.price,
  });

  final String id;
  final String name;
  final Decimal price;

  factory OptionChoice.fromJson(Map<String, dynamic> j) => OptionChoice(
    id: '${j['id']}',
    name: '${j['name'] ?? ''}',
    price: dec(j['price']),
  );

  Map<String, dynamic> toJson() => {
    'id': id,
    'name': name,
    'price': price.toString(),
  };
}

/// Kelompok pilihan: [min] > 0 = wajib dipilih; [max] == 1 = pilih satu.
class OptionGroup {
  const OptionGroup({
    required this.id,
    required this.name,
    required this.min,
    required this.max,
    required this.choices,
  });

  final String id;
  final String name;
  final int min;
  final int max;
  final List<OptionChoice> choices;

  factory OptionGroup.fromJson(Map<String, dynamic> j) => OptionGroup(
    id: '${j['id']}',
    name: '${j['name'] ?? ''}',
    min: (j['min_select'] as num?)?.toInt() ?? 0,
    max: (j['max_select'] as num?)?.toInt() ?? 1,
    choices: [
      for (final c in j['choices'] as List? ?? const [])
        OptionChoice.fromJson((c as Map).cast<String, dynamic>()),
    ],
  );
}

/// Mode Restoran outlet aktif. [off] = outlet ritel: layar kasir sama seperti sebelumnya.
class FnbInfo {
  const FnbInfo({
    this.enabled = false,
    this.chargesDineIn = false,
    this.chargesTakeaway = false,
    this.groups = const {},
    this.items = const {},
  });

  static const off = FnbInfo();

  final bool enabled;

  /// Outlet mengenakan biaya layanan untuk jenis pesanan itu (angkanya selalu dari server).
  final bool chargesDineIn;
  final bool chargesTakeaway;

  final Map<String, OptionGroup> groups;

  /// id barang → id kelompok pilihannya, urut tampil.
  final Map<String, List<String>> items;

  bool charges(String service) =>
      service == 'dine_in' ? chargesDineIn : chargesTakeaway;

  List<OptionGroup> optionsFor(String itemId) => [
    for (final g in items[itemId] ?? const <String>[]) ?groups[g],
  ];

  /// [outlet] = satu baris `GET /outlets/accessible`; [menu] = `GET /option-groups/menu`.
  factory FnbInfo.fromJson(Map outlet, Map? menu) {
    if (outlet['fnb_enabled'] != true) return off;
    final charged = dec(outlet['service_pct']) > Decimal.zero;
    return FnbInfo(
      enabled: true,
      chargesDineIn: charged,
      chargesTakeaway: charged && outlet['service_takeaway'] == true,
      groups: {
        for (final g in menu?['groups'] as List? ?? const [])
          '${(g as Map)['id']}': OptionGroup.fromJson(
            g.cast<String, dynamic>(),
          ),
      },
      items: {
        for (final e in ((menu?['items'] as Map?) ?? const {}).entries)
          '${e.key}': [for (final id in e.value as List) '$id'],
      },
    );
  }
}

/// Dimuat ulang saat cabang berganti; `ref.invalidate` untuk menyegarkan daftar pilihan.
final fnbProvider = FutureProvider<FnbInfo>((ref) async {
  final outlet = ref.watch(
    sessionProvider.select(
      (s) => s is SessionSignedIn ? s.profile.outlet.id : null,
    ),
  );
  if (outlet == null) return FnbInfo.off;
  return ref.read(posRepositoryProvider).fnbInfo(outlet);
});
