import 'package:decimal/decimal.dart';
import 'package:intl/intl.dart';

import '../../l10n/gen/app_localizations.dart';
import '../money/money.dart';
import 'receipt_model.dart';
import 'receipt_style.dart';
import 'receipt_template.dart';

/// Template struk — port dari `web/src/lib/pos/receipt.ts` (`receiptLines`): baris teks berlebar tetap
/// (32 kolom = kertas 58 mm, 48 kolom = 80 mm). Ubah susunan struk di kedua tempat sekaligus agar web dan HP sama.
/// [title] = nama toko (ESC/POS: rata tengah + ukuran ganda bila muat; [left] = rata kiri). [logo] = gambar 1-bit.
class ReceiptLine {
  const ReceiptLine(
    this.text, {
    this.bold = false,
    this.big = false,
    this.title = false,
    this.left = false,
    this.logo,
  });

  final String text;
  final bool bold;
  final bool big;
  final bool title;
  final bool left;
  final Logo? logo;
}

enum Paper {
  mm58(58, 32),
  mm80(80, 48);

  const Paper(this.mm, this.cols);

  final int mm;
  final int cols;
}

/// Pecah teks panjang menjadi beberapa baris selebar [w] (per kata; kata yang terlalu panjang dipotong).
List<String> wrap(String text, int w) {
  final out = <String>[];
  for (final para in text.split('\n')) {
    var cur = '';
    for (final word in para.split(RegExp(r'\s+')).where((s) => s.isNotEmpty)) {
      var wd = word;
      while (wd.length > w) {
        if (cur.isNotEmpty) {
          out.add(cur);
          cur = '';
        }
        out.add(wd.substring(0, w));
        wd = wd.substring(w);
      }
      if (cur.isEmpty) {
        cur = wd;
      } else if (cur.length + 1 + wd.length <= w) {
        cur += ' $wd';
      } else {
        out.add(cur);
        cur = wd;
      }
    }
    out.add(cur);
  }
  return out;
}

String center(String s, int w) =>
    ' ' * ((w - s.length) ~/ 2).clamp(0, w).toInt() + s;

/// Label kiri + nilai kanan dalam satu baris; label dipotong bila tidak muat.
String lr(String left, String right, int w) {
  final room = w - right.length - 1;
  if (room < 1) return right.padLeft(w);
  final l = left.length > room ? left.substring(0, room) : left;
  return l + ' ' * (w - l.length - right.length) + right;
}

typedef _Push = void Function(String text, {bool bold, bool big});
typedef _Place = void Function(String text, {bool bold, bool title});

/// Susun struk menjadi baris teks sesuai desain outlet (`store.style`/`logo`/`template`). [copy] > 0 = cetak ulang
/// ke-n (ditandai di struk).
List<ReceiptLine> receiptLines(
  ReceiptData rc,
  Paper paper,
  AppLocalizations l, {
  int copy = 0,
}) {
  final w = paper.cols;
  final nf = NumberFormat.decimalPattern(l.localeName);
  final decSep = nf.symbols.DECIMAL_SEP;
  String amt(Decimal d) {
    final neg = d < Decimal.zero;
    final abs = neg ? -d : d;
    final whole = nf.format(abs.truncate().toBigInt().toInt());
    final frac = (abs - abs.truncate()).toStringAsFixed(2).substring(2);
    final s = frac == '00' ? whole : '$whole$decSep$frac';
    return neg ? '-$s' : s;
  }

  String qty(Decimal d) => decToApi(d).replaceFirst('.', decSep);

  final store = rc.store;
  final st = store.style;
  final logo = Logo.parse(store.logo);
  // Logo selalu tengah, jadi teks di bawahnya ikut tengah; rata kiri hanya berlaku tanpa logo.
  final left = st.align == 'left' && logo == null;
  final rule = st.ruleChar;

  // Tiap blok disusun terpisah; garis pemisah hanya disisipkan antar blok yang terisi (kecuali setelah logo).
  List<ReceiptLine> build(void Function(_Push push, _Place place) fill) {
    final out = <ReceiptLine>[];
    void push(String text, {bool bold = false, bool big = false}) =>
        out.add(ReceiptLine(text, bold: bold, big: big));
    void place(String text, {bool bold = false, bool title = false}) {
      for (final s in wrap(text, w)) {
        out.add(
          ReceiptLine(
            left ? s : center(s, w),
            bold: bold,
            title: title,
            left: left && title,
          ),
        );
      }
    }

    fill(push, place);
    return out;
  }

  final voucherSum = rc.vouchers.fold(Decimal.zero, (a, v) => a + v.amount);
  final manual = rc.discount - voucherSum - rc.redeemAmount;
  final lineDisc = rc.lines.fold(Decimal.zero, (a, it) => a + it.discount);

  final blocks = <String, List<ReceiptLine> Function()>{
    'logo': () => logo == null
        ? const []
        : [ReceiptLine('', logo: logo.forPaper(paper.mm, st.logoPct))],

    'store': () => build((push, place) {
      place(store.tenantName, bold: true, title: st.titleSize == 2);
      if (store.outletName.isNotEmpty && store.outletName != store.tenantName) {
        place(store.outletName);
      }
      if (store.address.isNotEmpty) place(store.address);
      if (store.phone.isNotEmpty) place(store.phone);
      if (store.header.isNotEmpty) place(store.header);
    }),

    'info': () => build((push, place) {
      if (rc.queueNo > 0) place(l.receiptQueue(rc.queueNo), bold: true);
      push(lr(l.receiptNo, rc.docNo, w));
      push(lr(l.receiptDate, rc.localTime, w));
      push(lr(l.receiptCashier, rc.cashier, w));
      if (rc.member.isNotEmpty) push(lr(l.receiptMember, rc.member, w));
      if (rc.salesperson.isNotEmpty) {
        push(lr(l.receiptSalesperson, rc.salesperson, w));
      }
      if (copy > 0) place(l.receiptCopy(copy), bold: true);
      if (rc.status == 'void') {
        place(l.receiptVoid, bold: true);
      } else if (rc.status == 'superseded') {
        place(l.receiptSuperseded, bold: true);
      }
      if (rc.erapayPending) place(l.receiptEraPending, bold: true);
    }),

    'items': () => build((push, place) {
      for (final it in rc.lines) {
        if (st.itemStyle == 'one') {
          // Satu baris per barang: "2x Nama barang ........ 10.000" (harga satuan tidak dicetak).
          final tot = amt(it.lineTotal);
          final parts = wrap(
            '${qty(it.qty)}x ${it.name}',
            (w - tot.length - 1).clamp(1, w),
          );
          push(lr(parts.first, tot, w));
          for (final s in parts.skip(1)) {
            push(s);
          }
        } else {
          for (final s in wrap(it.name, w)) {
            push(s);
          }
          push(
            lr(
              '  ${qty(it.qty)} ${it.unit} x ${amt(it.unitPrice)}',
              amt(it.lineTotal),
              w,
            ),
          );
        }
        if (it.options.isNotEmpty) {
          for (final s in wrap(it.options, w - 2)) {
            push('  $s');
          }
        }
        if (it.discount > Decimal.zero) {
          push(lr('  ${l.receiptLineDiscount}', '-${amt(it.discount)}', w));
        }
      }
    }),

    'totals': () => build((push, place) {
      push(lr(l.receiptSubtotal, amt(rc.subtotal), w));
      if (manual > Decimal.zero) {
        push(lr(l.receiptDiscount, '-${amt(manual)}', w));
      }
      for (final v in rc.vouchers) {
        push(lr(l.receiptVoucher(v.code), '-${amt(v.amount)}', w));
      }
      if (rc.redeemAmount > Decimal.zero) {
        push(
          lr(l.receiptRedeem(rc.pointsRedeemed), '-${amt(rc.redeemAmount)}', w),
        );
      }
      if (rc.serviceCharge > Decimal.zero) {
        push(
          lr(
            l.fnbServiceCharge(qty(rc.servicePct)),
            amt(rc.serviceCharge),
            w,
          ),
        );
      }
      if (rc.taxStore > Decimal.zero) {
        push(lr(l.receiptTaxStore(qty(rc.taxStorePct)), amt(rc.taxStore), w));
      }
      if (rc.taxGov > Decimal.zero) {
        push(lr(l.receiptTaxGov(qty(rc.taxGovPct)), amt(rc.taxGov), w));
      }
      if (rc.otherCosts.isNotEmpty) {
        for (final c in rc.otherCosts) {
          push(lr(c.name, amt(c.amount), w));
        }
      } else if (rc.otherCost > Decimal.zero) {
        push(lr(l.receiptOtherCost, amt(rc.otherCost), w));
      }
      push(
        lr(l.receiptTotal, amt(rc.total), w),
        bold: true,
        big: st.totalSize == 2,
      );
      if (rc.surcharge > Decimal.zero) {
        push(lr(l.receiptSurcharge, amt(rc.surcharge), w));
        push(lr(l.receiptCharged, amt(rc.total + rc.surcharge), w), bold: true);
      }
    }),

    'payments': () => build((push, place) {
      for (final p in rc.payments) {
        final fee = p.feeByCustomer ? p.fee : Decimal.zero;
        push(lr(p.methodName, amt(p.amount + fee), w));
        final code = p.uniqueCode;
        if (code != null && code > Decimal.zero) {
          push(lr('  ${l.payEraBreakCode}', '+${amt(code)}', w));
          push(lr('  ${l.payEraBreakPay}', amt(p.amount + fee + code), w));
        }
        if (p.refNo.isNotEmpty) {
          final s = '  ${p.refNo}';
          push(s.length > w ? s.substring(0, w) : s);
        }
      }
      if (rc.receivable > Decimal.zero) {
        push(lr(l.receiptReceivable, amt(rc.receivable), w), bold: true);
        if (rc.dueDate.isNotEmpty) {
          push(lr(l.receiptDue, rc.dueDate.split('-').reversed.join('/'), w));
        }
      } else {
        push(lr(l.receiptChange, amt(rc.change), w), bold: true);
      }
      final saved = lineDisc + manual + voucherSum + rc.redeemAmount;
      if (saved > Decimal.zero) push(lr(l.receiptSaved, amt(saved), w));
      if (rc.member.isNotEmpty && rc.pointsEarned > 0) {
        push(lr(l.receiptPointsEarned, '+${rc.pointsEarned}', w));
      }
      if (rc.note.isNotEmpty) {
        if (rule.isNotEmpty) push(rule * w);
        for (final s in wrap(rc.note, w)) {
          push(s);
        }
      }
    }),

    'footer': () => build((push, place) {
      if (store.footer.isNotEmpty) place(store.footer);
    }),
  };

  if (store.template.trim().isNotEmpty) {
    String pos(Decimal d) => d > Decimal.zero ? amt(d) : '';
    final saved = lineDisc + manual + voucherSum + rc.redeemAmount;
    final vars = <String, String>{
      'store.name': store.tenantName,
      'store.outlet':
          store.outletName.isNotEmpty && store.outletName != store.tenantName
          ? store.outletName
          : '',
      'store.code': store.outletCode,
      'store.address': store.address,
      'store.phone': store.phone,
      'store.header': store.header,
      'store.footer': store.footer,
      'doc_no': rc.docNo,
      'queue_no': rc.queueNo > 0 ? '${rc.queueNo}' : '',
      'date': rc.localTime,
      'cashier': rc.cashier,
      'member': rc.member,
      'salesperson': rc.salesperson,
      'note': rc.note,
      'status': rc.status == 'void'
          ? l.receiptVoid
          : rc.status == 'superseded'
          ? l.receiptSuperseded
          : '',
      'copy': copy > 0 ? l.receiptCopy(copy) : '',
      'subtotal': amt(rc.subtotal),
      'discount': pos(rc.discount),
      'service_charge': pos(rc.serviceCharge),
      'tax_store': pos(rc.taxStore),
      'tax_gov': pos(rc.taxGov),
      'other_cost': pos(rc.otherCost),
      'surcharge': pos(rc.surcharge),
      'total': amt(rc.total),
      'paid': amt(rc.payments.fold(Decimal.zero, (a, p) => a + p.amount)),
      'change': amt(rc.change),
      'receivable': pos(rc.receivable),
      'saved': pos(saved),
      'points_earned': rc.member.isNotEmpty && rc.pointsEarned > 0
          ? '${rc.pointsEarned}'
          : '',
    };
    // Template lama belum mengenal {service_charge}: barisnya disisipkan sebelum total supaya angka di struk tetap berjumlah.
    final template =
        rc.serviceCharge > Decimal.zero &&
            !RegExp(r'\{(service_charge|@totals)\}').hasMatch(store.template)
        ? store.template.replaceFirstMapped(
            RegExp(r'^.*\{total\}', multiLine: true),
            (m) =>
                '{lr}${l.fnbServiceCharge(qty(rc.servicePct))}|{service_charge}\n${m[0]}',
          )
        : store.template;
    return renderTemplate(
      template,
      TemplateCtx(
        w: w,
        rule: rule,
        titleSize: st.titleSize,
        vars: vars,
        items: [
          for (final it in rc.lines)
            {
              'item.name': it.name,
              'item.sku': it.sku,
              'item.options': it.options,
              'item.payer': '',
              'item.qty': qty(it.qty),
              'item.unit': it.unit,
              'item.price': amt(it.unitPrice),
              'item.total': amt(it.lineTotal),
              'item.discount': it.discount > Decimal.zero
                  ? '-${amt(it.discount)}'
                  : '',
            },
        ],
        payments: [
          for (final p in rc.payments)
            {
              'pay.method': p.methodName,
              'pay.amount': amt(
                p.amount + (p.feeByCustomer ? p.fee : Decimal.zero),
              ),
              'pay.ref': p.refNo,
              'pay.code': (p.uniqueCode ?? Decimal.zero) > Decimal.zero
                  ? amt(p.uniqueCode!)
                  : '',
              'pay.total': amt(
                p.amount +
                    (p.feeByCustomer ? p.fee : Decimal.zero) +
                    (p.uniqueCode ?? Decimal.zero),
              ),
            },
        ],
        logo: blocks['logo']!,
        blocks: blocks,
      ),
    );
  }

  final out = <ReceiptLine>[];
  String? prev;
  for (final b in st.blocks) {
    final lines = blocks[b]!();
    if (lines.isEmpty) continue;
    if (prev != null && prev != 'logo' && rule.isNotEmpty) {
      out.add(ReceiptLine(rule * w));
    }
    out.addAll(lines);
    prev = b;
  }
  return out;
}

/// Struk uji untuk tombol "Tes printer".
List<ReceiptLine> testLines(Paper paper, AppLocalizations l) {
  final w = paper.cols;
  return [
    ReceiptLine(center('ARUS', w), bold: true, title: true),
    ReceiptLine(center(l.receiptTestTitle, w)),
    ReceiptLine('-' * w),
    ReceiptLine(('1234567890' * 5).substring(0, w)),
    ReceiptLine(lr(l.receiptTotal, '123.456', w), bold: true, big: true),
    ReceiptLine('-' * w),
    ReceiptLine(
      center(
        DateFormat('d MMM yyyy HH:mm', l.localeName).format(DateTime.now()),
        w,
      ),
    ),
  ];
}
