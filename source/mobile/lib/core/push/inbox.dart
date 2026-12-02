import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';

import '../../l10n/gen/app_localizations.dart';
import '../session/session_controller.dart';
import '../theme/app_theme.dart';

/// Notifikasi dari Platform Admin (kotak masuk di server per pengguna): yang terlewat tetap terbaca di sini.
class InboxItem {
  InboxItem(Map<String, dynamic> j)
    : severity = j['severity'] as String? ?? 'info',
      title = j['title'] as String? ?? '',
      body = j['body'] as String? ?? '',
      createdAt = DateTime.tryParse(j['created_at'] as String? ?? '')
          ?.toLocal(),
      unread = j['read_at'] == null;
  final String severity, title, body;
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
  final api = ref.read(apiClientProvider);
  // Yang belum dibaca tetap ditandai selama sheet terbuka; server baru menandai terbaca, lencana disegarkan saat ditutup.
  if (ref.read(inboxUnreadProvider) > 0) {
    try {
      await api.dio.post<void>('/push/inbox/read');
    } catch (_) {}
  }
  if (!context.mounted) return;
  await showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    builder: (_) => const _InboxSheet(),
  );
  ref.invalidate(inboxProvider);
}

class _InboxSheet extends ConsumerWidget {
  const _InboxSheet();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final items =
        ref.watch(inboxProvider).asData?.value.items ?? const <InboxItem>[];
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
              Text(
                l.notifTitle,
                style: Theme.of(context).textTheme.titleMedium,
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
                      return ListTile(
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
