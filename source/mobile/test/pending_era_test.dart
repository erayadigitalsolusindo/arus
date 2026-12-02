import 'dart:convert';

import 'package:decimal/decimal.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:arus_mobile/features/pos/pending_controller.dart';
import 'package:arus_mobile/features/pos/pos_controller.dart';
import 'package:arus_mobile/features/pos/pos_models.dart';

// Tunggu bayar QRISGate di latar belakang: tagihan ikut tersimpan bersama nota pending dan terbaca lagi utuh.
void main() {
  final cart = CartState.fromSnapshot({
    'lines': [
      {
        'item': {
          'id': 'i1',
          'sku': 'S1',
          'name': 'Kopi',
          'unit': 'Pcs',
          'price': '5000',
          'kind': 'goods',
        },
        'qty': '2',
      },
    ],
  })!;
  test('nota pending membawa tagihan QRISGate dan waktu mulai tunggu', () {
    final at = DateTime.now();
    final n = PendingNote(
      id: 'n1',
      no: 3,
      at: at,
      label: 'Andi',
      total: _ten,
      cart: cart,
      era: EraCharge(
        id: 'c1',
        status: 'pending',
        amount: _ten,
        qrValue: '000201QRIS',
        payAmount: Decimal.parse('10037'),
      ),
      eraStarted: at,
    );
    final back = PendingNote.fromJson(
      (jsonDecode(jsonEncode(n.toJson())) as Map).cast<String, dynamic>(),
      DateTime.now(),
    )!;
    expect(back.era!.id, 'c1');
    expect(back.era!.status, 'pending');
    expect(back.era!.payAmount, Decimal.parse('10037'));
    expect(back.era!.qrValue, '000201QRIS');
    expect(back.eraStarted!.millisecondsSinceEpoch, at.millisecondsSinceEpoch);
    expect(
      back.eraDeadline.millisecondsSinceEpoch,
      at.millisecondsSinceEpoch + eraWaitLimit.inMilliseconds,
    );
  });

  test('nota pending biasa tidak punya tagihan', () {
    final n = PendingNote(
      id: 'n2',
      no: 1,
      at: DateTime.now(),
      label: '',
      total: null,
      cart: cart,
    );
    final back = PendingNote.fromJson(
      (jsonDecode(jsonEncode(n.toJson())) as Map).cast<String, dynamic>(),
      DateTime.now(),
    )!;
    expect(back.era, isNull);
    expect(back.eraStarted, isNull);
  });

  test('status terbaru tidak menghapus QR dan nominal bayar lama', () {
    final old = EraCharge(
      id: 'c1',
      status: 'pending',
      amount: _ten,
      qrValue: '000201QRIS',
      payAmount: Decimal.parse('10037'),
    );
    final merged = old.withLatest(
      EraCharge(id: 'c1', status: 'succeeded', amount: _ten),
    );
    expect(merged.isPaid, isTrue);
    expect(merged.qrValue, '000201QRIS');
    expect(merged.payAmount, Decimal.parse('10037'));
  });
}

final _ten = Decimal.fromInt(10000);
