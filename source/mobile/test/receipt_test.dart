import 'package:arus_mobile/core/printing/escpos.dart';
import 'package:arus_mobile/core/printing/receipt_layout.dart';
import 'package:arus_mobile/core/printing/receipt_model.dart';
import 'package:arus_mobile/core/printing/receipt_style.dart';
import 'package:arus_mobile/features/pos/pos_models.dart';
import 'package:arus_mobile/l10n/gen/app_localizations_id.dart';
import 'package:flutter_test/flutter_test.dart';

Map<String, dynamic> _receipt({String status = 'completed'}) => {
  'local_time': '11/10/2026 09:30',
  'store': {
    'tenant_name': 'Toko Maju',
    'outlet_name': 'Cabang Satu',
    'address': 'Jl. Merdeka No. 1',
    'phone': '0812',
    'header': '',
    'footer': 'Terima kasih',
  },
  'sale': {
    'doc_no': 'INV-001',
    'status': status,
    'cashier': 'Budi',
    'lines': [
      {
        'name': 'Kopi Susu',
        'unit': 'pcs',
        'qty': '2.000',
        'unit_price': '15000.00',
        'discount': '1000.00',
        'line_total': '29000.00',
      },
    ],
    'payments': [
      {
        'method_name': 'Tunai',
        'amount': '50000.00',
        'ref_no': '',
        'fee': '0',
        'fee_bearer': 'store',
      },
    ],
    'subtotal': '29000.00',
    'discount': '0',
    'redeem_amount': '0',
    'tax_store': '0',
    'tax_gov': '0',
    'other_cost': '0',
    'total': '29000.00',
    'surcharge': '0',
    'receivable': '0',
    'change': '21000.00',
    'vouchers': [],
    'other_costs': [],
    'points_earned': 0,
    'points_redeemed': 0,
  },
};

void main() {
  saleResultTests();
  final l = AppLocalizationsId();

  test('struk restoran: nomor pesanan, pilihan, dan biaya layanan', () {
    Map<String, dynamic> resto([String template = '']) {
      final j = _receipt();
      (j['store'] as Map)['template'] = template;
      final s = j['sale'] as Map
        ..['queue_no'] = 7
        ..['service_charge'] = '1450.00'
        ..['service_pct'] = '5.00'
        ..['total'] = '30450.00';
      s['lines'] = [
        {
          ...(s['lines'] as List).first as Map,
          'options': [
            {'name': 'Level 3'},
            {'name': 'Keju'},
          ],
        },
      ];
      return j;
    }

    List<String> print(Map<String, dynamic> j) => receiptLines(
      ReceiptData.fromJson(j),
      Paper.mm58,
      l,
    ).map((e) => e.text.trim()).toList();

    final texts = print(resto());
    expect(texts, contains('Pesanan 7'));
    expect(texts, contains('Level 3, Keju'));
    expect(
      texts.any((t) => t.startsWith('Layanan 5%') && t.endsWith('1.450')),
      isTrue,
    );
    // Template lama tanpa {service_charge}: barisnya tetap muncul tepat sebelum total.
    final old = print(resto('{lr}Total|{total}'));
    expect(old.first, startsWith('Layanan 5%'));
    expect(old.last, endsWith('30.450'));
    // Nota ritel tidak berubah.
    expect(print(_receipt()).any((t) => t.contains('Layanan')), isFalse);
  });

  test('struk QRIS EraPay menampilkan kode unik dan total bayar', () {
    final j = _receipt();
    final pay = ((j['sale'] as Map)['payments'] as List).first as Map;
    pay
      ..['method_name'] = 'EraPay QRIS'
      ..['amount'] = '29000.00'
      ..['unique_code'] = '123.00';
    final texts = receiptLines(
      ReceiptData.fromJson(j),
      Paper.mm58,
      l,
    ).map((e) => e.text.trim()).toList();
    expect(
      texts.any((t) => t.startsWith('Kode unik') && t.endsWith('+123')),
      isTrue,
    );
    expect(
      texts.any((t) => t.startsWith('Total bayar') && t.endsWith('29.123')),
      isTrue,
    );
    // tanpa kode unik: tidak ada baris tambahan
    final plain = receiptLines(
      ReceiptData.fromJson(_receipt()),
      Paper.mm58,
      l,
    ).map((e) => e.text.trim());
    expect(plain.any((t) => t.startsWith('Kode unik')), isFalse);
  });

  test('struk 58 mm: lebar 32 kolom, total & kembalian benar', () {
    final lines = receiptLines(ReceiptData.fromJson(_receipt()), Paper.mm58, l);
    for (final ln in lines) {
      expect(ln.text.length, lessThanOrEqualTo(32), reason: ln.text);
    }
    final texts = lines.map((e) => e.text.trim()).toList();
    expect(texts.first, 'Toko Maju');
    expect(lines.first.title, isTrue);
    expect(texts, contains('Cabang Satu'));
    expect(
      texts.any((t) => t.startsWith('TOTAL') && t.endsWith('29.000')),
      isTrue,
    );
    expect(
      texts.any((t) => t.contains('2 pcs x 15.000') && t.endsWith('29.000')),
      isTrue,
    );
    expect(
      texts.any((t) => t.startsWith('Potongan') && t.endsWith('-1.000')),
      isTrue,
    );
    expect(
      texts.any((t) => t.startsWith('Kembali') && t.endsWith('21.000')),
      isTrue,
    );
    expect(
      texts.any((t) => t.startsWith('Anda hemat') && t.endsWith('1.000')),
      isTrue,
    );
    expect(texts.last, 'Terima kasih');
  });

  test('cetak ulang dan nota batal ditandai', () {
    final lines = receiptLines(
      ReceiptData.fromJson(_receipt(status: 'void')),
      Paper.mm80,
      l,
      copy: 2,
    );
    final texts = lines.map((e) => e.text.trim()).toList();
    expect(texts, contains('*** SALINAN KE-2 ***'));
    expect(texts, contains('*** NOTA DIBATALKAN ***'));
    for (final ln in lines) {
      expect(ln.text.length, lessThanOrEqualTo(48));
    }
  });

  test('desain outlet: urutan blok, barang 1 baris, garis =, logo', () {
    final j = _receipt();
    j['store'] = {
      ...(j['store'] as Map),
      'style': {
        'blocks': ['logo', 'items', 'totals', 'store'],
        'rule': 'equal',
        'item_style': 'one',
        'total_size': 1,
      },
      // 16x2 titik, hitam semua
      'logo': '16x2://///w==',
    };
    final lines = receiptLines(ReceiptData.fromJson(j), Paper.mm58, l);
    expect(lines.first.logo, isNotNull);
    expect(lines.first.logo!.w % 8, 0);
    final texts = lines.skip(1).map((e) => e.text).toList();
    expect(texts.first, startsWith('2x Kopi Susu'));
    expect(texts.first, endsWith('29.000'));
    expect(
      texts,
      contains('=' * 32),
    ); // garis antar blok, tidak ada setelah logo
    expect(texts.where((t) => t.startsWith('TOTAL')).length, 1);
    expect(lines.firstWhere((e) => e.text.startsWith('TOTAL')).big, isFalse);
    expect(texts.last.trim(), '0812'); // blok toko dipindah ke bawah
  });

  test('template bertag: lr, opt, each, blok bawaan, tag tak dikenal', () {
    final j = _receipt();
    (j['store'] as Map)['template'] =
        '{center}{title}{store.name}\n'
        '{center opt}Telp: {store.phone}\n'
        '{center opt}Fax: {store.header}\n'
        '{lr}Kasir|{cashier}\n'
        '{each items}\n'
        '{item.qty}x {item.name}\n'
        '{lr}  @{item.price}|{item.total}\n'
        '{/each}\n'
        '{rule}\n'
        '{lr bold}TOTAL|{total}\n'
        '{right}Hai {foo}\n'
        '{each payments}\n'
        '{lr}{pay.method}|{pay.amount}\n'
        '{lr opt}Kode unik|{pay.code}\n'
        '{lr}Total bayar|{pay.total}\n'
        '{/each}\n';
    final lines = receiptLines(ReceiptData.fromJson(j), Paper.mm58, l);
    final texts = lines.map((e) => e.text).toList();
    expect(texts.first.trim(), 'Toko Maju');
    expect(lines.first.title, isTrue);
    expect(texts.any((t) => t.trim() == 'Telp: 0812'), isTrue);
    expect(
      texts.any((t) => t.startsWith('Fax')),
      isFalse,
    ); // header kosong → baris {opt} dibuang
    expect(
      texts.any((t) => t.startsWith('Kasir') && t.endsWith('Budi')),
      isTrue,
    );
    expect(texts, contains('2x Kopi Susu'));
    expect(
      texts.any((t) => t.trim().startsWith('@15.000') && t.endsWith('29.000')),
      isTrue,
    );
    expect(texts, contains('-' * 32));
    expect(
      texts.any((t) => t.startsWith('TOTAL') && t.endsWith('29.000')),
      isTrue,
    );
    expect(texts.any((t) => t.trim() == 'Hai {foo}' && t.length == 32), isTrue);
    expect(
      texts.any((t) => t.startsWith('Tunai') && t.endsWith('50.000')),
      isTrue,
    );
    // Tanpa kode unik: {opt} membuang barisnya, total bayar = nominal.
    expect(texts.any((t) => t.startsWith('Kode unik')), isFalse);
    expect(
      texts.any((t) => t.startsWith('Total bayar') && t.endsWith('50.000')),
      isTrue,
    );
    final pay = ((j['sale'] as Map)['payments'] as List).first as Map;
    pay['unique_code'] = '123.00';
    final withCode = receiptLines(
      ReceiptData.fromJson(j),
      Paper.mm58,
      l,
    ).map((e) => e.text).toList();
    expect(
      withCode.any((t) => t.startsWith('Kode unik') && t.endsWith('123')),
      isTrue,
    );
    expect(
      withCode.any((t) => t.startsWith('Total bayar') && t.endsWith('50.123')),
      isTrue,
    );
    for (final t in texts) {
      expect(t.length, lessThanOrEqualTo(32), reason: t);
    }
  });

  test('ESC/POS: logo raster GS v 0 dan judul rata kiri', () {
    final logo = Logo.parse('16x2://///w==')!;
    final bytes = escposReceipt(
      [
        ReceiptLine('', logo: logo),
        const ReceiptLine('Toko', title: true, left: true),
      ],
      cols: 32,
      cut: false,
    );
    final i = bytes.indexOf(0x76);
    expect(bytes.sublist(i - 1, i + 7), [0x1d, 0x76, 0x30, 0, 2, 0, 2, 0]);
    expect(bytes.sublist(i + 7, i + 11), [0xff, 0xff, 0xff, 0xff]);
    // Judul rata kiri: ESC a 0 sebelum ESC E 1.
    expect(bytes.join(','), contains('27,97,0,27,69,1'));
    // Skala: 16 titik hitam → 32 titik hitam (area 50% → hitam), tinggi ikut.
    final big = logo.scaled(32);
    expect([big.w, big.h, big.bits.length], [32, 4, 16]);
    expect(big.bits.every((b) => b == 0xff), isTrue);
  });

  test('ESC/POS: reset, judul ganda, potong; non-ASCII dilipat', () {
    final bytes = escposReceipt(
      [
        const ReceiptLine('  Café  ', title: true),
        const ReceiptLine('TOTAL 1', bold: true, big: true),
      ],
      cols: 32,
      cut: true,
    );
    expect(bytes.sublist(0, 2), [0x1b, 0x40]);
    // Judul: ESC a 1, ESC E 1, GS ! 0x11 lalu "Cafe".
    expect(String.fromCharCodes(bytes), contains('Cafe'));
    expect(bytes.sublist(bytes.length - 4), [0x1d, 0x56, 0x42, 0]);
    expect(toPrinterAscii('Rp 1.000 – “ok” ñ'), 'Rp 1.000 - "ok" n');
  });
}

void saleResultTests() {
  test('SaleResult membaca kode unik QRIS dari pembayaran', () {
    final r = SaleResult.fromJson({
      'id': 'x',
      'doc_no': 'A',
      'total': '5000.00',
      'payments': [
        {'amount': '5000.00', 'unique_code': '1.00'},
        {'amount': '0.00'},
      ],
    });
    expect(r.uniqueCode.toString(), '1');
    expect(r.qrisPaid.toString(), '5001');
    expect(
      SaleResult.fromJson({'id': 'x', 'doc_no': 'A', 'payments': []})
          .uniqueCode,
      isNull,
    );
  });
}
