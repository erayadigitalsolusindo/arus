import 'dart:io';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../config/app_config.dart';
import 'app_update.dart';

/// Header identitas perangkat untuk server: ID instalasi acak (dibuat native; hilang bila data aplikasi dihapus /
/// dipasang ulang), model, versi OS, dan versi aplikasi. Server memakainya untuk inventaris perangkat dan versi minimum.
final deviceIdentityProvider = FutureProvider<Map<String, String>>((ref) async {
  // `flutter test`: balasan method channel tak datang di zona widget test, sehingga boot sesi menggantung.
  if (Platform.environment.containsKey('FLUTTER_TEST')) return {};
  final plat = ref.read(updaterPlatformProvider);
  final info = await plat.info();
  final dev = await plat.device();
  return {
    if (dev != null) AppConfig.deviceIdHeader: dev.id,
    if (dev != null) AppConfig.deviceModelHeader: dev.model,
    if (dev != null) AppConfig.deviceOsHeader: dev.os,
    if (info != null) AppConfig.appVersionHeader: info.version,
  };
});
