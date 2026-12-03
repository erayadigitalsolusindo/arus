import 'dart:io';

import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:image_picker/image_picker.dart';
import 'package:mobile_scanner/mobile_scanner.dart';
import 'package:qr_flutter/qr_flutter.dart';

import '../../l10n/gen/app_localizations.dart';
import '../api/api_error.dart';
import '../session/session_controller.dart';
import '../theme/app_theme.dart';

/// QRIS statis toko di QRISGate (EraPay). [active] = jalur pembayaran toko sekarang ke QRISGate; selain itu kartunya
/// disembunyikan. Gagal memuat (bukan Owner, belum tertaut, EraPay tak terjangkau) juga berarti tidak aktif.
class QrisToko {
  const QrisToko({
    this.active = false,
    this.hasQris = false,
    this.name = '',
    this.payload = '',
    this.listenerSeenAt,
  });

  final bool active;
  final bool hasQris;
  final String name;
  final String payload;

  /// Terakhir EraPay menerima denyut dari app Listener; null = belum pernah (atau Listener/EraPay versi lama).
  final DateTime? listenerSeenAt;
}

final qrisTokoProvider = FutureProvider.autoDispose<QrisToko>((ref) async {
  try {
    final r = await ref
        .read(apiClientProvider)
        .dio
        .get<Map<String, dynamic>>('/ecosystem/erapay/qris');
    final j = r.data ?? const {};
    return QrisToko(
      active: j['active'] == true,
      hasQris: j['has_qris'] == true,
      name: '${j['qris_name'] ?? ''}',
      payload: '${j['qris_payload'] ?? ''}',
      listenerSeenAt: DateTime.tryParse('${j['listener_seen_at'] ?? ''}'),
    );
  } on DioException {
    return const QrisToko();
  }
});

/// Kartu di dialog pengaturan; kosong bila jalur pembayaran toko bukan QRISGate.
class QrisTokoTile extends ConsumerWidget {
  const QrisTokoTile({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final q = ref.watch(qrisTokoProvider).value;
    if (q == null || !q.active) return const SizedBox.shrink();
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Material(
        color: pal.primarySoft,
        borderRadius: BorderRadius.circular(12),
        child: ListTile(
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(12),
          ),
          leading: Icon(Icons.qr_code_2, color: pal.primary),
          title: Text(
            l.qrisTokoTitle,
            style: const TextStyle(fontWeight: FontWeight.w700),
          ),
          subtitle: Text(
            q.hasQris ? q.name : l.qrisTokoNone,
            style: TextStyle(fontSize: 12, color: pal.textTertiary),
          ),
          onTap: () => showDialog<void>(
            context: context,
            builder: (_) => _QrisDialog(initial: q),
          ),
        ),
      ),
    );
  }
}

class _QrisDialog extends ConsumerStatefulWidget {
  const _QrisDialog({required this.initial});

  final QrisToko initial;

  @override
  ConsumerState<_QrisDialog> createState() => _QrisDialogState();
}

class _QrisDialogState extends ConsumerState<_QrisDialog> {
  late QrisToko _q = widget.initial;
  bool _busy = false;

  /// Bukti berhasil: gambar yang baru diunggah (bila lewat unggah) dan QR yang kini tersimpan di server.
  String? _pendingPath;
  String? _proofPath;
  bool _justSaved = false;

  Future<void> _replace(String payload) async {
    final l = AppLocalizations.of(context);
    final messenger = ScaffoldMessenger.of(context);
    final ok = await showDialog<bool>(
      context: context,
      builder: (c) => AlertDialog(
        title: Text(l.qrisTokoConfirmTitle),
        content: Text(l.qrisTokoConfirmBody),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(c, false),
            child: Text(l.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(c, true),
            child: Text(l.qrisTokoConfirmYes),
          ),
        ],
      ),
    );
    if (ok != true) return;
    setState(() => _busy = true);
    try {
      await ref
          .read(apiClientProvider)
          .dio
          .put<Map<String, dynamic>>(
            '/ecosystem/erapay/qris',
            data: {'payload': payload},
          );
      ref.invalidate(qrisTokoProvider);
      final fresh = await ref.read(qrisTokoProvider.future);
      if (!mounted) return;
      setState(() {
        _q = fresh;
        _justSaved = true;
        _proofPath = _pendingPath;
      });
      messenger.showSnackBar(SnackBar(content: Text(l.qrisTokoSaved)));
    } on DioException catch (e) {
      messenger.showSnackBar(
        SnackBar(content: Text(ApiError.fromDio(e).message(l))),
      );
    } finally {
      _pendingPath = null;
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _scan() async {
    final code = await Navigator.of(context).push<String>(
      MaterialPageRoute(
        fullscreenDialog: true,
        builder: (_) => const _QrisScanPage(),
      ),
    );
    if (code != null && code.isNotEmpty) await _replace(code);
  }

  /// Unggah gambar QRIS dari galeri: QR di gambar dibaca di HP (gambar tidak dikirim ke server); isinya divalidasi server.
  Future<void> _upload() async {
    final l = AppLocalizations.of(context);
    final messenger = ScaffoldMessenger.of(context);
    final f = await ImagePicker().pickImage(source: ImageSource.gallery);
    if (f == null) return;
    final scanner = MobileScannerController(
      formats: const [BarcodeFormat.qrCode],
    );
    String code = '';
    try {
      final cap = await scanner.analyzeImage(
        f.path,
        formats: const [BarcodeFormat.qrCode],
      );
      code =
          cap?.barcodes
              .map((b) => b.rawValue?.trim() ?? '')
              .firstWhere((v) => v.isNotEmpty, orElse: () => '') ??
          '';
    } on Object {
      code = '';
    } finally {
      await scanner.dispose();
    }
    if (code.isEmpty) {
      messenger.showSnackBar(SnackBar(content: Text(l.qrisTokoUploadFail)));
      return;
    }
    _pendingPath = f.path;
    if (mounted) await _replace(code);
  }

  Future<void> _paste() async {
    final l = AppLocalizations.of(context);
    final c = TextEditingController(
      text: (await Clipboard.getData(Clipboard.kTextPlain))?.text?.trim() ?? '',
    );
    if (!mounted) return;
    final text = await showDialog<String>(
      context: context,
      builder: (d) => AlertDialog(
        title: Text(l.qrisTokoPasteTitle),
        content: TextField(
          controller: c,
          maxLines: 4,
          autofocus: true,
          decoration: InputDecoration(hintText: l.qrisTokoPasteHint),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(d),
            child: Text(l.commonCancel),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(d, c.text.trim()),
            child: Text(l.commonSave),
          ),
        ],
      ),
    );
    c.dispose();
    if (text != null && text.isNotEmpty) await _replace(text);
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final pal = context.pal;
    return AlertDialog(
      scrollable: true,
      title: Text(l.qrisTokoTitle),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (_justSaved)
            Container(
              width: double.infinity,
              margin: const EdgeInsets.only(bottom: 10),
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: pal.success.withValues(alpha: 0.12),
                borderRadius: BorderRadius.circular(10),
              ),
              child: Column(
                children: [
                  Row(
                    children: [
                      Icon(Icons.check_circle, color: pal.success),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          '${l.qrisTokoSaved}: ${_q.name}',
                          style: TextStyle(
                            color: pal.success,
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                      ),
                    ],
                  ),
                  if (_proofPath != null) ...[
                    const SizedBox(height: 8),
                    Text(
                      l.qrisTokoUploadedLabel,
                      style: TextStyle(fontSize: 11, color: pal.textTertiary),
                    ),
                    const SizedBox(height: 4),
                    ClipRRect(
                      borderRadius: BorderRadius.circular(8),
                      child: Image.file(
                        File(_proofPath!),
                        height: 150,
                        fit: BoxFit.contain,
                        errorBuilder: (_, _, _) => const SizedBox.shrink(),
                      ),
                    ),
                  ],
                ],
              ),
            ),
          if (_q.hasQris) ...[
            if (_justSaved)
              Padding(
                padding: const EdgeInsets.only(bottom: 4),
                child: Text(
                  l.qrisTokoSavedLabel,
                  style: TextStyle(fontSize: 11, color: pal.textTertiary),
                ),
              ),
            Container(
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color:
                    Colors.white, // QR harus kontras tinggi di tema gelap juga
                borderRadius: BorderRadius.circular(10),
              ),
              child: QrImageView(
                data: _q.payload,
                size: 220,
                backgroundColor: Colors.white,
                errorCorrectionLevel: QrErrorCorrectLevel.M,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              _q.name,
              textAlign: TextAlign.center,
              style: const TextStyle(fontWeight: FontWeight.w700),
            ),
          ] else
            Text(l.qrisTokoNone, textAlign: TextAlign.center),
          const SizedBox(height: 8),
          Text(
            l.qrisTokoHint,
            textAlign: TextAlign.center,
            style: TextStyle(fontSize: 12, color: pal.textTertiary),
          ),
          const SizedBox(height: 12),
          FilledButton.icon(
            onPressed: _busy ? null : _scan,
            icon: const Icon(Icons.qr_code_scanner),
            label: Text(l.qrisTokoScan),
          ),
          OutlinedButton.icon(
            onPressed: _busy ? null : _upload,
            icon: const Icon(Icons.image_outlined),
            label: Text(l.qrisTokoUpload),
          ),
          TextButton.icon(
            onPressed: _busy ? null : _paste,
            icon: const Icon(Icons.content_paste),
            label: Text(l.qrisTokoPaste),
          ),
          if (_busy) const LinearProgressIndicator(),
        ],
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.pop(context),
          child: Text(l.textSizeDone),
        ),
      ],
    );
  }
}

/// Pemindai satu QR: menutup dengan teks QRIS begitu terbaca. Validasi ada di server (CRC, QRIS statis, tanpa nominal).
class _QrisScanPage extends StatefulWidget {
  const _QrisScanPage();

  @override
  State<_QrisScanPage> createState() => _QrisScanPageState();
}

class _QrisScanPageState extends State<_QrisScanPage> {
  final _controller = MobileScannerController(
    formats: const [BarcodeFormat.qrCode],
    detectionSpeed: DetectionSpeed.noDuplicates,
  );
  bool _done = false;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(l.qrisTokoScan)),
      body: MobileScanner(
        controller: _controller,
        onDetect: (capture) {
          if (_done) return;
          final code = capture.barcodes
              .map((b) => b.rawValue?.trim() ?? '')
              .firstWhere((v) => v.isNotEmpty, orElse: () => '');
          if (code.isEmpty) return;
          _done = true;
          Navigator.pop(context, code);
        },
        errorBuilder: (context, error) => Center(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Text(
              error.errorCode == MobileScannerErrorCode.permissionDenied
                  ? l.scanPermissionDenied
                  : l.scanCameraError,
              textAlign: TextAlign.center,
            ),
          ),
        ),
      ),
    );
  }
}
