import 'package:decimal/decimal.dart';
import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/api/api_client.dart';
import '../../core/api/api_error.dart';
import '../../core/money/money.dart';
import '../../core/session/session_controller.dart';
import '../../l10n/gen/app_localizations.dart';
import '../pos/pos_models.dart';
import '../pos/pos_repository.dart';

class FnbTable {
  const FnbTable({required this.id, required this.name, this.area = ''});

  final String id;
  final String name;
  final String area;
}

/// Item yang dibatalkan dari pesanan; tidak ikut ditagih.
class OrderCancel {
  const OrderCancel({
    required this.name,
    required this.qty,
    required this.reason,
    required this.by,
    required this.approvedBy,
  });

  final String name;
  final Decimal qty;
  final String reason;
  final String by;
  final String approvedBy;
}

/// Satu pesanan terbuka. Isi dan total selalu dari server.
class OrderInfo {
  const OrderInfo({
    required this.id,
    required this.queueNo,
    required this.label,
    required this.tableId,
    required this.tableName,
    required this.status,
    required this.lineCount,
    this.total,
    this.paid,
    this.deposit,
    this.quote,
    this.cancels = const [],
  });

  final String id;
  final int queueNo;
  final String label;
  final String? tableId;
  final String tableName;
  final String status;
  final int lineCount;

  /// Total berjalan; hanya di daftar dan sudah termasuk [paid].
  final Decimal? total;

  /// Yang sudah dibayar lewat split bill; null = belum ada. [quote] hanya memuat sisanya.
  final Decimal? paid;

  /// DP reservasi yang memotong tagihan berikutnya; tidak termasuk [paid]. null = tidak ada.
  final Decimal? deposit;

  /// Hanya pada satu pesanan yang masih terbuka.
  final Quote? quote;
  final List<OrderCancel> cancels;

  /// Yang masih ditagih dari [unpaid] setelah DP; kelebihan DP dikembalikan kasir, bukan ditagih.
  Decimal due(Decimal unpaid) {
    final rest = unpaid - (deposit ?? Decimal.zero);
    return rest < Decimal.zero ? Decimal.zero : rest;
  }

  String title(AppLocalizations l) => [
    l.receiptQueue(queueNo),
    if (tableName.isNotEmpty) tableName,
    if (label.isNotEmpty) label,
  ].join(' · ');

  factory OrderInfo.fromJson(Map<String, dynamic> j) => OrderInfo(
    id: '${j['id']}',
    queueNo: (j['queue_no'] as num?)?.toInt() ?? 0,
    label: '${j['label'] ?? ''}',
    tableId: j['table_id'] as String?,
    tableName: '${j['table_name'] ?? ''}',
    status: '${j['status'] ?? ''}',
    lineCount: (j['line_count'] as num?)?.toInt() ?? 0,
    total: j['total'] == null ? null : dec(j['total']),
    paid: j['paid'] == null ? null : dec(j['paid']),
    deposit: j['deposit'] == null ? null : dec(j['deposit']),
    quote: j['quote'] is Map
        ? Quote.fromJson((j['quote'] as Map).cast<String, dynamic>())
        : null,
    cancels: [
      for (final c in (j['cancels'] as List? ?? const []).cast<Map>())
        OrderCancel(
          name: '${c['name'] ?? ''}',
          qty: dec(c['qty']),
          reason: '${c['reason'] ?? ''}',
          by: '${c['by'] ?? ''}',
          approvedBy: '${c['approved_by'] ?? ''}',
        ),
    ],
  );
}

/// Satu item di dapur; [status] = new | cooking | ready | served.
class KitchenLine {
  const KitchenLine({
    required this.id,
    required this.name,
    required this.qty,
    required this.detail,
    required this.status,
  });

  final String id;
  final String name;
  final Decimal qty;

  /// Pilihan dan catatan.
  final String detail;
  final String status;
}

class KitchenTicket {
  const KitchenTicket({
    required this.orderId,
    required this.queueNo,
    required this.place,
    required this.lines,
  });

  final String orderId;
  final int queueNo;
  final String place;
  final List<KitchenLine> lines;

  String title(AppLocalizations l) =>
      [l.receiptQueue(queueNo), if (place.isNotEmpty) place].join(' · ');

  /// Kiriman dan baris yang dibatalkan tidak ikut.
  static List<KitchenTicket> listFrom(Object? json) => [
    for (final t in (json as List? ?? const []).cast<Map>())
      if (t['cancelled'] != true)
        KitchenTicket(
          orderId: '${t['order_id']}',
          queueNo: (t['queue_no'] as num?)?.toInt() ?? 0,
          place: [
            t['table_name'],
            t['label'],
          ].where((s) => s != null && s != '').join(' · '),
          lines: [
            for (final x in (t['lines'] as List? ?? const []).cast<Map>())
              if (x['cancelled'] != true)
                KitchenLine(
                  id: '${x['id']}',
                  name: '${x['name'] ?? ''}',
                  qty: dec(x['qty']),
                  detail: [
                    ...(x['options'] as List? ?? const []),
                    if ('${x['note'] ?? ''}'.isNotEmpty) x['note'],
                  ].join(', '),
                  status: '${x['status'] ?? ''}',
                ),
          ],
        ),
  ];
}

/// Meja, pesanan terbuka, dan keadaan dapur di outlet aktif.
class Floor {
  const Floor({
    required this.tables,
    required this.orders,
    required this.tickets,
    this.stale = false,
  });

  final List<FnbTable> tables;
  final List<OrderInfo> orders;
  final List<KitchenTicket> tickets;

  /// Pemuatan terakhir gagal karena jaringan: yang tampil adalah data lama.
  final bool stale;

  Floor asStale() =>
      Floor(tables: tables, orders: orders, tickets: tickets, stale: true);

  OrderInfo? orderAt(String tableId) =>
      orders.where((o) => o.tableId == tableId).firstOrNull;

  String statusOf(String lineId) => tickets
      .expand((t) => t.lines)
      .where((x) => x.id == lineId)
      .map((x) => x.status)
      .firstWhere((_) => true, orElse: () => '');

  /// Kiriman yang punya item siap diantar, hanya berisi item siapnya.
  List<KitchenTicket> get ready => [
    for (final t in tickets)
      if (t.lines.any((x) => x.status == 'ready'))
        KitchenTicket(
          orderId: t.orderId,
          queueNo: t.queueNo,
          place: t.place,
          lines: [
            for (final x in t.lines)
              if (x.status == 'ready') x,
          ],
        ),
  ];

  /// Yang baru menjadi siap dibanding [prev].
  List<KitchenTicket> newlyReady(Floor prev) {
    final known = {for (final t in prev.ready) ...t.lines.map((x) => x.id)};
    return [
      for (final t in ready)
        if (t.lines.any((x) => !known.contains(x.id)))
          KitchenTicket(
            orderId: t.orderId,
            queueNo: t.queueNo,
            place: t.place,
            lines: [
              for (final x in t.lines)
                if (!known.contains(x.id)) x,
            ],
          ),
    ];
  }
}

final ordersRepositoryProvider = Provider<OrdersRepository>(
  (ref) => OrdersRepository(ref.watch(apiClientProvider)),
);

/// API pesanan terbuka untuk pelayan. Tidak ada jalur pembayaran di sini; server juga menolaknya bagi akun pelayan.
class OrdersRepository {
  OrdersRepository(this._api);

  final ApiClient _api;

  Future<Map<String, dynamic>> _get(String path) => _send('GET', path);

  Future<Map<String, dynamic>> _post(
    String path,
    Map<String, dynamic> body, [
    String? key,
  ]) => _send('POST', path, body, key);

  Future<Map<String, dynamic>> _send(
    String method,
    String path, [
    Map<String, dynamic>? body,
    String? key,
  ]) async {
    try {
      final r = await _api.dio.request<Map<String, dynamic>>(
        path,
        data: body,
        options: Options(method: method, headers: {'Idempotency-Key': ?key}),
      );
      return r.data!;
    } on DioException catch (e) {
      throw ApiError.fromDio(e);
    }
  }

  Future<Floor> floor() async {
    final [tables, orders, board] = await Future.wait([
      _get('/outlets/current/tables'),
      _get('/orders'),
      _get('/kitchen/tickets'),
    ]);
    return Floor(
      tables: [
        for (final t in (tables['data'] as List? ?? const []).cast<Map>())
          if (t['active'] == true)
            FnbTable(
              id: '${t['id']}',
              name: '${t['name'] ?? ''}',
              area: '${t['area'] ?? ''}',
            ),
      ],
      orders: [
        for (final o in orders['data'] as List? ?? const [])
          OrderInfo.fromJson((o as Map).cast<String, dynamic>()),
      ],
      tickets: KitchenTicket.listFrom(board['tickets']),
    );
  }

  Future<OrderInfo> get(String id) async =>
      OrderInfo.fromJson(await _get('/orders/$id'));

  /// Kirim isi keranjang ke dapur: pesanan baru, atau tambahan untuk [orderId]. Kunci yang sama aman diulang.
  Future<OrderInfo> send(
    SaleDraft d, {
    String? orderId,
    String? tableId,
    String label = '',
    required String idempotencyKey,
  }) async {
    final lines = PosRepository.linesBody(d.lines);
    return OrderInfo.fromJson(
      orderId != null
          ? await _post('/orders/$orderId/items', {
              'lines': lines,
            }, idempotencyKey)
          : await _post('/orders', {
              'service_type': d.service,
              'label': label.trim(),
              if (d.service == 'dine_in') 'table_id': ?tableId,
              'lines': lines,
            }, idempotencyKey),
    );
  }

  Future<OrderInfo> move(String id, String tableId) async => OrderInfo.fromJson(
    await _post('/orders/$id/move', {'table_id': tableId}),
  );

  /// Isi pesanan [id] masuk ke [into]; jawabannya pesanan [into].
  Future<OrderInfo> merge(String id, String into) async =>
      OrderInfo.fromJson(await _post('/orders/$id/merge', {'into': into}));

  /// Batalkan seluruh jumlah satu item. `from_qty` = jumlah yang dilihat pelayan; beda dengan server = ORDER_CHANGED.
  Future<OrderInfo> cancelLine(
    String id,
    QuoteLine line, {
    required String reason,
    required String approverId,
    required String pin,
    required String idempotencyKey,
  }) async {
    final qty = decToApi(line.qty!);
    return OrderInfo.fromJson(
      await _post('/orders/$id/items/cancel', {
        'line_id': line.lineId,
        'qty': qty,
        'from_qty': qty,
        'reason': reason,
        'approval': {'user_id': approverId, 'pin': pin},
      }, idempotencyKey),
    );
  }

  /// Tandai tersaji. Yang statusnya sudah berubah dilewati server, jadi aman ditekan berulang.
  Future<void> serve(List<String> lineIds) => _post('/kitchen/lines/status', {
    'line_ids': lineIds,
    'from': 'ready',
    'to': 'served',
  });
}

final floorProvider = AsyncNotifierProvider.autoDispose<FloorController, Floor>(
  FloorController.new,
);

class FloorController extends AsyncNotifier<Floor> {
  @override
  Future<Floor> build() {
    ref.watch(
      sessionProvider.select(
        (s) => s is SessionSignedIn ? s.profile.outlet.id : null,
      ),
    );
    return ref.read(ordersRepositoryProvider).floor();
  }

  /// Muat ulang diam-diam; mengembalikan kiriman yang baru saja siap diantar. Tanpa jaringan, data lama tetap tampil.
  Future<List<KitchenTicket>> refresh() async {
    final prev = state.value;
    try {
      final next = await ref.read(ordersRepositoryProvider).floor();
      if (!ref.mounted) return const [];
      state = AsyncData(next);
      return prev == null ? const [] : next.newlyReady(prev);
    } on ApiError catch (e, st) {
      if (ref.mounted) {
        state = prev != null && e.isNetwork
            ? AsyncData(prev.asStale())
            : AsyncError(e, st);
      }
      return const [];
    }
  }
}
