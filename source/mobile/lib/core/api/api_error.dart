import 'package:dio/dio.dart';

import '../../l10n/gen/app_localizations.dart';

/// Galat dari API ({"error":{"code","message","fields","retry_after","attempts_left"}}) atau jaringan.
/// Teks untuk pengguna selalu dari kamus l10n lewat [ApiError.message]; `serverMessage` hanya untuk log.
class ApiError implements Exception {
  ApiError({
    required this.code,
    this.status = 0,
    this.serverMessage = '',
    this.fields = const {},
    this.retryAfter = 0,
    this.attemptsLeft = 0,
  });

  /// Kode stabil dari server (INVALID_CREDENTIALS, SHIFT_REQUIRED, ...) atau NETWORK / TIMEOUT / UNKNOWN (klien).
  final String code;
  final int status;
  final String serverMessage;
  final Map<String, String> fields;
  final int retryAfter;
  final int attemptsLeft;

  bool get isNetwork => code == 'NETWORK' || code == 'TIMEOUT';

  /// Belum pasti sampai: permintaan mungkin sudah atau belum dicatat server, jadi wajib diulang dengan kunci yang sama.
  bool get isUncertain => isNetwork || status >= 500 || status == 0;

  factory ApiError.fromDio(DioException e) {
    switch (e.type) {
      case DioExceptionType.connectionTimeout:
      case DioExceptionType.sendTimeout:
      case DioExceptionType.receiveTimeout:
        return ApiError(code: 'TIMEOUT');
      case DioExceptionType.connectionError:
        return ApiError(code: 'NETWORK');
      default:
        break;
    }
    final res = e.response;
    final data = res?.data;
    if (data is Map && data['error'] is Map) {
      final err = data['error'] as Map;
      final fields = <String, String>{};
      if (err['fields'] is Map) {
        (err['fields'] as Map).forEach((k, v) => fields['$k'] = '$v');
      }
      return ApiError(
        code: '${err['code'] ?? 'UNKNOWN'}',
        status: res?.statusCode ?? 0,
        serverMessage: '${err['message'] ?? ''}',
        fields: fields,
        retryAfter: (err['retry_after'] as num?)?.toInt() ?? 0,
        attemptsLeft: (err['attempts_left'] as num?)?.toInt() ?? 0,
      );
    }
    return ApiError(
      code: res == null ? 'NETWORK' : 'UNKNOWN',
      status: res?.statusCode ?? 0,
    );
  }

  /// Pesan untuk pengguna dalam bahasa aktif. Kode yang belum punya terjemahan jatuh ke pesan umum.
  String message(AppLocalizations l) {
    switch (code) {
      case 'NETWORK':
        return l.errorNetwork;
      case 'TIMEOUT':
        return l.errorTimeout;
      case 'INVALID_CREDENTIALS':
        return attemptsLeft > 0
            ? l.errorInvalidCredentialsLeft(attemptsLeft)
            : l.errorInvalidCredentials;
      case 'ACCOUNT_DISABLED':
        return l.errorAccountDisabled;
      case 'NO_OUTLET':
        return l.errorNoOutlet;
      case 'ACCOUNT_LOCKED':
        return l.errorAccountLocked((retryAfter / 60).ceil().clamp(1, 1 << 30));
      case 'MFA_CODE_INVALID':
        return attemptsLeft > 0
            ? l.errorMfaCodeInvalidLeft(attemptsLeft)
            : l.errorMfaCodeInvalid;
      case 'MFA_TOKEN_INVALID':
        return l.errorMfaTokenInvalid;
      case 'GOOGLE_NOT_REGISTERED':
        return l.errorGoogleNotRegistered;
      case 'GOOGLE_INVALID_TOKEN':
        return l.errorGoogleInvalidToken;
      case 'GOOGLE_EMAIL_UNVERIFIED':
        return l.errorGoogleEmailUnverified;
      case 'GOOGLE_LINKED':
        return l.errorGoogleLinked;
      case 'GOOGLE_DISABLED':
        return l.errorGoogleDisabled;
      case 'ERAYA_NOT_REGISTERED':
        return l.errorErayaNotRegistered;
      case 'ERAYA_INVALID_TOKEN':
        return l.errorErayaInvalidToken;
      case 'ERAYA_EMAIL_UNVERIFIED':
        return l.errorErayaEmailUnverified;
      case 'ERAYA_LINKED':
        return l.errorErayaLinked;
      case 'ERAYA_DISABLED':
        return l.errorErayaDisabled;
      case 'EMAIL_TAKEN':
        return l.errorEmailTaken;
      case 'RATE_LIMITED':
        return l.errorRateLimited;
      case 'UNAVAILABLE':
        return l.errorUnavailable;
      case 'SESSION_INVALID':
        return l.errorSessionInvalid;
      case 'OUTBOX_PENDING':
        return l.errorOutboxPending;
      case 'SHIFT_REQUIRED':
        return l.errorShiftRequired;
      case 'STOCK_INSUFFICIENT':
        return l.errorStockInsufficient;
      case 'CREDIT_LIMIT_EXCEEDED':
        return l.errorCreditLimit;
      case 'VALIDATION':
        // Galat baris menu (lines.N.options / lines.N) lebih berguna daripada pesan isian umum.
        if (fields.containsValue('SOLD_OUT')) return l.fnbSoldOut;
        if (fields.containsValue('OPTION_UNAVAILABLE')) {
          return l.errorOptionUnavailable;
        }
        if (fields.containsValue('OPTION_REQUIRED') ||
            fields.containsValue('OPTION_TOO_MANY')) {
          return l.errorOptionRequired;
        }
        return l.errorValidation;
      case 'FNB_DISABLED':
        return l.errorFnbDisabled;
      case 'ORDER_CLOSED':
        return l.errorOrderClosed;
      case 'ORDER_CHANGED':
        return l.errorOrderChanged;
      case 'ORDER_PARTLY_PAID':
        return l.errorOrderPartlyPaid;
      case 'ORDER_LINE_PAID':
        return l.errorOrderLinePaid;
      case 'TABLE_OCCUPIED':
        return l.errorTableOccupied;
      case 'TABLE_UNAVAILABLE':
        return l.errorTableUnavailable;
      case 'FORBIDDEN':
      case 'OUTLET_FORBIDDEN':
        return l.errorForbidden;
      case 'IDEMPOTENCY_MISMATCH':
        return l.errorIdempotencyMismatch;
      case 'ERAPAY_DISABLED':
        return l.errorEraDisabled;
      case 'ERAPAY_NOT_CONFIGURED':
        return l.errorEraNotConfigured;
      case 'QRIS_INVALID':
        return l.errorQrisInvalid;
      case 'ERAPAY_REJECTED':
        return l.errorEraRejected;
      case 'ERAPAY_UNAVAILABLE':
        return l.errorEraUnavailable;
      case 'METHOD_INACTIVE':
        return l.errorMethodInactive;
      case 'PIN_REQUIRED':
        return l.errorPinRequired;
      case 'INVALID_PIN':
        return l.errorInvalidPin;
      case 'PIN_LOCKED':
        return l.errorPinLocked;
      case 'SHIFT_RECAP_CHANGED':
        return l.errorShiftRecapChanged;
      case 'SHIFT_DIFF_NOTE_REQUIRED':
        return l.errorShiftDiffNote;
      case 'SHIFT_CLOSED':
        return l.errorShiftClosed;
      case 'SHIFT_ALREADY_OPEN':
        return l.errorShiftAlreadyOpen;
      case 'NO_CASH_METHOD':
        return l.errorNoCashMethod;
      case 'PURCHASE_NOT_EDITABLE':
        return l.errorPurchaseNotEditable;
      case 'PURCHASE_HAS_RETURNS':
        return l.errorPurchaseHasReturns;
      case 'ITEM_UNAVAILABLE':
        return l.errorItemUnavailable;
      case 'CODE_TAKEN':
        return l.errorCodeTaken;
      case 'EDIT_WINDOW_CLOSED':
        return l.errorEditWindowClosed;
      case 'PLAN_TX_LIMIT_REACHED':
        return l.errorPlanTxLimit;
      case 'PLAN_ITEM_LIMIT_REACHED':
        return l.errorPlanItemLimit;
      case 'PLAN_USER_LIMIT_REACHED':
        return l.errorPlanUserLimit;
      case 'INTERNAL':
        return l.errorInternal;
      default:
        // Kode tanpa terjemahan: tampilkan pesan server bila ada (mis. PARTNER_PAYMENT_DISABLED), bukan pesan umum.
        return serverMessage.isNotEmpty ? serverMessage : l.errorUnknown;
    }
  }

  @override
  String toString() => 'ApiError($code, status=$status)';
}
