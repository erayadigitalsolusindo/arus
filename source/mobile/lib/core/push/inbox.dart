import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';

import '../../l10n/gen/app_localizations.dart';
import '../session/session_controller.dart';
import '../theme/app_theme.dart';

/// Notifikasi dari Platform Admin (kotak masuk di server per pengguna): yang terlewat tetap terbaca di sini.
class InboxItem {
  InboxItem(Map<String, dynamic> j)
    : id = j['id'] as String? ?? '',
      severity = j['severity'] as String? ?? 'info',
      title = j['title'] as String? ?? '',
      body = j['body'] as String? ?? '',
      createdAt = DateTime.tryParse(j['created_at'] as String? ?? '')
          ?.toLocal(),
      unread = j['read_at'] == null;
  final String id, severity, title, body;
  final DateTime? createdAt;
  final bool unread;
}

class InboxData {
  const InboxData(this.unread, this.items);
  final int unread;
  final List<InboxItem> items;
}

/// Gagal (offline dsb.) = kosong, tidak mengganggu. Di-invalidate saat pesan push tiba / aplikasi kembali ke layar.
final inboxProvider = FutureProvider<InboxData>((ref) async {
  if (ref.watch(sessionProvider) is! SessionSignedIn) {
    return const InboxData(0, []);
  }
  try {
    final r = await ref
        .read(apiClientProvider)
        .dio
        .get<Map<String, dynamic>>('/push/inbox');
    final items = [
      for (final e in (r.data?['items'] as List? ?? []))
        InboxItem(e as Map<String, dynamic>),
    ];
    return InboxData((r.data?['unread'] as num?)?.toInt() ?? 0, items);
  } catch (_) {
    return const InboxData(0, []);
  }
});

final inboxUnreadProvider = Provider<int>(
  (ref) => ref.watch(inboxProvider).asData?.value.unread ?? 0,
);

/// Lonceng dengan lencana belum-dibaca; ketuk membuka daftar.
class InboxButton extends ConsumerWidget {
  const InboxButton({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final n = ref.watch(inboxUnreadProvider);
    return IconButton(
      tooltip: AppLocalizations.of(context).notifTitle,
      icon: Badge(
        isLabelVisible: n > 0,
        label: Text(n > 9 ? '9+' : '$n'),
        child: const Icon(Icons.notifications_outlined),
      ),
      onPressed: () => showInboxSheet(context, ref),
    );
  }
}

Future<void> showInboxSheet(BuildContext context, WidgetRef ref) async {
  await showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    builder: (_) => const _InboxSheet(),
  );
  ref.invalidate(inboxProvider);
}

/// Aksi kotak masuk: POST `/push/inbox/{id}/read`, DELETE `/push/inbox[/{id}]`; gagal = diam, daftar tetap disegarkan.
Future<void> _inboxAction(WidgetRef ref, String method, String path) async {
  try {
    await ref
        .read(apiClientProvider)
        .dio
        .request<void>(path, options: Options(method: method));
  } catch (_) {}
  ref.invalidate(inboxProvider);
}

Widget _swipeBg(Alignment a) => Container(
  color: const Color(0xFFB42318),
  alignment: a,
  padding: const EdgeInsets.symmetric(horizontal: 20),
  child: const Icon(Icons.delete, color: Colors.white),
);

class _InboxSheet extends ConsumerStatefulWidget {
  const _InboxSheet();

  @override
  ConsumerState<_InboxSheet> createState() => _InboxSheetState();
}

class _InboxSheetState extends ConsumerState<_InboxSheet> {
  // Dihapus secara optimis: Dismissible harus langsung lepas dari pohon, tanpa menunggu server.
  final _gone = <String>{};

  void _delete(InboxItem it) {
    setState(() => _gone.add(it.id));
    _inboxAction(ref, 'DELETE', '/push/inbox/${it.id}');
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final items = [
      for (final e
          in ref.watch(inboxProvider).asData?.value.items ??
              const <InboxItem>[])
        if (!_gone.contains(e.id)) e,
    ];
    return SafeArea(
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxHeight: MediaQuery.sizeOf(context).height * 0.7,
        ),
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Text(
                      l.notifTitle,
                      style: Theme.of(context).textTheme.titleMedium,
                    ),
                  ),
                  if (items.isNotEmpty)
                    TextButton.icon(
                      icon: const Icon(Icons.delete_sweep_outlined, size: 18),
                      label: Text(l.notifClear),
                      onPressed: () {
                        setState(() => _gone.addAll(items.map((e) => e.id)));
                        _inboxAction(ref, 'DELETE', '/push/inbox');
                      },
                    ),
                ],
              ),
              const SizedBox(height: 8),
              if (items.isEmpty)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 24),
                  child: Center(
                    child: Text(
                      l.notifEmpty,
                      style: TextStyle(color: pal.textTertiary),
                    ),
                  ),
                )
              else
                Flexible(
                  child: ListView.separated(
                    shrinkWrap: true,
                    itemCount: items.length,
                    separatorBuilder: (_, _) => const Divider(height: 1),
                    itemBuilder: (_, i) {
                      final it = items[i];
                      final (Color c, IconData ic) = switch (it.severity) {
                        'alert' => (const Color(0xFFB42318), Icons.error),
                        'warning' => (
                          const Color(0xFF8A5A00),
                          Icons.warning_amber,
                        ),
                        _ => (const Color(0xFF175CD3), Icons.info),
                      };
                      final tile = ListTile(
                        contentPadding: EdgeInsets.zero,
                        leading: Icon(ic, color: c),
                        title: Text(
                          it.title,
                          style: TextStyle(
                            fontWeight: it.unread
                                ? FontWeight.w800
                                : FontWeight.w500,
                          ),
                        ),
                        subtitle: Text(
                          [
                            it.body,
                            if (it.createdAt != null)
                              DateFormat('d MMM HH:mm').format(it.createdAt!),
                          ].join('\n'),
                        ),
                        isThreeLine: true,
                        trailing: it.unread
                            ? Icon(Icons.circle, size: 10, color: c)
                            : null,
                      );
                      return Dismissible(
                        key: ValueKey(it.id),
                        onDismissed: (_) => _delete(it),
                        background: _swipeBg(Alignment.centerLeft),
                        secondaryBackground: _swipeBg(Alignment.centerRight),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            tile,
                            Padding(
                              padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
                              child: Row(
                                children: [
                                  Expanded(
                                    child: OutlinedButton.icon(
                                      icon: const Icon(Icons.done, size: 16),
                                      label: Text(
                                        it.unread
                                            ? l.notifMarkRead
                                            : l.notifRead,
                                      ),
                                      onPressed: it.unread
                                          ? () => _inboxAction(
                                              ref,
                                              'POST',
                                              '/push/inbox/${it.id}/read',
                                            )
                                          : null,
                                    ),
                                  ),
                                  const SizedBox(width: 8),
                                  Expanded(
                                    child: OutlinedButton.icon(
                                      icon: const Icon(
                                        Icons.delete_outline,
                                        size: 16,
                                      ),
                                      label: Text(l.notifDelete),
                                      style: OutlinedButton.styleFrom(
                                        foregroundColor: const Color(
                                          0xFFB42318,
                                        ),
                                        side: const BorderSide(
                                          color: Color(0xFFB42318),
                                        ),
                                      ),
                                      onPressed: () => _delete(it),
                                    ),
                                  ),
                                ],
                              ),
                            ),
                          ],
                        ),
                      );
                    },
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}
