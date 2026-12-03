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

/// Halaman penuh (bukan bottom sheet): masuk dengan fade + geser naik + zoom halus.
Future<void> showInboxSheet(BuildContext context, WidgetRef ref) async {
  await Navigator.of(context).push<void>(
    PageRouteBuilder<void>(
      transitionDuration: const Duration(milliseconds: 380),
      reverseTransitionDuration: const Duration(milliseconds: 260),
      pageBuilder: (_, _, _) => const _InboxPage(),
      transitionsBuilder: (_, anim, _, child) {
        final c = CurvedAnimation(
          parent: anim,
          curve: Curves.easeOutCubic,
          reverseCurve: Curves.easeInCubic,
        );
        return FadeTransition(
          opacity: c,
          child: SlideTransition(
            position: Tween(
              begin: const Offset(0, 0.08),
              end: Offset.zero,
            ).animate(c),
            child: ScaleTransition(
              scale: Tween(begin: 0.97, end: 1.0).animate(c),
              child: child,
            ),
          ),
        );
      },
    ),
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

class _InboxPage extends ConsumerStatefulWidget {
  const _InboxPage();

  @override
  ConsumerState<_InboxPage> createState() => _InboxPageState();
}

class _InboxPageState extends ConsumerState<_InboxPage> {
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
    final unread = items.where((e) => e.unread).length;
    return Scaffold(
      backgroundColor: pal.base,
      appBar: AppBar(
        backgroundColor: pal.base,
        surfaceTintColor: Colors.transparent,
        title: Row(
          children: [
            Text(
              l.notifTitle,
              style: const TextStyle(fontWeight: FontWeight.w800),
            ),
            if (unread > 0) ...[
              const SizedBox(width: 10),
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 9, vertical: 3),
                decoration: BoxDecoration(
                  color: pal.primary,
                  borderRadius: BorderRadius.circular(99),
                ),
                child: Text(
                  '$unread',
                  style: const TextStyle(
                    color: Colors.white,
                    fontSize: 12,
                    fontWeight: FontWeight.w800,
                  ),
                ),
              ),
            ],
          ],
        ),
        actions: [
          if (items.isNotEmpty)
            TextButton.icon(
              icon: const Icon(Icons.delete_sweep_outlined, size: 18),
              label: Text(l.notifClear),
              onPressed: () {
                setState(() => _gone.addAll(items.map((e) => e.id)));
                _inboxAction(ref, 'DELETE', '/push/inbox');
              },
            ),
          const SizedBox(width: 8),
        ],
      ),
      body: AnimatedSwitcher(
        duration: const Duration(milliseconds: 300),
        child: items.isEmpty
            ? _Empty(key: const ValueKey('empty'), text: l.notifEmpty)
            : ListView.builder(
                key: const ValueKey('list'),
                padding: const EdgeInsets.fromLTRB(16, 4, 16, 24),
                itemCount: items.length,
                itemBuilder: (_, i) => _Entrance(
                  key: ValueKey('e${items[i].id}'),
                  index: i,
                  child: _InboxCard(
                    item: items[i],
                    onDelete: () => _delete(items[i]),
                    onRead: () => _inboxAction(
                      ref,
                      'POST',
                      '/push/inbox/${items[i].id}/read',
                    ),
                  ),
                ),
              ),
      ),
    );
  }
}

/// Kartu masuk berurutan: makin ke bawah makin lambat, fade + naik.
class _Entrance extends StatelessWidget {
  const _Entrance({super.key, required this.index, required this.child});
  final int index;
  final Widget child;

  @override
  Widget build(BuildContext context) => TweenAnimationBuilder<double>(
    tween: Tween(begin: 0, end: 1),
    duration: Duration(milliseconds: 380 + (index > 8 ? 8 : index) * 80),
    curve: Curves.easeOutCubic,
    builder: (_, v, c) => Opacity(
      opacity: v,
      child: Transform.translate(offset: Offset(0, 28 * (1 - v)), child: c),
    ),
    child: child,
  );
}

class _Empty extends StatelessWidget {
  const _Empty({super.key, required this.text});
  final String text;

  @override
  Widget build(BuildContext context) {
    final pal = context.pal;
    return Center(
      child: TweenAnimationBuilder<double>(
        tween: Tween(begin: 0, end: 1),
        duration: const Duration(milliseconds: 700),
        curve: Curves.elasticOut,
        builder: (_, v, c) => Opacity(
          opacity: v.clamp(0.0, 1.0),
          child: Transform.scale(scale: v, child: c),
        ),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Container(
              width: 96,
              height: 96,
              decoration: BoxDecoration(
                color: pal.primarySoft,
                shape: BoxShape.circle,
              ),
              child: Icon(
                Icons.notifications_none_rounded,
                size: 46,
                color: pal.primary,
              ),
            ),
            const SizedBox(height: 18),
            Text(text, style: TextStyle(color: pal.textTertiary, fontSize: 15)),
          ],
        ),
      ),
    );
  }
}

class _InboxCard extends StatelessWidget {
  const _InboxCard({
    required this.item,
    required this.onDelete,
    required this.onRead,
  });
  final InboxItem item;
  final VoidCallback onDelete, onRead;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    final (Color fg, Color bg, IconData ic) = switch (item.severity) {
      'alert' => (pal.dangerText, pal.dangerSoft, Icons.error_rounded),
      'warning' => (pal.warningText, pal.warningSoft, Icons.warning_rounded),
      _ => (pal.primary, pal.primarySoft, Icons.notifications_active_rounded),
    };
    final radius = BorderRadius.circular(18);
    return Padding(
      padding: const EdgeInsets.only(bottom: 12),
      child: Dismissible(
        key: ValueKey(item.id),
        onDismissed: (_) => onDelete(),
        background: _swipeBg(pal, Alignment.centerLeft, radius),
        secondaryBackground: _swipeBg(pal, Alignment.centerRight, radius),
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 250),
          decoration: BoxDecoration(
            color: item.unread
                ? pal.surface
                : pal.surface.withValues(alpha: 0.6),
            borderRadius: radius,
            border: Border.all(
              color: item.unread ? fg.withValues(alpha: 0.35) : pal.border,
            ),
            boxShadow: item.unread
                ? [
                    BoxShadow(
                      color: fg.withValues(alpha: 0.12),
                      blurRadius: 14,
                      offset: const Offset(0, 5),
                    ),
                  ]
                : null,
          ),
          child: Material(
            type: MaterialType.transparency,
            child: InkWell(
              borderRadius: radius,
              onTap: item.unread ? onRead : null,
              child: Padding(
                padding: const EdgeInsets.all(14),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Container(
                      width: 44,
                      height: 44,
                      decoration: BoxDecoration(
                        color: bg,
                        borderRadius: BorderRadius.circular(14),
                      ),
                      child: Icon(ic, color: fg, size: 24),
                    ),
                    const SizedBox(width: 12),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Row(
                            children: [
                              Expanded(
                                child: Text(
                                  item.title,
                                  style: TextStyle(
                                    fontSize: 15,
                                    height: 1.25,
                                    color: pal.text,
                                    fontWeight: item.unread
                                        ? FontWeight.w800
                                        : FontWeight.w600,
                                  ),
                                ),
                              ),
                              if (item.unread)
                                Container(
                                  width: 9,
                                  height: 9,
                                  margin: const EdgeInsets.only(left: 8),
                                  decoration: BoxDecoration(
                                    color: fg,
                                    shape: BoxShape.circle,
                                  ),
                                ),
                            ],
                          ),
                          if (item.body.isNotEmpty) ...[
                            const SizedBox(height: 4),
                            Text(
                              item.body,
                              style: TextStyle(
                                fontSize: 13.5,
                                height: 1.4,
                                color: pal.text.withValues(alpha: 0.75),
                              ),
                            ),
                          ],
                          const SizedBox(height: 10),
                          Row(
                            children: [
                              Icon(
                                Icons.schedule_rounded,
                                size: 14,
                                color: pal.textTertiary,
                              ),
                              const SizedBox(width: 4),
                              Expanded(
                                child: Text(
                                  item.createdAt == null
                                      ? ''
                                      : DateFormat('d MMM HH:mm')
                                            .format(item.createdAt!),
                                  style: TextStyle(
                                    fontSize: 12,
                                    color: pal.textTertiary,
                                  ),
                                ),
                              ),
                              IconButton(
                                tooltip: l.notifDelete,
                                visualDensity: VisualDensity.compact,
                                iconSize: 20,
                                color: pal.textTertiary,
                                icon: const Icon(Icons.delete_outline_rounded),
                                onPressed: onDelete,
                              ),
                            ],
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

Widget _swipeBg(AppPalette pal, Alignment a, BorderRadius r) => Container(
  decoration: BoxDecoration(color: pal.danger, borderRadius: r),
  alignment: a,
  padding: const EdgeInsets.symmetric(horizontal: 22),
  child: const Icon(Icons.delete_rounded, color: Colors.white),
);
