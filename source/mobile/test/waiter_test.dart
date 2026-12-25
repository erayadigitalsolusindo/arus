import 'dart:convert';

import 'package:decimal/decimal.dart';
import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:arus_mobile/app.dart';
import 'package:arus_mobile/core/session/session_controller.dart';
import 'package:arus_mobile/core/session/session_models.dart';
import 'package:arus_mobile/core/session/token_store.dart';
import 'package:arus_mobile/core/widgets/ocean_background.dart';
import 'package:arus_mobile/features/waiter/orders.dart';

import 'test_helpers.dart';

/// Outlet Mode Restoran: layanan 5%, "Ayam Geprek" 25.000 dengan "Level Pedas" wajib dan "Topping" berbayar.
class RestoServer {
  RestoServer({
    this.permissions = const {
      'waiter': ['view'],
    },
  });

  final Map<String, dynamic> permissions;
  final calls = <RequestOptions>[];

  bool down = false; // jaringan putus untuk kiriman pesanan
  bool tableTaken = false;
  bool soldOut = false;
  String? paid;
  String? deposit;
  String lineStatus = 'cooking';

  Iterable<RequestOptions> of(String key) =>
      calls.where((o) => '${o.method} ${o.path}' == key);

  Map<String, dynamic> _order({bool detail = true}) => {
    'id': 'ord1',
    'queue_no': 7,
    'label': '',
    'service_type': 'dine_in',
    'table_id': 't1',
    'table_name': 'A1',
    'status': 'open',
    'line_count': 1,
    'total': '26250.00',
    'paid': ?paid,
    'deposit': ?deposit,
    if (detail)
      'quote': {
        'lines': [
          {
            'line_id': 'l1',
            'name': 'Ayam Geprek',
            'qty': '1',
            'unit_price': '25000.00',
            'line_total': '25000.00',
            'options': [
              {'id': 'c1', 'name': 'Level 0'},
            ],
            'note': 'tanpa timun',
          },
        ],
        'subtotal': '25000.00',
        'service_charge': '1250.00',
        'service_pct': '5',
        'total': '26250.00',
      },
  };

  late final adapter = FakeAdapter((o) {
    calls.add(o);
    switch ('${o.method} ${o.path}') {
      case 'POST /auth/refresh':
        return json(200, sessionBody(permissions: permissions));
      case 'GET /outlets/accessible':
        return json(200, {
          'outlets': [
            {
              'id': 'o1',
              'code': 'MAIN',
              'name': 'Pusat',
              'fnb_enabled': true,
              'service_pct': '5',
              'service_takeaway': false,
            },
          ],
        });
      case 'GET /option-groups/menu':
        return json(200, {
          'groups': [
            {
              'id': 'g1',
              'name': 'Level Pedas',
              'min_select': 1,
              'max_select': 1,
              'choices': [
                {'id': 'c1', 'name': 'Level 0', 'price': '0.00'},
                {'id': 'c2', 'name': 'Level 3', 'price': '0.00'},
              ],
            },
            {
              'id': 'g2',
              'name': 'Topping',
              'min_select': 0,
              'max_select': 2,
              'choices': [
                {'id': 'k1', 'name': 'Keju', 'price': '5000.00'},
              ],
            },
          ],
          'items': {
            'i1': ['g1', 'g2'],
          },
        });
      case 'GET /items/search':
        return json(200, {
          'data': [
            {
              'id': 'i1',
              'sku': 'AG',
              'name': 'Ayam Geprek',
              'unit': 'porsi',
              'price': '25000.00',
              'kind': 'goods',
              'stock': {'display': '50'},
            },
          ],
          'exact': [],
        });
      case 'GET /catalog/lookup/categories/':
        return json(200, {'data': []});
      case 'GET /outlets/current/tables':
        return json(200, {
          'data': [
            {'id': 't1', 'name': 'A1', 'area': 'Dalam', 'active': true},
            {'id': 't2', 'name': 'B1', 'area': 'Teras', 'active': true},
            {'id': 't3', 'name': 'Lama', 'area': '', 'active': false},
          ],
        });
      case 'GET /orders':
        return json(200, {
          'data': [if (tableTaken) _order(detail: false)],
        });
      case 'GET /orders/ord1':
        return json(200, _order());
      case 'GET /kitchen/tickets':
        return json(200, {
          'tickets': [
            if (tableTaken)
              {
                'order_id': 'ord1',
                'queue_no': 7,
                'table_name': 'A1',
                'label': '',
                'cancelled': false,
                'lines': [
                  {
                    'id': 'l1',
                    'name': 'Ayam Geprek',
                    'qty': '1',
                    'options': ['Level 0'],
                    'note': '',
                    'status': lineStatus,
                    'cancelled': false,
                  },
                ],
              },
          ],
          'sold_out': [],
        });
      case 'POST /kitchen/lines/status':
        lineStatus = 'served';
        return json(200, {'changed': 1});
      case 'POST /sales/quote':
        final b = o.data as Map;
        final charged = b['service_type'] == 'dine_in';
        return json(200, {
          'lines': [
            for (final x in b['lines'] as List)
              {
                'unit_price': '30000.00',
                'line_total': '30000.00',
                'qty': (x as Map)['qty'],
                if (soldOut) 'issue': 'SOLD_OUT',
              },
          ],
          'subtotal': '30000.00',
          'service_charge': charged ? '1500.00' : '0.00',
          'service_pct': '5',
          'total': charged ? '31500.00' : '30000.00',
        });
      case 'POST /orders':
        if (down) {
          throw DioException(
            requestOptions: o,
            type: DioExceptionType.receiveTimeout,
          );
        }
        tableTaken = true;
        return json(201, _order());
      case 'GET /shifts/current':
        return json(200, {
          'shift': {
            'id': 's1',
            'doc_no': 'SH-1',
            'opened_at': '2026-10-10T08:00:00Z',
            'opening_cash': '0',
          },
        });
      case 'GET /pos/shortcuts/':
        return json(200, {'data': []});
      case 'GET /payment-methods/lookup':
        return json(200, {
          'data': [
            {'id': 'm1', 'name': 'Tunai', 'kind': 'cash'},
          ],
        });
      case 'POST /sales/':
        return json(201, {
          'id': 'sale1',
          'doc_no': 'MAIN-1',
          'total': '31500.00',
          'change': '0.00',
        });
    }
    return json(404, {
      'error': {'code': 'NOT_FOUND', 'message': '${o.method} ${o.path}'},
    });
  });
}

Future<void> boot(WidgetTester tester, RestoServer s, {Size? size}) async {
  SharedPreferences.setMockInitialValues({});
  tester.platformDispatcher.localesTestValue = const [Locale('id')];
  addTearDown(tester.platformDispatcher.clearLocalesTestValue);
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = size ?? const Size(400, 900);
  addTearDown(tester.view.reset);
  final tokens = MemoryTokenStore();
  await tokens.writeRefreshToken('r1');
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        tokenStoreProvider.overrideWithValue(tokens),
        apiClientProvider.overrideWithValue(
          clientWith(s.adapter, tokens: tokens),
        ),
        oceanAnimateProvider.overrideWithValue(false),
      ],
      child: const ArusApp(),
    ),
  );
  await tester.pump(const Duration(milliseconds: 100));
  await tester.pump(const Duration(milliseconds: 100));
  await tester.pumpAndSettle();
}

Future<void> tapText(WidgetTester tester, String text) async {
  await tester.tap(find.text(text).last);
  await tester.pumpAndSettle();
}

/// Ayam Geprek, Level 3, tambah Keju.
Future<void> pickGeprek(WidgetTester tester) async {
  await tapText(tester, 'Ayam Geprek');
  final add = find.textContaining('Tambah ke keranjang');
  final button = find.ancestor(of: add, matching: find.byType(FilledButton));
  // Pilihan wajib belum dipilih: tidak bisa ditambahkan.
  expect(tester.widget<FilledButton>(button).onPressed, isNull);
  await tapText(tester, 'Level 3');
  await tapText(tester, 'Keju');
  await tester.tap(add);
  await tester.pumpAndSettle();
  await tester.pump(const Duration(milliseconds: 300)); // debounce quote
  await tester.pumpAndSettle();
}

void main() {
  test('akun pelayan dikenali dari izinnya', () {
    bool only(Map<String, dynamic> p) => Permissions.fromJson(p).waiterOnly;
    expect(
      only({
        'waiter': ['view'],
      }),
      isTrue,
    );
    expect(
      only({
        'waiter': ['view'],
        'items': [],
        '_locked': ['x'],
      }),
      isTrue,
    );
    expect(
      only({
        'waiter': ['view'],
        'sales_orders': ['view'],
      }),
      isFalse,
    );
    expect(only({'*': true}), isFalse);
  });

  testWidgets(
    'pelayan: kirim terputus ditandai belum terkirim, kirim ulang memakai kunci dan isi yang sama',
    (tester) async {
      final s = RestoServer()..down = true;
      await boot(tester, s);

      // Langsung di layar meja; meja arsip tidak tampil dan tidak ada tombol bayar.
      expect(find.text('Mode Pelayan'), findsOneWidget);
      expect(find.text('Lama'), findsNothing);
      await tapText(tester, 'A1');
      await pickGeprek(tester);
      await tapText(tester, 'Pesanan');
      expect(find.text('Level 3, Keju'), findsOneWidget);
      expect(find.text('Bayar'), findsNothing);
      await tester.tap(find.text('Kirim ke Dapur (1)'));
      await tester.pumpAndSettle();
      expect(find.textContaining('BELUM TERKIRIM'), findsOneWidget);

      // Isi terkunci: tambah jumlah tidak berpengaruh, dan tetap terkunci setelah layar ditutup.
      await tester.tap(find.byIcon(Icons.add).last, warnIfMissed: false);
      await tester.pumpAndSettle();
      await tester.tap(find.byType(BackButton));
      await tester.pumpAndSettle();
      expect(find.text('Belum terkirim ke dapur'), findsOneWidget);
      await tapText(tester, '1 item belum terkirim');
      await tapText(tester, 'Pesanan');
      expect(find.textContaining('BELUM TERKIRIM'), findsOneWidget);

      s.down = false;
      await tapText(tester, 'Kirim ulang');
      expect(find.textContaining('terkirim ke dapur.'), findsOneWidget);
      expect(find.text('Belum terkirim ke dapur'), findsNothing);
      final sent = s.of('POST /orders').toList();
      expect(sent, hasLength(2));
      expect(
        sent[0].headers['Idempotency-Key'],
        sent[1].headers['Idempotency-Key'],
      );
      expect(jsonEncode(sent[0].data), jsonEncode(sent[1].data));
      expect(sent[1].data, {
        'service_type': 'dine_in',
        'label': '',
        'table_id': 't1',
        'lines': [
          {
            'item_id': 'i1',
            'qty': '1',
            'options': ['c2', 'k1'],
          },
        ],
      });
      // Tidak satu pun endpoint kasir disentuh akun pelayan.
      expect(
        s.calls.where(
          (o) =>
              o.path.startsWith('/shifts') ||
              o.path.startsWith('/pos/') ||
              o.path.startsWith('/members') ||
              o.path.startsWith('/payment') ||
              o.path == '/sales/',
        ),
        isEmpty,
      );
    },
  );

  testWidgets('pelayan: menu habis tidak bisa dikirim dan alasannya tampil', (
    tester,
  ) async {
    final s = RestoServer()..soldOut = true;
    await boot(tester, s);
    await tapText(tester, 'A1');
    await pickGeprek(tester);
    await tapText(tester, 'Pesanan');
    expect(find.text('Menu ini sedang habis.'), findsOneWidget);
    await tester.tap(find.text('Kirim ke Dapur (1)'));
    await tester.pumpAndSettle();
    expect(s.of('POST /orders'), isEmpty);
  });

  testWidgets('pelayan: DP reservasi mengurangi sisa, paling kecil nol', (
    tester,
  ) async {
    final s = RestoServer()
      ..tableTaken = true
      ..deposit = '20000.00';
    await boot(tester, s);
    expect(find.text('Sisa Rp 6.250'), findsOneWidget);
    await tapText(tester, 'A1');
    expect(find.text('DP reservasi'), findsOneWidget);
    expect(find.text('Rp 6.250'), findsOneWidget);

    s.deposit = '30000.00';
    await tester.pump(const Duration(seconds: 10));
    await tester.pumpAndSettle();
    expect(find.text('Rp 6.250'), findsNothing);
    expect(find.text('Rp 0'), findsWidgets);
  });

  testWidgets(
    'pelayan: siap antar diberitahukan, dibayar sebagian menyembunyikan Gabung',
    (tester) async {
      final s = RestoServer()
        ..tableTaken = true
        ..paid = '10000.00';
      await boot(tester, s);
      expect(find.text('Sisa Rp 16.250'), findsOneWidget);
      s.lineStatus = 'ready';
      await tester.pump(const Duration(seconds: 10));
      await tester.pumpAndSettle();
      expect(
        find.text('Siap diantar: Pesanan 7 · A1 (Ayam Geprek)'),
        findsOneWidget,
      );

      await tapText(tester, 'A1');
      expect(find.text('Sudah dibayar'), findsOneWidget);
      expect(find.textContaining('tanpa timun'), findsOneWidget);
      await tester.tap(find.byType(PopupMenuButton<VoidCallback>));
      await tester.pumpAndSettle();
      expect(find.text('Pindah meja'), findsOneWidget);
      expect(find.text('Gabung pesanan'), findsNothing);
      await tester.tapAt(const Offset(10, 600));
      await tester.pumpAndSettle();
      await tapText(tester, 'Tersaji');
      expect(s.of('POST /kitchen/lines/status').single.data, {
        'line_ids': ['l1'],
        'from': 'ready',
        'to': 'served',
      });
    },
  );

  testWidgets(
    'kasir restoran: pilihan, jenis pesanan, dan total berlayanan dari server',
    (tester) async {
      final s = RestoServer(
        permissions: const {
          'sales_orders': ['view', 'create'],
        },
      );
      await boot(tester, s);
      await tapText(tester, 'Kasir');
      await pickGeprek(tester);
      await tester.tap(find.byIcon(Icons.shopping_cart_outlined));
      await tester.pumpAndSettle();
      expect(find.text('Layanan 5%'), findsOneWidget);
      expect(find.text('Rp 31.500'), findsWidgets);

      // Bawa pulang: dihitung ulang server, tanpa layanan.
      await tapText(tester, 'Bawa pulang');
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pumpAndSettle();
      expect(
        (s.of('POST /sales/quote').last.data as Map)['service_type'],
        'takeaway',
      );
      expect(find.text('Layanan 5%'), findsNothing);
      await tapText(tester, 'Makan di tempat');
      await tester.pump(const Duration(milliseconds: 300));
      await tester.pumpAndSettle();

      await tester.tap(find.widgetWithText(FilledButton, 'Bayar').last);
      await tester.pumpAndSettle();
      expect(find.text('Layanan 5%'), findsWidgets);
      await tester.tap(
        find.widgetWithText(FilledButton, 'Transaksi Pembayaran'),
      );
      await tester.pumpAndSettle();
      final body = s.of('POST /sales/').single.data as Map;
      expect(body['service_type'], 'dine_in');
      expect((body['lines'] as List).single['options'], ['c2', 'k1']);
      expect((body['payments'] as List).single['amount'], '31500');
    },
  );

  test('hanya item yang baru siap yang diberitahukan', () {
    Floor f(List<String> ready) => Floor(
      tables: const [],
      orders: const [],
      tickets: [
        KitchenTicket(
          orderId: 'o',
          queueNo: 1,
          place: '',
          lines: [
            for (final id in ['a', 'b'])
              KitchenLine(
                id: id,
                name: id,
                qty: Decimal.one,
                detail: '',
                status: ready.contains(id) ? 'ready' : 'cooking',
              ),
          ],
        ),
      ],
    );
    expect(f(['a', 'b']).newlyReady(f(['a'])).single.lines.map((x) => x.id), [
      'b',
    ]);
    expect(f(['a']).newlyReady(f(['a'])), isEmpty);
  });
}
