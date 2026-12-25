import 'package:decimal/decimal.dart';

import '../../core/money/money.dart';
import 'fnb.dart';

/// Barang di hasil pencarian kasir (`GET /items/search`). Harga = harga efektif outlet aktif.
class PosItem {
  const PosItem({
    required this.id,
    required this.sku,
    required this.barcode,
    required this.name,
    required this.unit,
    required this.price,
    required this.stockDisplay,
    required this.isGoods,
    this.origin = '',
    this.mainImageId,
    this.allowNegativeStock = false,
  });

  final String id;
  final String sku;
  final String barcode;
  final String name;
  final String unit;
  final Decimal price;
  final Decimal stockDisplay;
  final bool isGoods;
  final String origin;
  final String? mainImageId;

  /// Stok boleh minus: di Mode Penjualan sisa stok tidak ditampilkan di kasir.
  final bool allowNegativeStock;

  factory PosItem.fromJson(Map<String, dynamic> j) => PosItem(
    id: '${j['id']}',
    sku: '${j['sku'] ?? ''}',
    barcode: '${j['barcode'] ?? ''}',
    name: '${j['name'] ?? ''}',
    unit: '${j['unit'] ?? ''}',
    price: dec(j['price']),
    stockDisplay: dec((j['stock'] as Map?)?['display']),
    isGoods: j['kind'] != 'service',
    origin: '${j['origin'] ?? ''}',
    mainImageId: j['main_image_id'] as String?,
    allowNegativeStock: j['allow_negative_stock'] == true,
  );
}

/// Bentuk simpan lokal (keranjang yang belum jadi transaksi). Harga di sini hanya tampilan; total tetap dari server.
extension PosItemJson on PosItem {
  Map<String, dynamic> toJson() => {
    'id': id,
    'sku': sku,
    'barcode': barcode,
    'name': name,
    'unit': unit,
    'price': price.toString(),
    'stock': {'display': stockDisplay.toString()},
    'kind': isGoods ? 'goods' : 'service',
    'origin': origin,
    'main_image_id': mainImageId,
    'allow_negative_stock': allowNegativeStock,
  };
}

/// Member hasil pencarian (`GET /members/lookup`). Saldo poin/deposit yang dipakai hitung selalu dari quote server;
/// angka di sini hanya untuk daftar pilihan dan aturan nilai poin.
class MemberInfo {
  const MemberInfo({
    required this.id,
    required this.code,
    required this.name,
    this.phone = '',
    this.points = 0,
    this.level = '',
    this.pointValue,
  });

  final String id;
  final String code;
  final String name;
  final String phone;
  final int points;
  final String level;

  /// Nilai rupiah per 1 poin yang ditukar (0/kosong = poin tidak bisa ditukar).
  final Decimal? pointValue;

  factory MemberInfo.fromJson(Map<String, dynamic> j) => MemberInfo(
    id: '${j['id']}',
    code: '${j['code'] ?? ''}',
    name: '${j['name'] ?? ''}',
    phone: '${j['phone'] ?? ''}',
    points: (j['points'] as num?)?.toInt() ?? 0,
    level: '${j['level'] ?? ''}',
    pointValue: j['point_value'] == null ? null : dec(j['point_value']),
  );

  Map<String, dynamic> toJson() => {
    'id': id,
    'code': code,
    'name': name,
    'phone': phone,
    'points': points,
    'level': level,
    'point_value': pointValue?.toString(),
  };
}

/// Salesman nota (opsional; hanya label untuk laporan/komisi).
class Salesperson {
  const Salesperson({required this.id, required this.name});

  final String id;
  final String name;

  factory Salesperson.fromJson(Map<String, dynamic> j) =>
      Salesperson(id: '${j['id']}', name: '${j['name'] ?? ''}');

  Map<String, dynamic> toJson() => {'id': id, 'name': name};
}

/// Satu slot pintasan barang kasir (`GET /pos/shortcuts/`); 16 slot per kasir, tersimpan di server.
class Shortcut {
  const Shortcut({
    required this.slot,
    required this.item,
    required this.active,
  });

  final int slot;
  final PosItem item;

  /// Barang sudah dinonaktifkan: slot tetap tampil tetapi tidak bisa dijual.
  final bool active;

  factory Shortcut.fromJson(Map<String, dynamic> j) => Shortcut(
    slot: (j['slot'] as num).toInt(),
    active: j['active'] != false,
    item: PosItem(
      id: '${j['item_id']}',
      sku: '${j['sku'] ?? ''}',
      barcode: '',
      name: '${j['name'] ?? ''}',
      unit: '${j['unit'] ?? ''}',
      price: dec(j['price']),
      stockDisplay: Decimal
          .zero, // stok tidak dibawa pintasan; server memeriksa saat quote
      isGoods: j['kind'] != 'service',
      mainImageId: j['main_image_id'] as String?,
    ),
  );
}

const shortcutSlots = 16;

/// Syarat kredit member di hasil quote: limit (0 = tanpa batas), piutangnya sekarang, dan hari jatuh tempo (0 = tanpa).
class QuoteCredit {
  const QuoteCredit({
    required this.limit,
    required this.outstanding,
    required this.dueDays,
  });

  final Decimal limit;
  final Decimal outstanding;
  final int dueDays;

  factory QuoteCredit.fromJson(Map<String, dynamic> j) => QuoteCredit(
    limit: dec(j['limit']),
    outstanding: dec(j['outstanding']),
    dueDays: (j['due_days'] as num?)?.toInt() ?? 0,
  );
}

/// Member di hasil quote: saldo poin dan deposit saat ini.
class QuoteMember {
  const QuoteMember({required this.points, required this.deposit});

  final int points;
  final Decimal deposit;

  factory QuoteMember.fromJson(Map<String, dynamic> j) => QuoteMember(
    points: (j['points'] as num?)?.toInt() ?? 0,
    deposit: dec(j['deposit']),
  );
}

class CartLine {
  const CartLine({
    required this.item,
    required this.qty,
    this.overridePrice,
    this.discount,
    this.discountTotal = false,
    this.options = const [],
    this.note = '',
  });

  final PosItem item;
  final Decimal qty;

  /// Pilihan menu (Mode Restoran) dan catatan untuk dapur.
  final List<OptionChoice> options;
  final String note;

  static const maxNote = 200;

  /// Kunci baris: menu sama dengan pilihan atau catatan berbeda = baris berbeda. Barang biasa = id barang.
  String get key => [
    item.id,
    ...options.map((o) => o.id).toList()..sort(),
    if (note.isNotEmpty) '#$note',
  ].join(':');

  String get optionText => options.map((o) => o.name).join(', ');

  /// Harga satuan tampilan: harga barang + selisih pilihan. Total tetap dari server.
  Decimal get price => options.fold(item.price, (a, o) => a + o.price);

  /// Harga satuan pengganti (butuh penyetuju + PIN); null = harga normal dari server.
  final Decimal? overridePrice;

  /// Potongan manual: per satuan (Rp) atau, bila [discountTotal], total baris. Butuh penyetuju + PIN.
  final Decimal? discount;
  final bool discountTotal;

  bool get adjusted => overridePrice != null || discount != null;

  CartLine withQty(Decimal q) => CartLine(
    item: item,
    qty: q,
    overridePrice: overridePrice,
    discount: discount,
    discountTotal: discountTotal,
    options: options,
    note: note,
  );

  CartLine withNote(String v) => CartLine(
    item: item,
    qty: qty,
    overridePrice: overridePrice,
    discount: discount,
    discountTotal: discountTotal,
    options: options,
    note: v,
  );

  /// Ganti harga/potongan. Argumen null = hapus.
  CartLine withAdjust({Decimal? price, Decimal? disc, bool total = false}) =>
      CartLine(
        item: item,
        qty: qty,
        overridePrice: price,
        discount: disc,
        discountTotal: total,
        options: options,
        note: note,
      );

  /// Potongan total baris (nilai rupiah) seperti yang dikirim ke server.
  Decimal? get discountForServer {
    final d = discount;
    if (d == null) return null;
    return discountTotal ? d : (d * qty).round(scale: 2);
  }
}

/// Satu baris hasil hitung server. Hanya field yang ditampilkan kasir.
class QuoteLine {
  const QuoteLine({
    required this.unitPrice,
    required this.lineTotal,
    required this.listPrice,
    this.issue,
    this.available,
    this.lineId = '',
    this.name = '',
    this.qty,
    this.options = '',
    this.note = '',
  });

  /// Isi pesanan yang sudah tersimpan (Mode Restoran); [lineId] kosong = baris keranjang.
  final String lineId;
  final String name;
  final Decimal? qty;
  final String options;
  final String note;

  final Decimal unitPrice;
  final Decimal lineTotal;

  /// Harga normal per satuan (sebelum ubah harga).
  final Decimal listPrice;

  /// `STOCK_INSUFFICIENT` | `BELOW_COST` | `SOLD_OUT` | null
  final String? issue;
  final Decimal? available;

  factory QuoteLine.fromJson(Map<String, dynamic> j) => QuoteLine(
    unitPrice: dec(j['unit_price']),
    lineTotal: dec(j['line_total']),
    listPrice: j['list_price'] == null
        ? dec(j['unit_price'])
        : dec(j['list_price']),
    issue: j['issue'] as String?,
    available: j['available'] == null ? null : dec(j['available']),
    lineId: '${j['line_id'] ?? ''}',
    name: '${j['name'] ?? ''}',
    qty: j['qty'] == null ? null : dec(j['qty']),
    options: [
      for (final o in j['options'] as List? ?? const []) '${(o as Map)['name']}',
    ].join(', '),
    note: '${j['note'] ?? ''}',
  );
}

/// Hasil `POST /sales/quote` — SERVER yang menghitung; klien hanya menampilkan.
class Quote {
  Quote({
    required this.lines,
    required this.subtotal,
    required this.discount,
    required this.taxStore,
    required this.taxGov,
    required this.taxStorePct,
    required this.taxGovPct,
    required this.otherCost,
    required this.total,
    this.member,
    required this.redeemAmount,
    this.pointsEarn = 0,
    this.credit,
    Decimal? serviceCharge,
    Decimal? servicePct,
  }) : serviceCharge = serviceCharge ?? Decimal.zero,
       servicePct = servicePct ?? Decimal.zero;

  /// Biaya layanan outlet restoran; sudah termasuk di [total].
  final Decimal serviceCharge;
  final Decimal servicePct;

  final List<QuoteLine> lines;
  final Decimal subtotal;
  final Decimal discount;
  final Decimal taxStore;
  final Decimal taxGov;
  final Decimal taxStorePct;
  final Decimal taxGovPct;
  final Decimal otherCost;

  Decimal get tax => taxStore + taxGov;
  final Decimal total;

  /// Ada bila nota punya member.
  final QuoteMember? member;

  /// Potongan dari tukar poin (sudah termasuk di [discount]) dan poin yang akan diperoleh.
  final Decimal redeemAmount;
  final int pointsEarn;

  /// Ada bila nota punya member.
  final QuoteCredit? credit;

  bool get hasBlockingIssue => lines.any((l) => l.issue != null);

  factory Quote.fromJson(Map<String, dynamic> j) => Quote(
    lines: (j['lines'] as List? ?? const [])
        .map((e) => QuoteLine.fromJson((e as Map).cast<String, dynamic>()))
        .toList(),
    subtotal: dec(j['subtotal']),
    discount: dec(j['discount']),
    taxStore: dec(j['tax_store']),
    taxGov: dec(j['tax_gov']),
    taxStorePct: dec(j['tax_store_pct']),
    taxGovPct: dec(j['tax_gov_pct']),
    otherCost: dec(j['other_cost']),
    total: dec(j['total']),
    member: j['member'] is Map
        ? QuoteMember.fromJson((j['member'] as Map).cast<String, dynamic>())
        : null,
    redeemAmount: dec(j['redeem_amount']),
    pointsEarn: (j['points_earn'] as num?)?.toInt() ?? 0,
    credit: j['credit'] is Map
        ? QuoteCredit.fromJson((j['credit'] as Map).cast<String, dynamic>())
        : null,
    serviceCharge: dec(j['service_charge']),
    servicePct: dec(j['service_pct']),
  );
}

/// Metode pembayaran dari master (`GET /payment-methods/lookup?for=sale`).
class PayMethodInfo {
  const PayMethodInfo({
    required this.id,
    required this.name,
    required this.kind,
    this.feePct,
    this.feeFlat,
    this.smallTxLimit,
    this.smallTxFlat,
    this.feeByCustomer = false,
  });

  final String id;
  final String name;
  final String kind;

  /// Biaya metode (persen + tetap per transaksi). Pratinjau saja; server yang menentukan.
  final Decimal? feePct;
  final Decimal? feeFlat;

  /// Aturan transaksi kecil (BI): jumlah <= [smallTxLimit] dikenai MDR flat [smallTxFlat] (menggantikan persen + tetap).
  /// Limit 0/null = nonaktif.
  final Decimal? smallTxLimit;
  final Decimal? smallTxFlat;

  /// true = ditagihkan ke pelanggan di luar total nota (FR-POS-20); false = biaya toko.
  final bool feeByCustomer;

  bool get hasSmallRule => (smallTxLimit ?? Decimal.zero) > Decimal.zero;

  bool _smallApplies(Decimal amount) => hasSmallRule && amount <= smallTxLimit!;

  String get _baseLabel => [
    if ((feePct ?? Decimal.zero) > Decimal.zero) '${formatQty(feePct!)}%',
    if ((feeFlat ?? Decimal.zero) > Decimal.zero) formatMoney(feeFlat!),
  ].join(' + ');

  /// Label ringkas untuk chip: "0,7% + Rp 1.000"; bila aturan transaksi kecil aktif ditambah "≤ batas: MDR flat".
  /// Kosong bila tanpa biaya.
  String get feeLabel {
    if (!hasSmallRule) return _baseLabel;
    final small =
        '≤${formatMoney(smallTxLimit!)}: ${formatMoney(smallTxFlat ?? Decimal.zero)}';
    return _baseLabel.isEmpty ? small : '$_baseLabel · $small';
  }

  /// Tarif yang berlaku pada jumlah ini (transaksi kecil: MDR flat saja).
  String feeLabelFor(Decimal amount) => _smallApplies(amount)
      ? formatMoney(smallTxFlat ?? Decimal.zero)
      : _baseLabel;

  bool get hasFee =>
      (feePct ?? Decimal.zero) > Decimal.zero ||
      (feeFlat ?? Decimal.zero) > Decimal.zero ||
      hasSmallRule;

  /// Rumus server: transaksi kecil -> MDR flat; selain itu jumlah × persen / 100 (dibulatkan sen) + biaya tetap.
  Decimal feeOf(Decimal amount) {
    if (!hasFee || amount <= Decimal.zero) return Decimal.zero;
    if (_smallApplies(amount)) return smallTxFlat ?? Decimal.zero;
    final pct = ((amount * (feePct ?? Decimal.zero)) / Decimal.fromInt(100))
        .toDecimal(scaleOnInfinitePrecision: 6)
        .round(scale: 2);
    return pct + (feeFlat ?? Decimal.zero);
  }

  bool get isCash => kind == 'cash';
  bool get isDeposit => kind == 'deposit';

  factory PayMethodInfo.fromJson(Map<String, dynamic> j) => PayMethodInfo(
    id: '${j['id']}',
    name: '${j['name']}',
    kind: '${j['kind']}',
    feePct: dec(j['fee_pct']),
    feeFlat: dec(j['fee_flat']),
    smallTxLimit: dec(j['small_tx_limit']),
    smallTxFlat: dec(j['small_tx_flat']),
    feeByCustomer: j['fee_bearer'] == 'customer',
  );
}

class ShiftInfo {
  const ShiftInfo({
    required this.id,
    required this.docNo,
    required this.openedAt,
    required this.openingCash,
  });

  final String id;
  final String docNo;
  final DateTime openedAt;
  final Decimal openingCash;

  factory ShiftInfo.fromJson(Map<String, dynamic> j) => ShiftInfo(
    id: '${j['id']}',
    docNo: '${j['doc_no'] ?? ''}',
    openedAt:
        DateTime.tryParse('${j['opened_at']}')?.toLocal() ?? DateTime.now(),
    openingCash: dec(j['opening_cash']),
  );
}

/// Pembayaran yang dikirim ke server.
class PaymentInput {
  const PaymentInput({
    required this.methodId,
    required this.amount,
    this.refNo = '',
  });

  final String methodId;
  final Decimal amount;
  final String refNo;

  Map<String, dynamic> toJson() => {
    'method_id': methodId,
    'amount': decToApi(amount, scale: 2),
    if (refNo.isNotEmpty) 'ref_no': refNo,
  };
}

/// Nota yang tersimpan (ringkas).
class SaleResult {
  const SaleResult({
    required this.id,
    required this.docNo,
    required this.total,
    required this.change,
    required this.surcharge,
    required this.receivable,
    this.dueDate,
    this.erapayPending = false,
    this.offline = false,
    this.serviceWaived = false,
    this.uniqueCode,
    this.qrisPaid,
  });

  /// Nota dibuat tanpa jaringan dan masih di antrean perangkat (nomor sementara, belum ada di server).
  final bool offline;

  /// Nota offline outlet restoran: biaya layanan tidak dikenakan, jadi [total] bisa lebih kecil dari yang tadi tampil.
  final bool serviceWaived;

  final String id;
  final String docNo;
  final Decimal total;
  final Decimal change;

  /// Biaya metode bayar yang ditagihkan ke pelanggan (di luar total).
  final Decimal surcharge;

  /// Sisa yang belum dibayar (nota kredit) dan jatuh temponya (tanggal ISO; null = tanpa jatuh tempo).
  final Decimal receivable;
  final String? dueDate;

  /// Disimpan paksa saat EraPay tidak dapat dihubungi: pembayaran QRIS belum terverifikasi lunas.
  final bool erapayPending;

  /// QRISGate: kode unik (di atas harga) dan nominal QR yang dibayar pelanggan; null = tidak ada.
  final Decimal? uniqueCode;
  final Decimal? qrisPaid;

  factory SaleResult.fromJson(Map<String, dynamic> j) {
    var code = Decimal.zero, paid = Decimal.zero;
    for (final p in (j['payments'] as List?) ?? const []) {
      final c = dec((p as Map)['unique_code']);
      if (c > Decimal.zero) {
        code += c;
        paid += dec(p['amount']) + c;
      }
    }
    return SaleResult._fromJson(
      j,
      code > Decimal.zero ? code : null,
      code > Decimal.zero ? paid : null,
    );
  }

  factory SaleResult._fromJson(
    Map<String, dynamic> j,
    Decimal? code,
    Decimal? paid,
  ) => SaleResult(
    uniqueCode: code,
    qrisPaid: paid,
    id: '${j['id']}',
    docNo: '${j['doc_no']}',
    total: dec(j['total']),
    change: dec(j['change']),
    surcharge: dec(j['surcharge']),
    receivable: dec(j['receivable']),
    dueDate: (j['credit'] as Map?)?['due_date'] as String?,
    erapayPending: j['erapay_pending'] == true,
  );
}

/// Biaya lain-lain nota (nama + jumlah).
class CostEntry {
  const CostEntry({required this.name, required this.amount});

  final String name;
  final Decimal amount;
}

/// Penyetuju yang sudah lolos cek PIN. PIN hanya di memori sampai nota selesai/keranjang dikosongkan (tidak disimpan).
class ApprovalGrant {
  const ApprovalGrant({
    required this.userId,
    required this.name,
    required this.pin,
  });

  final String userId;
  final String name;
  final String pin;
}

/// Isi nota yang dikirim ke server (quote/bayar). Klien tidak mengirim total.
class SaleDraft {
  const SaleDraft({
    required this.lines,
    required this.applyTax,
    this.member,
    this.redeemPoints = 0,
    this.costs = const [],
    this.approval,
    this.credit = false,
    this.salesperson,
    this.note = '',
    this.forceEraPay = false,
    this.service = '',
  });

  /// Jenis pesanan Mode Restoran: `dine_in` | `takeaway`; kosong = outlet ritel.
  final String service;

  final List<CartLine> lines;
  final bool applyTax;
  final MemberInfo? member;
  final int redeemPoints;
  final List<CostEntry> costs;

  /// Hanya diisi saat bayar (quote tidak pernah membawa PIN).
  final ApprovalGrant? approval;

  /// Nota kredit (hanya member): sisa yang belum dibayar menjadi piutang.
  final bool credit;

  /// Salesman nota; null = Umum.
  final Salesperson? salesperson;

  /// Keterangan nota (maks 200 huruf); hanya dikirim saat bayar, bukan saat quote.
  final String note;

  /// Simpan paksa walau pembayaran QRIS EraPay belum terverifikasi lunas (penyedia down):
  /// butuh persetujuan PIN penyetuju berizin `qris_force`; server menandai nota `erapay_pending`.
  final bool forceEraPay;

  SaleDraft asCredit(ApprovalGrant? approval) => SaleDraft(
    lines: lines,
    applyTax: applyTax,
    member: member,
    redeemPoints: redeemPoints,
    costs: costs,
    approval: approval,
    credit: true,
    salesperson: salesperson,
    note: note,
    forceEraPay: forceEraPay,
    service: service,
  );

  /// Simpan paksa: charge QRIS masih menunggu, [approval] = penyetuju berizin qris_force.
  SaleDraft asForceEraPay(ApprovalGrant approval) => SaleDraft(
    lines: lines,
    applyTax: applyTax,
    member: member,
    redeemPoints: redeemPoints,
    costs: costs,
    approval: approval,
    credit: credit,
    salesperson: salesperson,
    note: note,
    forceEraPay: true,
    service: service,
  );
}

/// Status integrasi QRIS EraPay untuk toko ini (`GET /payments/erapay/config`).
/// [methodId] = metode pembayaran "EraPay QRIS"; baris bayar dengan metode itu memakai QR, bukan nomor referensi manual.
class EraPayConfig {
  const EraPayConfig({
    this.enabled = false,
    this.methodId,
    this.partnerPayment = false,
  });

  final bool enabled;
  final String? methodId;

  /// Platform Admin menyalakan tombol PARTNER PAYMENT (checkout hosted) untuk toko ini.
  final bool partnerPayment;

  factory EraPayConfig.fromJson(Map<String, dynamic> j) => EraPayConfig(
    enabled: j['enabled'] == true,
    methodId: j['method_id'] == null ? null : '${j['method_id']}',
    partnerPayment: j['partner_payment'] == true,
  );
}

/// Satu tagihan QRIS EraPay. Nota baru boleh disimpan setelah [isPaid]; server memeriksa ulang saat nota disimpan.
class EraCharge {
  const EraCharge({
    required this.id,
    required this.status,
    required this.amount,
    this.qrValue = '',
    this.payAmount,
  });

  final String id;

  /// pending | succeeded | failed | expired | cancelled | unknown
  final String status;
  final Decimal amount;
  final String qrValue;

  /// Nominal di QR bila beda dari [amount] (QRISGate: harga + kode unik); null = sama.
  final Decimal? payAmount;

  bool get isPaid => status == 'succeeded';

  /// PARTNER PAYMENT: [qrValue] berisi URL halaman checkout gateway, bukan isi QR.
  bool get hosted => qrValue.startsWith('https://');

  /// Status akhir yang tidak akan berubah lagi (polling berhenti).
  bool get isFinal =>
      isPaid ||
      status == 'failed' ||
      status == 'expired' ||
      status == 'cancelled';

  factory EraCharge.fromJson(Map<String, dynamic> j) => EraCharge(
    id: '${j['id']}',
    status: '${j['status']}',
    amount: dec(j['amount']),
    qrValue: '${j['qr_value'] ?? ''}',
    payAmount: j['pay_amount'] == null ? null : dec(j['pay_amount']),
  );

  /// Disimpan bersama nota pending (tunggu bayar QRISGate di latar belakang).
  Map<String, dynamic> toJson() => {
    'id': id,
    'status': status,
    'amount': decToApi(amount, scale: 2),
    'qr_value': qrValue,
    'pay_amount': payAmount == null ? null : decToApi(payAmount!, scale: 2),
  };

  /// Status terbaru dari server; QR dan nominal bayar lama dipertahankan bila jawaban tidak memuatnya.
  EraCharge withLatest(EraCharge next) => EraCharge(
    id: id,
    status: next.status,
    amount: amount,
    qrValue: next.qrValue.isEmpty ? qrValue : next.qrValue,
    payAmount: next.payAmount ?? payAmount,
  );
}
