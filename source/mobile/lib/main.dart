import 'package:firebase_core/firebase_core.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'app.dart';
import 'core/config/server_url.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  try {
    await Firebase.initializeApp(); // konfigurasi dari google-services.json; gagal = push mati, aplikasi tetap jalan
  } catch (_) {}
  final savedUrl = await loadSavedServerUrl();
  runApp(
    ProviderScope(
      overrides: [initialServerUrlProvider.overrideWithValue(savedUrl)],
      child: const ArusApp(),
    ),
  );
}
