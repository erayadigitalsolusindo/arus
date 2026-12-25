import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_localizations/flutter_localizations.dart';
import 'package:intl/intl.dart' as intl;

import 'app_localizations_en.dart';
import 'app_localizations_id.dart';
import 'app_localizations_ja.dart';

// ignore_for_file: type=lint

/// Callers can lookup localized strings with an instance of AppLocalizations
/// returned by `AppLocalizations.of(context)`.
///
/// Applications need to include `AppLocalizations.delegate()` in their app's
/// `localizationDelegates` list, and the locales they support in the app's
/// `supportedLocales` list. For example:
///
/// ```dart
/// import 'gen/app_localizations.dart';
///
/// return MaterialApp(
///   localizationsDelegates: AppLocalizations.localizationsDelegates,
///   supportedLocales: AppLocalizations.supportedLocales,
///   home: MyApplicationHome(),
/// );
/// ```
///
/// ## Update pubspec.yaml
///
/// Please make sure to update your pubspec.yaml to include the following
/// packages:
///
/// ```yaml
/// dependencies:
///   # Internationalization support.
///   flutter_localizations:
///     sdk: flutter
///   intl: any # Use the pinned version from flutter_localizations
///
///   # Rest of dependencies
/// ```
///
/// ## iOS Applications
///
/// iOS applications define key application metadata, including supported
/// locales, in an Info.plist file that is built into the application bundle.
/// To configure the locales supported by your app, you’ll need to edit this
/// file.
///
/// First, open your project’s ios/Runner.xcworkspace Xcode workspace file.
/// Then, in the Project Navigator, open the Info.plist file under the Runner
/// project’s Runner folder.
///
/// Next, select the Information Property List item, select Add Item from the
/// Editor menu, then select Localizations from the pop-up menu.
///
/// Select and expand the newly-created Localizations item then, for each
/// locale your application supports, add a new item and select the locale
/// you wish to add from the pop-up menu in the Value field. This list should
/// be consistent with the languages listed in the AppLocalizations.supportedLocales
/// property.
abstract class AppLocalizations {
  AppLocalizations(String locale)
    : localeName = intl.Intl.canonicalizedLocale(locale.toString());

  final String localeName;

  static AppLocalizations of(BuildContext context) {
    return Localizations.of<AppLocalizations>(context, AppLocalizations)!;
  }

  static const LocalizationsDelegate<AppLocalizations> delegate =
      _AppLocalizationsDelegate();

  /// A list of this localizations delegate along with the default localizations
  /// delegates.
  ///
  /// Returns a list of localizations delegates containing this delegate along with
  /// GlobalMaterialLocalizations.delegate, GlobalCupertinoLocalizations.delegate,
  /// and GlobalWidgetsLocalizations.delegate.
  ///
  /// Additional delegates can be added by appending to this list in
  /// MaterialApp. This list does not have to be used at all if a custom list
  /// of delegates is preferred or required.
  static const List<LocalizationsDelegate<dynamic>> localizationsDelegates =
      <LocalizationsDelegate<dynamic>>[
        delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
      ];

  /// A list of this localizations delegate's supported locales.
  static const List<Locale> supportedLocales = <Locale>[
    Locale('en'),
    Locale('id'),
    Locale('ja'),
  ];

  /// No description provided for @appName.
  ///
  /// In id, this message translates to:
  /// **'ARUS'**
  String get appName;

  /// No description provided for @loginTitleLine1.
  ///
  /// In id, this message translates to:
  /// **'Akses Kasir'**
  String get loginTitleLine1;

  /// No description provided for @loginTitleLine2.
  ///
  /// In id, this message translates to:
  /// **'ARUS (Aciraba Upgrade System)'**
  String get loginTitleLine2;

  /// No description provided for @loginSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Masuk untuk melanjutkan ke ruang kerja Anda'**
  String get loginSubtitle;

  /// No description provided for @loginEmail.
  ///
  /// In id, this message translates to:
  /// **'Alamat email'**
  String get loginEmail;

  /// No description provided for @loginEmailHint.
  ///
  /// In id, this message translates to:
  /// **'anda@perusahaan.com'**
  String get loginEmailHint;

  /// No description provided for @loginPassword.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi'**
  String get loginPassword;

  /// No description provided for @loginShowPassword.
  ///
  /// In id, this message translates to:
  /// **'Tampilkan kata sandi'**
  String get loginShowPassword;

  /// No description provided for @loginHidePassword.
  ///
  /// In id, this message translates to:
  /// **'Sembunyikan kata sandi'**
  String get loginHidePassword;

  /// No description provided for @loginRemember.
  ///
  /// In id, this message translates to:
  /// **'Tetap masuk'**
  String get loginRemember;

  /// No description provided for @loginSubmit.
  ///
  /// In id, this message translates to:
  /// **'Masuk'**
  String get loginSubmit;

  /// No description provided for @loginEmailRequired.
  ///
  /// In id, this message translates to:
  /// **'Email wajib diisi.'**
  String get loginEmailRequired;

  /// No description provided for @loginEmailInvalid.
  ///
  /// In id, this message translates to:
  /// **'Format email tidak valid.'**
  String get loginEmailInvalid;

  /// No description provided for @loginPasswordRequired.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi wajib diisi.'**
  String get loginPasswordRequired;

  /// No description provided for @loginServer.
  ///
  /// In id, this message translates to:
  /// **'Server'**
  String get loginServer;

  /// No description provided for @logout.
  ///
  /// In id, this message translates to:
  /// **'Keluar'**
  String get logout;

  /// No description provided for @homeWelcome.
  ///
  /// In id, this message translates to:
  /// **'Selamat datang, {name}'**
  String homeWelcome(String name);

  /// No description provided for @homeOutlet.
  ///
  /// In id, this message translates to:
  /// **'Outlet aktif'**
  String get homeOutlet;

  /// No description provided for @homeTenant.
  ///
  /// In id, this message translates to:
  /// **'Bisnis'**
  String get homeTenant;

  /// No description provided for @homeComingSoon.
  ///
  /// In id, this message translates to:
  /// **'Layar kasir sedang disiapkan.'**
  String get homeComingSoon;

  /// No description provided for @errorNetwork.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat terhubung ke server.'**
  String get errorNetwork;

  /// No description provided for @errorTimeout.
  ///
  /// In id, this message translates to:
  /// **'Server tidak menjawab. Coba lagi.'**
  String get errorTimeout;

  /// No description provided for @errorUnknown.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan. Coba lagi.'**
  String get errorUnknown;

  /// No description provided for @errorInvalidCredentials.
  ///
  /// In id, this message translates to:
  /// **'Email atau password salah.'**
  String get errorInvalidCredentials;

  /// No description provided for @errorInvalidCredentialsLeft.
  ///
  /// In id, this message translates to:
  /// **'Email atau password salah. Sisa {count} percobaan sebelum akun dikunci sementara.'**
  String errorInvalidCredentialsLeft(int count);

  /// No description provided for @errorAccountDisabled.
  ///
  /// In id, this message translates to:
  /// **'Akun Anda dinonaktifkan. Hubungi administrator.'**
  String get errorAccountDisabled;

  /// No description provided for @errorNoOutlet.
  ///
  /// In id, this message translates to:
  /// **'Akun Anda belum memiliki outlet aktif. Hubungi administrator.'**
  String get errorNoOutlet;

  /// No description provided for @errorAccountLocked.
  ///
  /// In id, this message translates to:
  /// **'Terlalu banyak percobaan gagal. Coba lagi dalam {minutes} menit.'**
  String errorAccountLocked(int minutes);

  /// No description provided for @errorRateLimited.
  ///
  /// In id, this message translates to:
  /// **'Terlalu banyak percobaan. Coba lagi beberapa saat lagi.'**
  String get errorRateLimited;

  /// No description provided for @errorUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Layanan sementara tidak tersedia. Coba lagi nanti.'**
  String get errorUnavailable;

  /// No description provided for @errorInternal.
  ///
  /// In id, this message translates to:
  /// **'Terjadi kesalahan pada server.'**
  String get errorInternal;

  /// No description provided for @errorSessionInvalid.
  ///
  /// In id, this message translates to:
  /// **'Sesi berakhir. Silakan masuk kembali.'**
  String get errorSessionInvalid;

  /// No description provided for @themeSystem.
  ///
  /// In id, this message translates to:
  /// **'Ikut sistem'**
  String get themeSystem;

  /// No description provided for @themeLight.
  ///
  /// In id, this message translates to:
  /// **'Terang'**
  String get themeLight;

  /// No description provided for @themeDark.
  ///
  /// In id, this message translates to:
  /// **'Gelap'**
  String get themeDark;

  /// No description provided for @textSizeTooltip.
  ///
  /// In id, this message translates to:
  /// **'Ukuran teks'**
  String get textSizeTooltip;

  /// No description provided for @textSizeTitle.
  ///
  /// In id, this message translates to:
  /// **'Ukuran teks'**
  String get textSizeTitle;

  /// No description provided for @textSizeSample.
  ///
  /// In id, this message translates to:
  /// **'Contoh teks: Kopi susu Rp 18.000'**
  String get textSizeSample;

  /// No description provided for @textSizeDecrease.
  ///
  /// In id, this message translates to:
  /// **'Perkecil'**
  String get textSizeDecrease;

  /// No description provided for @textSizeIncrease.
  ///
  /// In id, this message translates to:
  /// **'Perbesar'**
  String get textSizeIncrease;

  /// No description provided for @textSizeReset.
  ///
  /// In id, this message translates to:
  /// **'Atur ulang'**
  String get textSizeReset;

  /// No description provided for @textSizeDone.
  ///
  /// In id, this message translates to:
  /// **'Selesai'**
  String get textSizeDone;

  /// No description provided for @themeTooltip.
  ///
  /// In id, this message translates to:
  /// **'Tampilan: {mode}'**
  String themeTooltip(String mode);

  /// No description provided for @posTitle.
  ///
  /// In id, this message translates to:
  /// **'Kasir'**
  String get posTitle;

  /// No description provided for @posSearchHint.
  ///
  /// In id, this message translates to:
  /// **'Cari nama, kode, atau barcode'**
  String get posSearchHint;

  /// No description provided for @posSearchEmpty.
  ///
  /// In id, this message translates to:
  /// **'Barang tidak ditemukan.'**
  String get posSearchEmpty;

  /// No description provided for @posCartTitle.
  ///
  /// In id, this message translates to:
  /// **'Keranjang'**
  String get posCartTitle;

  /// No description provided for @posItemsCount.
  ///
  /// In id, this message translates to:
  /// **'{count} barang'**
  String posItemsCount(int count);

  /// No description provided for @posSubtotal.
  ///
  /// In id, this message translates to:
  /// **'Subtotal'**
  String get posSubtotal;

  /// No description provided for @posDiscount.
  ///
  /// In id, this message translates to:
  /// **'Potongan'**
  String get posDiscount;

  /// No description provided for @posTaxLine.
  ///
  /// In id, this message translates to:
  /// **'Pajak'**
  String get posTaxLine;

  /// No description provided for @posOtherCost.
  ///
  /// In id, this message translates to:
  /// **'Biaya lain'**
  String get posOtherCost;

  /// No description provided for @posTotal.
  ///
  /// In id, this message translates to:
  /// **'Total'**
  String get posTotal;

  /// No description provided for @posConfirm.
  ///
  /// In id, this message translates to:
  /// **'Bayar'**
  String get posConfirm;

  /// No description provided for @posViewCart.
  ///
  /// In id, this message translates to:
  /// **'Lihat Keranjang'**
  String get posViewCart;

  /// No description provided for @posPay.
  ///
  /// In id, this message translates to:
  /// **'Bayar'**
  String get posPay;

  /// No description provided for @posTaxToggle.
  ///
  /// In id, this message translates to:
  /// **'Hitung pajak'**
  String get posTaxToggle;

  /// No description provided for @posClearCart.
  ///
  /// In id, this message translates to:
  /// **'Kosongkan keranjang'**
  String get posClearCart;

  /// No description provided for @posClearCartAsk.
  ///
  /// In id, this message translates to:
  /// **'Kosongkan keranjang?'**
  String get posClearCartAsk;

  /// No description provided for @posClearCartAskBody.
  ///
  /// In id, this message translates to:
  /// **'Semua barang di keranjang akan dihapus dan tidak bisa dikembalikan.'**
  String get posClearCartAskBody;

  /// No description provided for @posClearCartYes.
  ///
  /// In id, this message translates to:
  /// **'Ya, kosongkan'**
  String get posClearCartYes;

  /// No description provided for @posClearCartNo.
  ///
  /// In id, this message translates to:
  /// **'Batal'**
  String get posClearCartNo;

  /// No description provided for @posInCart.
  ///
  /// In id, this message translates to:
  /// **'Beli: {qty} {unit}'**
  String posInCart(String qty, String unit);

  /// No description provided for @posAddedToCart.
  ///
  /// In id, this message translates to:
  /// **'Ditambahkan'**
  String get posAddedToCart;

  /// No description provided for @posQtyAdd.
  ///
  /// In id, this message translates to:
  /// **'Tambah ke keranjang'**
  String get posQtyAdd;

  /// No description provided for @posRemoveLine.
  ///
  /// In id, this message translates to:
  /// **'Hapus'**
  String get posRemoveLine;

  /// No description provided for @posStock.
  ///
  /// In id, this message translates to:
  /// **'Stok {qty}'**
  String posStock(String qty);

  /// No description provided for @posStockShort.
  ///
  /// In id, this message translates to:
  /// **'Stok kurang (tersedia {qty})'**
  String posStockShort(String qty);

  /// No description provided for @posBelowCost.
  ///
  /// In id, this message translates to:
  /// **'Harga di bawah HPP'**
  String get posBelowCost;

  /// No description provided for @posQuoteFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghitung total.'**
  String get posQuoteFailed;

  /// No description provided for @posPanelOutlet.
  ///
  /// In id, this message translates to:
  /// **'Outlet'**
  String get posPanelOutlet;

  /// No description provided for @posPanelCashier.
  ///
  /// In id, this message translates to:
  /// **'Kasir'**
  String get posPanelCashier;

  /// No description provided for @posPanelBusiness.
  ///
  /// In id, this message translates to:
  /// **'Bisnis'**
  String get posPanelBusiness;

  /// No description provided for @posPanelShift.
  ///
  /// In id, this message translates to:
  /// **'Shift'**
  String get posPanelShift;

  /// No description provided for @posPanelToggle.
  ///
  /// In id, this message translates to:
  /// **'Info outlet'**
  String get posPanelToggle;

  /// No description provided for @posBackHome.
  ///
  /// In id, this message translates to:
  /// **'Kembali ke beranda'**
  String get posBackHome;

  /// No description provided for @posShiftOpenedAt.
  ///
  /// In id, this message translates to:
  /// **'Dibuka {time}'**
  String posShiftOpenedAt(String time);

  /// No description provided for @posShiftNone.
  ///
  /// In id, this message translates to:
  /// **'Belum ada shift'**
  String get posShiftNone;

  /// No description provided for @shiftOpenTitle.
  ///
  /// In id, this message translates to:
  /// **'Buka shift'**
  String get shiftOpenTitle;

  /// No description provided for @shiftOpenHint.
  ///
  /// In id, this message translates to:
  /// **'Masukkan modal awal kas laci sebelum mulai berjualan.'**
  String get shiftOpenHint;

  /// No description provided for @shiftOpeningCash.
  ///
  /// In id, this message translates to:
  /// **'Modal awal (Rp)'**
  String get shiftOpeningCash;

  /// No description provided for @shiftOpenSubmit.
  ///
  /// In id, this message translates to:
  /// **'Buka shift'**
  String get shiftOpenSubmit;

  /// No description provided for @payTitle.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran'**
  String get payTitle;

  /// No description provided for @payMethod.
  ///
  /// In id, this message translates to:
  /// **'Metode'**
  String get payMethod;

  /// No description provided for @payAmount.
  ///
  /// In id, this message translates to:
  /// **'Jumlah (Rp)'**
  String get payAmount;

  /// No description provided for @payExact.
  ///
  /// In id, this message translates to:
  /// **'Uang pas'**
  String get payExact;

  /// No description provided for @payAddMethod.
  ///
  /// In id, this message translates to:
  /// **'Tambah metode'**
  String get payAddMethod;

  /// No description provided for @payRef.
  ///
  /// In id, this message translates to:
  /// **'No. referensi'**
  String get payRef;

  /// No description provided for @payEraGenerate.
  ///
  /// In id, this message translates to:
  /// **'Buat QR'**
  String get payEraGenerate;

  /// No description provided for @payEraPartner.
  ///
  /// In id, this message translates to:
  /// **'Partner Payment'**
  String get payEraPartner;

  /// No description provided for @payEraPartnerOpen.
  ///
  /// In id, this message translates to:
  /// **'Buka halaman pembayaran'**
  String get payEraPartnerOpen;

  /// No description provided for @payEraRegenerate.
  ///
  /// In id, this message translates to:
  /// **'Buat ulang QR'**
  String get payEraRegenerate;

  /// No description provided for @payEraCreating.
  ///
  /// In id, this message translates to:
  /// **'Membuat QR...'**
  String get payEraCreating;

  /// No description provided for @qrShare.
  ///
  /// In id, this message translates to:
  /// **'Bagikan'**
  String get qrShare;

  /// No description provided for @qrZoomHint.
  ///
  /// In id, this message translates to:
  /// **'Cubit untuk memperbesar'**
  String get qrZoomHint;

  /// No description provided for @payEraScan.
  ///
  /// In id, this message translates to:
  /// **'Minta pelanggan scan dan bayar {amount}'**
  String payEraScan(String amount);

  /// No description provided for @payEraBreakTotal.
  ///
  /// In id, this message translates to:
  /// **'Total transaksi'**
  String get payEraBreakTotal;

  /// No description provided for @payEraBreakCode.
  ///
  /// In id, this message translates to:
  /// **'Kode unik'**
  String get payEraBreakCode;

  /// No description provided for @payEraBreakPay.
  ///
  /// In id, this message translates to:
  /// **'Total bayar'**
  String get payEraBreakPay;

  /// No description provided for @payEraCodeNote.
  ///
  /// In id, this message translates to:
  /// **'Kode unik masuk ke rekening toko; nota tetap tercatat {base}.'**
  String payEraCodeNote(String base);

  /// No description provided for @payEraWaiting.
  ///
  /// In id, this message translates to:
  /// **'Menunggu pembayaran... nota tersimpan otomatis setelah lunas.'**
  String get payEraWaiting;

  /// No description provided for @payEraPaid.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran QRIS diterima'**
  String get payEraPaid;

  /// No description provided for @payEraFailed.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran QRIS gagal. Buat QR baru.'**
  String get payEraFailed;

  /// No description provided for @payEraExpired.
  ///
  /// In id, this message translates to:
  /// **'QR kedaluwarsa. Buat QR baru.'**
  String get payEraExpired;

  /// No description provided for @payEraCancelled.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran dibatalkan. Buat QR baru.'**
  String get payEraCancelled;

  /// No description provided for @payEraNeedPaid.
  ///
  /// In id, this message translates to:
  /// **'Buat QR dan tunggu pembayaran diterima.'**
  String get payEraNeedPaid;

  /// No description provided for @payEraForceShow.
  ///
  /// In id, this message translates to:
  /// **'EraPay tidak merespon? Simpan paksa'**
  String get payEraForceShow;

  /// No description provided for @payEraForceHint.
  ///
  /// In id, this message translates to:
  /// **'Simpan paksa: nota disimpan & ditandai \"perlu dicek di EraPay\", lalu dicek otomatis. Bila ternyata tidak lunas, nota dibatalkan & stok kembali. Butuh persetujuan Owner/Supervisor.'**
  String get payEraForceHint;

  /// No description provided for @payEraPendingTitle.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran QRIS belum terverifikasi'**
  String get payEraPendingTitle;

  /// No description provided for @payEraPendingNotice.
  ///
  /// In id, this message translates to:
  /// **'Nota ditandai \"perlu dicek di EraPay\" & dicek otomatis. Bila ternyata tidak lunas, nota dibatalkan otomatis & stok dikembalikan.'**
  String get payEraPendingNotice;

  /// No description provided for @errorEraDisabled.
  ///
  /// In id, this message translates to:
  /// **'Integrasi EraPay belum diaktifkan di server.'**
  String get errorEraDisabled;

  /// No description provided for @errorEraNotConfigured.
  ///
  /// In id, this message translates to:
  /// **'API key EraPay belum dipasang untuk toko ini. Minta pemilik memasangnya di Metode Pembayaran (web).'**
  String get errorEraNotConfigured;

  /// No description provided for @errorEraRejected.
  ///
  /// In id, this message translates to:
  /// **'EraPay menolak tagihan QRIS ini.'**
  String get errorEraRejected;

  /// No description provided for @errorEraUnavailable.
  ///
  /// In id, this message translates to:
  /// **'EraPay tidak dapat dihubungi, coba lagi.'**
  String get errorEraUnavailable;

  /// No description provided for @errorEraNotPaid.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran QRIS belum lunas, tidak cocok, atau sudah dipakai nota lain.'**
  String get errorEraNotPaid;

  /// No description provided for @payTotalDue.
  ///
  /// In id, this message translates to:
  /// **'Total tagihan'**
  String get payTotalDue;

  /// No description provided for @payPaid.
  ///
  /// In id, this message translates to:
  /// **'Dibayar'**
  String get payPaid;

  /// No description provided for @payChange.
  ///
  /// In id, this message translates to:
  /// **'Kembalian'**
  String get payChange;

  /// No description provided for @payShortBy.
  ///
  /// In id, this message translates to:
  /// **'Kurang {amount}'**
  String payShortBy(String amount);

  /// No description provided for @payItemsTitle.
  ///
  /// In id, this message translates to:
  /// **'Barang yang dibeli'**
  String get payItemsTitle;

  /// No description provided for @paySubmit.
  ///
  /// In id, this message translates to:
  /// **'Transaksi Pembayaran'**
  String get paySubmit;

  /// No description provided for @payProcessing.
  ///
  /// In id, this message translates to:
  /// **'Memproses...'**
  String get payProcessing;

  /// No description provided for @paySuccessTitle.
  ///
  /// In id, this message translates to:
  /// **'Transaksi berhasil'**
  String get paySuccessTitle;

  /// No description provided for @paySuccessDoc.
  ///
  /// In id, this message translates to:
  /// **'Nomor nota {docNo}'**
  String paySuccessDoc(String docNo);

  /// No description provided for @payNewSale.
  ///
  /// In id, this message translates to:
  /// **'Transaksi baru'**
  String get payNewSale;

  /// No description provided for @payChangeDue.
  ///
  /// In id, this message translates to:
  /// **'Kembalian {amount}'**
  String payChangeDue(String amount);

  /// No description provided for @errorShiftRequired.
  ///
  /// In id, this message translates to:
  /// **'Buka shift terlebih dahulu sebelum berjualan.'**
  String get errorShiftRequired;

  /// No description provided for @errorStockInsufficient.
  ///
  /// In id, this message translates to:
  /// **'Stok tidak mencukupi untuk salah satu barang.'**
  String get errorStockInsufficient;

  /// No description provided for @errorValidation.
  ///
  /// In id, this message translates to:
  /// **'Isian belum valid. Periksa kembali.'**
  String get errorValidation;

  /// No description provided for @errorForbidden.
  ///
  /// In id, this message translates to:
  /// **'Anda tidak memiliki izin untuk aksi ini.'**
  String get errorForbidden;

  /// No description provided for @errorIdempotencyMismatch.
  ///
  /// In id, this message translates to:
  /// **'Permintaan bentrok dengan transaksi sebelumnya. Coba lagi.'**
  String get errorIdempotencyMismatch;

  /// No description provided for @errorMethodInactive.
  ///
  /// In id, this message translates to:
  /// **'Metode pembayaran tidak aktif.'**
  String get errorMethodInactive;

  /// No description provided for @errorEditWindow.
  ///
  /// In id, this message translates to:
  /// **'Di luar batas waktu edit.'**
  String get errorEditWindow;

  /// No description provided for @serverTitle.
  ///
  /// In id, this message translates to:
  /// **'Alamat server'**
  String get serverTitle;

  /// No description provided for @serverHelp.
  ///
  /// In id, this message translates to:
  /// **'Pilih server ARUS. Untuk uji coba di HP fisik, ketik IP komputer di jaringan yang sama, mis. http://192.168.1.10:8080.'**
  String get serverHelp;

  /// No description provided for @serverLabel.
  ///
  /// In id, this message translates to:
  /// **'Alamat server'**
  String get serverLabel;

  /// No description provided for @serverInvalid.
  ///
  /// In id, this message translates to:
  /// **'Harus diawali http:// atau https:// dan berisi alamat.'**
  String get serverInvalid;

  /// No description provided for @save.
  ///
  /// In id, this message translates to:
  /// **'Simpan'**
  String get save;

  /// No description provided for @posCartEmptyTitle.
  ///
  /// In id, this message translates to:
  /// **'Keranjang masih kosong'**
  String get posCartEmptyTitle;

  /// No description provided for @posCartEmptyHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih barang untuk mulai berjualan'**
  String get posCartEmptyHint;

  /// No description provided for @languageTooltip.
  ///
  /// In id, this message translates to:
  /// **'Bahasa'**
  String get languageTooltip;

  /// No description provided for @languageSystem.
  ///
  /// In id, this message translates to:
  /// **'Ikuti HP'**
  String get languageSystem;

  /// No description provided for @outletSwitch.
  ///
  /// In id, this message translates to:
  /// **'Pindah cabang'**
  String get outletSwitch;

  /// No description provided for @outletSwitchTitle.
  ///
  /// In id, this message translates to:
  /// **'Pilih cabang'**
  String get outletSwitchTitle;

  /// No description provided for @outletSwitched.
  ///
  /// In id, this message translates to:
  /// **'Sekarang di cabang {name}'**
  String outletSwitched(String name);

  /// No description provided for @outletApprovalTitle.
  ///
  /// In id, this message translates to:
  /// **'Persetujuan pindah cabang'**
  String get outletApprovalTitle;

  /// No description provided for @outletApprovalBody.
  ///
  /// In id, this message translates to:
  /// **'Pindah dari kasir ke {name} butuh persetujuan Owner/Supervisor. Keranjang aktif akan dikosongkan.'**
  String outletApprovalBody(String name);

  /// No description provided for @outletApprovalNone.
  ///
  /// In id, this message translates to:
  /// **'Belum ada penyetuju di cabang tujuan.'**
  String get outletApprovalNone;

  /// No description provided for @outletApprover.
  ///
  /// In id, this message translates to:
  /// **'Penyetuju'**
  String get outletApprover;

  /// No description provided for @outletPin.
  ///
  /// In id, this message translates to:
  /// **'PIN penyetuju (6 digit)'**
  String get outletPin;

  /// No description provided for @outletApprovalConfirm.
  ///
  /// In id, this message translates to:
  /// **'Setujui & pindah'**
  String get outletApprovalConfirm;

  /// No description provided for @errorPinRequired.
  ///
  /// In id, this message translates to:
  /// **'Persetujuan Owner/Supervisor (PIN) wajib.'**
  String get errorPinRequired;

  /// No description provided for @errorInvalidPin.
  ///
  /// In id, this message translates to:
  /// **'Penyetuju atau PIN salah.'**
  String get errorInvalidPin;

  /// No description provided for @errorPinLocked.
  ///
  /// In id, this message translates to:
  /// **'PIN terkunci sementara karena terlalu banyak percobaan. Coba lagi nanti.'**
  String get errorPinLocked;

  /// No description provided for @posShiftCloseTooltip.
  ///
  /// In id, this message translates to:
  /// **'Tutup shift'**
  String get posShiftCloseTooltip;

  /// No description provided for @posSalesTodayTooltip.
  ///
  /// In id, this message translates to:
  /// **'Penjualan'**
  String get posSalesTodayTooltip;

  /// No description provided for @shiftCloseTitle.
  ///
  /// In id, this message translates to:
  /// **'Tutup shift {doc}'**
  String shiftCloseTitle(String doc);

  /// No description provided for @shiftCloseBody.
  ///
  /// In id, this message translates to:
  /// **'Hitung uang fisik di laci untuk setiap metode, lalu isi di bawah. Selisih wajib dicatat dan disetujui Owner/Supervisor.'**
  String get shiftCloseBody;

  /// No description provided for @shiftCloseOpened.
  ///
  /// In id, this message translates to:
  /// **'Dibuka {time}'**
  String shiftCloseOpened(String time);

  /// No description provided for @shiftCloseSales.
  ///
  /// In id, this message translates to:
  /// **'{count} nota, {total}'**
  String shiftCloseSales(String count, String total);

  /// No description provided for @shiftCloseVoid.
  ///
  /// In id, this message translates to:
  /// **'{count} nota batal'**
  String shiftCloseVoid(String count);

  /// No description provided for @shiftCloseReceivable.
  ///
  /// In id, this message translates to:
  /// **'Piutang {amount}'**
  String shiftCloseReceivable(String amount);

  /// No description provided for @shiftColExpected.
  ///
  /// In id, this message translates to:
  /// **'Seharusnya'**
  String get shiftColExpected;

  /// No description provided for @shiftColCounted.
  ///
  /// In id, this message translates to:
  /// **'Uang fisik (Rp)'**
  String get shiftColCounted;

  /// No description provided for @shiftColDiff.
  ///
  /// In id, this message translates to:
  /// **'Selisih'**
  String get shiftColDiff;

  /// No description provided for @shiftFillExpected.
  ///
  /// In id, this message translates to:
  /// **'Isi sesuai rekap'**
  String get shiftFillExpected;

  /// No description provided for @shiftTotalDiff.
  ///
  /// In id, this message translates to:
  /// **'Total selisih'**
  String get shiftTotalDiff;

  /// No description provided for @shiftNote.
  ///
  /// In id, this message translates to:
  /// **'Catatan selisih'**
  String get shiftNote;

  /// No description provided for @shiftNoteHint.
  ///
  /// In id, this message translates to:
  /// **'Jelaskan penyebab selisih (min. 3 huruf)'**
  String get shiftNoteHint;

  /// No description provided for @shiftNeedApproval.
  ///
  /// In id, this message translates to:
  /// **'Ada selisih: butuh persetujuan Owner/Supervisor.'**
  String get shiftNeedApproval;

  /// No description provided for @shiftApprovalNone.
  ///
  /// In id, this message translates to:
  /// **'Belum ada penyetuju di cabang ini.'**
  String get shiftApprovalNone;

  /// No description provided for @shiftCloseSubmit.
  ///
  /// In id, this message translates to:
  /// **'Tutup shift'**
  String get shiftCloseSubmit;

  /// No description provided for @shiftChangedNotice.
  ///
  /// In id, this message translates to:
  /// **'Ada transaksi baru sejak rekap ditampilkan. Rekap sudah dimuat ulang; periksa lagi hitungan Anda.'**
  String get shiftChangedNotice;

  /// No description provided for @shiftClosedTitle.
  ///
  /// In id, this message translates to:
  /// **'Shift {doc} ditutup'**
  String shiftClosedTitle(String doc);

  /// No description provided for @shiftClosedBody.
  ///
  /// In id, this message translates to:
  /// **'Rekap dibekukan dan tersimpan di server.'**
  String get shiftClosedBody;

  /// No description provided for @shiftTotalExpected.
  ///
  /// In id, this message translates to:
  /// **'Seharusnya'**
  String get shiftTotalExpected;

  /// No description provided for @shiftTotalCounted.
  ///
  /// In id, this message translates to:
  /// **'Dihitung'**
  String get shiftTotalCounted;

  /// No description provided for @shiftOpenNew.
  ///
  /// In id, this message translates to:
  /// **'Buka shift baru'**
  String get shiftOpenNew;

  /// No description provided for @shiftDone.
  ///
  /// In id, this message translates to:
  /// **'Selesai'**
  String get shiftDone;

  /// No description provided for @errorShiftRecapChanged.
  ///
  /// In id, this message translates to:
  /// **'Ada transaksi baru sejak rekap ditampilkan. Muat ulang rekap lalu hitung lagi.'**
  String get errorShiftRecapChanged;

  /// No description provided for @errorShiftDiffNote.
  ///
  /// In id, this message translates to:
  /// **'Selisih wajib disertai catatan dan persetujuan.'**
  String get errorShiftDiffNote;

  /// No description provided for @errorShiftClosed.
  ///
  /// In id, this message translates to:
  /// **'Shift ini sudah ditutup.'**
  String get errorShiftClosed;

  /// No description provided for @errorShiftAlreadyOpen.
  ///
  /// In id, this message translates to:
  /// **'Shift Anda di cabang ini sudah terbuka.'**
  String get errorShiftAlreadyOpen;

  /// No description provided for @salesTodayTitle.
  ///
  /// In id, this message translates to:
  /// **'Penjualan shift aktif'**
  String get salesTodayTitle;

  /// No description provided for @salesTodaySummary.
  ///
  /// In id, this message translates to:
  /// **'{count} nota, {total}'**
  String salesTodaySummary(String count, String total);

  /// No description provided for @salesTodaySearch.
  ///
  /// In id, this message translates to:
  /// **'Cari nomor nota'**
  String get salesTodaySearch;

  /// No description provided for @salesTodayEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada penjualan.'**
  String get salesTodayEmpty;

  /// No description provided for @salesTodayTruncated.
  ///
  /// In id, this message translates to:
  /// **'Daftar dipotong; persempit dengan pencarian.'**
  String get salesTodayTruncated;

  /// No description provided for @saleVoidAction.
  ///
  /// In id, this message translates to:
  /// **'Batalkan nota'**
  String get saleVoidAction;

  /// No description provided for @saleVoidTitle.
  ///
  /// In id, this message translates to:
  /// **'Batalkan nota {docNo}?'**
  String saleVoidTitle(String docNo);

  /// No description provided for @saleVoidReasonLabel.
  ///
  /// In id, this message translates to:
  /// **'Alasan pembatalan (min. 3 karakter)'**
  String get saleVoidReasonLabel;

  /// No description provided for @saleVoidConfirm.
  ///
  /// In id, this message translates to:
  /// **'Batalkan nota'**
  String get saleVoidConfirm;

  /// No description provided for @locTitle.
  ///
  /// In id, this message translates to:
  /// **'Lokasi outlet'**
  String get locTitle;

  /// No description provided for @locBody.
  ///
  /// In id, this message translates to:
  /// **'ARUS memakai lokasi GPS perangkat ini untuk memperbarui titik lokasi outlet yang sedang Anda pakai. Lokasi hanya diambil saat aplikasi dibuka atau saat Anda memilih outlet, dan izin lokasi wajib diizinkan.'**
  String get locBody;

  /// No description provided for @locAllow.
  ///
  /// In id, this message translates to:
  /// **'Izinkan lokasi'**
  String get locAllow;

  /// No description provided for @locDenied.
  ///
  /// In id, this message translates to:
  /// **'Izin lokasi ditolak. Buka Pengaturan lalu izinkan Lokasi untuk ARUS.'**
  String get locDenied;

  /// No description provided for @locServiceOff.
  ///
  /// In id, this message translates to:
  /// **'GPS perangkat mati. Nyalakan lokasi agar titik outlet dapat diperbarui.'**
  String get locServiceOff;

  /// No description provided for @locOpenSettings.
  ///
  /// In id, this message translates to:
  /// **'Buka Pengaturan'**
  String get locOpenSettings;

  /// No description provided for @saleVoidBadge.
  ///
  /// In id, this message translates to:
  /// **'BATAL'**
  String get saleVoidBadge;

  /// No description provided for @saleReturnedBadge.
  ///
  /// In id, this message translates to:
  /// **'Retur {amount}'**
  String saleReturnedBadge(String amount);

  /// No description provided for @saleCreditBadge.
  ///
  /// In id, this message translates to:
  /// **'Piutang'**
  String get saleCreditBadge;

  /// No description provided for @saleDetailCashier.
  ///
  /// In id, this message translates to:
  /// **'Kasir {name}'**
  String saleDetailCashier(String name);

  /// No description provided for @saleDetailMember.
  ///
  /// In id, this message translates to:
  /// **'Member {name}'**
  String saleDetailMember(String name);

  /// No description provided for @saleVoidReason.
  ///
  /// In id, this message translates to:
  /// **'Alasan batal: {reason}'**
  String saleVoidReason(String reason);

  /// No description provided for @saleSubtotal.
  ///
  /// In id, this message translates to:
  /// **'Subtotal'**
  String get saleSubtotal;

  /// No description provided for @saleDiscount.
  ///
  /// In id, this message translates to:
  /// **'Potongan'**
  String get saleDiscount;

  /// No description provided for @saleTax.
  ///
  /// In id, this message translates to:
  /// **'Pajak'**
  String get saleTax;

  /// No description provided for @saleOtherCost.
  ///
  /// In id, this message translates to:
  /// **'Biaya lain'**
  String get saleOtherCost;

  /// No description provided for @saleTotal.
  ///
  /// In id, this message translates to:
  /// **'Total'**
  String get saleTotal;

  /// No description provided for @salePaid.
  ///
  /// In id, this message translates to:
  /// **'Dibayar'**
  String get salePaid;

  /// No description provided for @saleChange.
  ///
  /// In id, this message translates to:
  /// **'Kembalian'**
  String get saleChange;

  /// No description provided for @saleReceivable.
  ///
  /// In id, this message translates to:
  /// **'Piutang'**
  String get saleReceivable;

  /// No description provided for @posScanTooltip.
  ///
  /// In id, this message translates to:
  /// **'Scan barcode dengan kamera'**
  String get posScanTooltip;

  /// No description provided for @scanTitle.
  ///
  /// In id, this message translates to:
  /// **'Scan barang'**
  String get scanTitle;

  /// No description provided for @scanTorch.
  ///
  /// In id, this message translates to:
  /// **'Senter'**
  String get scanTorch;

  /// No description provided for @scanSwitchCamera.
  ///
  /// In id, this message translates to:
  /// **'Ganti kamera'**
  String get scanSwitchCamera;

  /// No description provided for @scanHint.
  ///
  /// In id, this message translates to:
  /// **'Arahkan kamera ke barcode barang'**
  String get scanHint;

  /// No description provided for @scanDone.
  ///
  /// In id, this message translates to:
  /// **'Selesai'**
  String get scanDone;

  /// No description provided for @scanPermissionDenied.
  ///
  /// In id, this message translates to:
  /// **'Izin kamera ditolak. Aktifkan izin kamera untuk ARUS di pengaturan HP.'**
  String get scanPermissionDenied;

  /// No description provided for @scanCameraError.
  ///
  /// In id, this message translates to:
  /// **'Kamera tidak bisa dibuka.'**
  String get scanCameraError;

  /// No description provided for @scanAdded.
  ///
  /// In id, this message translates to:
  /// **'{name} masuk keranjang'**
  String scanAdded(String name);

  /// No description provided for @scanNotFound.
  ///
  /// In id, this message translates to:
  /// **'Kode {code} tidak ditemukan'**
  String scanNotFound(String code);

  /// No description provided for @scanAmbiguous.
  ///
  /// In id, this message translates to:
  /// **'Kode {code} cocok dengan lebih dari satu barang; cari manual'**
  String scanAmbiguous(String code);

  /// No description provided for @memberChoose.
  ///
  /// In id, this message translates to:
  /// **'Pilih member'**
  String get memberChoose;

  /// No description provided for @memberChange.
  ///
  /// In id, this message translates to:
  /// **'Ganti member'**
  String get memberChange;

  /// No description provided for @memberGeneral.
  ///
  /// In id, this message translates to:
  /// **'Pelanggan umum'**
  String get memberGeneral;

  /// No description provided for @memberSearchHint.
  ///
  /// In id, this message translates to:
  /// **'Cari nama, kode, atau telepon'**
  String get memberSearchHint;

  /// No description provided for @memberSearchEmpty.
  ///
  /// In id, this message translates to:
  /// **'Member tidak ditemukan.'**
  String get memberSearchEmpty;

  /// No description provided for @memberRemove.
  ///
  /// In id, this message translates to:
  /// **'Lepas member'**
  String get memberRemove;

  /// No description provided for @memberPoints.
  ///
  /// In id, this message translates to:
  /// **'{points} poin'**
  String memberPoints(int points);

  /// No description provided for @memberPointsAndDeposit.
  ///
  /// In id, this message translates to:
  /// **'{points} poin · deposit {deposit}'**
  String memberPointsAndDeposit(int points, String deposit);

  /// No description provided for @memberEarn.
  ///
  /// In id, this message translates to:
  /// **'+{points} poin'**
  String memberEarn(int points);

  /// No description provided for @memberRedeemTitle.
  ///
  /// In id, this message translates to:
  /// **'Tukar poin'**
  String get memberRedeemTitle;

  /// No description provided for @memberRedeemAvailable.
  ///
  /// In id, this message translates to:
  /// **'Bisa ditukar maksimal {points} poin (senilai {value})'**
  String memberRedeemAvailable(int points, String value);

  /// No description provided for @memberRedeemField.
  ///
  /// In id, this message translates to:
  /// **'Poin yang ditukar'**
  String get memberRedeemField;

  /// No description provided for @memberRedeemAll.
  ///
  /// In id, this message translates to:
  /// **'Semua'**
  String get memberRedeemAll;

  /// No description provided for @memberRedeemNone.
  ///
  /// In id, this message translates to:
  /// **'Poin member ini belum bisa ditukar untuk nota ini.'**
  String get memberRedeemNone;

  /// No description provided for @memberRedeemReset.
  ///
  /// In id, this message translates to:
  /// **'Batalkan tukar'**
  String get memberRedeemReset;

  /// No description provided for @memberRedeemDone.
  ///
  /// In id, this message translates to:
  /// **'Terapkan'**
  String get memberRedeemDone;

  /// No description provided for @memberRedeemValue.
  ///
  /// In id, this message translates to:
  /// **'Potongan {amount}'**
  String memberRedeemValue(String amount);

  /// No description provided for @errorRedeemInvalid.
  ///
  /// In id, this message translates to:
  /// **'Poin yang ditukar melebihi batas. Kurangi jumlahnya.'**
  String get errorRedeemInvalid;

  /// No description provided for @payDepositOver.
  ///
  /// In id, this message translates to:
  /// **'Deposit melebihi saldo ({amount})'**
  String payDepositOver(String amount);

  /// No description provided for @adjustTitle.
  ///
  /// In id, this message translates to:
  /// **'Ubah harga / potongan'**
  String get adjustTitle;

  /// No description provided for @adjustBody.
  ///
  /// In id, this message translates to:
  /// **'Butuh persetujuan penyetuju (Owner/Supervisor) dengan PIN-nya.'**
  String get adjustBody;

  /// No description provided for @adjustItem.
  ///
  /// In id, this message translates to:
  /// **'Barang'**
  String get adjustItem;

  /// No description provided for @adjustListPrice.
  ///
  /// In id, this message translates to:
  /// **'Harga normal'**
  String get adjustListPrice;

  /// No description provided for @adjustTabPrice.
  ///
  /// In id, this message translates to:
  /// **'Ubah harga'**
  String get adjustTabPrice;

  /// No description provided for @adjustTabDiscount.
  ///
  /// In id, this message translates to:
  /// **'Potongan'**
  String get adjustTabDiscount;

  /// No description provided for @adjustNewPrice.
  ///
  /// In id, this message translates to:
  /// **'Harga baru per satuan (Rp)'**
  String get adjustNewPrice;

  /// No description provided for @adjustDiscountRp.
  ///
  /// In id, this message translates to:
  /// **'Potongan (Rp)'**
  String get adjustDiscountRp;

  /// No description provided for @adjustDiscountPct.
  ///
  /// In id, this message translates to:
  /// **'Potongan (%)'**
  String get adjustDiscountPct;

  /// No description provided for @adjustUnitTotal.
  ///
  /// In id, this message translates to:
  /// **'Total baris'**
  String get adjustUnitTotal;

  /// No description provided for @adjustUnitPerUnit.
  ///
  /// In id, this message translates to:
  /// **'Per satuan'**
  String get adjustUnitPerUnit;

  /// No description provided for @adjustPercentPreview.
  ///
  /// In id, this message translates to:
  /// **'Potongan {amount} per satuan'**
  String adjustPercentPreview(String amount);

  /// No description provided for @adjustChecking.
  ///
  /// In id, this message translates to:
  /// **'Memeriksa PIN...'**
  String get adjustChecking;

  /// No description provided for @adjustApply.
  ///
  /// In id, this message translates to:
  /// **'Terapkan'**
  String get adjustApply;

  /// No description provided for @adjustReset.
  ///
  /// In id, this message translates to:
  /// **'Kembalikan ke harga normal'**
  String get adjustReset;

  /// No description provided for @adjustEditTooltip.
  ///
  /// In id, this message translates to:
  /// **'Ubah harga / potongan'**
  String get adjustEditTooltip;

  /// No description provided for @adjustBadgePrice.
  ///
  /// In id, this message translates to:
  /// **'Harga diubah'**
  String get adjustBadgePrice;

  /// No description provided for @adjustBadgeDiscount.
  ///
  /// In id, this message translates to:
  /// **'Potongan {amount}'**
  String adjustBadgeDiscount(String amount);

  /// No description provided for @adjustApprovedBy.
  ///
  /// In id, this message translates to:
  /// **'disetujui {name}'**
  String adjustApprovedBy(String name);

  /// No description provided for @paySurcharge.
  ///
  /// In id, this message translates to:
  /// **'Biaya metode bayar'**
  String get paySurcharge;

  /// No description provided for @payCharged.
  ///
  /// In id, this message translates to:
  /// **'Ditagih ke pelanggan'**
  String get payCharged;

  /// No description provided for @payFeeCustomer.
  ///
  /// In id, this message translates to:
  /// **'Biaya {rate} = {fee}, ditagihkan ke pelanggan (pelanggan bayar {amount})'**
  String payFeeCustomer(String rate, String fee, String amount);

  /// No description provided for @payFeeStore.
  ///
  /// In id, this message translates to:
  /// **'Biaya {rate} = {fee}, ditanggung toko'**
  String payFeeStore(String rate, String fee);

  /// No description provided for @paySurchargeDone.
  ///
  /// In id, this message translates to:
  /// **'Biaya metode {surcharge} · ditagih {charged}'**
  String paySurchargeDone(String surcharge, String charged);

  /// No description provided for @costsTitle.
  ///
  /// In id, this message translates to:
  /// **'Keterangan & biaya lain'**
  String get costsTitle;

  /// No description provided for @costsHint.
  ///
  /// In id, this message translates to:
  /// **'Biaya lain-lain dengan rincian (maks 20), misalnya ongkir atau packing.'**
  String get costsHint;

  /// No description provided for @costsName.
  ///
  /// In id, this message translates to:
  /// **'Nama biaya'**
  String get costsName;

  /// No description provided for @costsAmount.
  ///
  /// In id, this message translates to:
  /// **'Jumlah (Rp)'**
  String get costsAmount;

  /// No description provided for @costsRemove.
  ///
  /// In id, this message translates to:
  /// **'Hapus'**
  String get costsRemove;

  /// No description provided for @costsAdd.
  ///
  /// In id, this message translates to:
  /// **'Tambah biaya'**
  String get costsAdd;

  /// No description provided for @costsTotal.
  ///
  /// In id, this message translates to:
  /// **'Total biaya lain'**
  String get costsTotal;

  /// No description provided for @costsDone.
  ///
  /// In id, this message translates to:
  /// **'Terapkan'**
  String get costsDone;

  /// No description provided for @costsClear.
  ///
  /// In id, this message translates to:
  /// **'Hapus semua'**
  String get costsClear;

  /// No description provided for @posCostsButton.
  ///
  /// In id, this message translates to:
  /// **'Keterangan & biaya lain'**
  String get posCostsButton;

  /// No description provided for @posTaxStore.
  ///
  /// In id, this message translates to:
  /// **'Pajak toko ({pct}%)'**
  String posTaxStore(String pct);

  /// No description provided for @posTaxGov.
  ///
  /// In id, this message translates to:
  /// **'Pajak negara ({pct}%)'**
  String posTaxGov(String pct);

  /// No description provided for @posCostUnnamed.
  ///
  /// In id, this message translates to:
  /// **'Biaya lain'**
  String get posCostUnnamed;

  /// No description provided for @payModePay.
  ///
  /// In id, this message translates to:
  /// **'Bayar'**
  String get payModePay;

  /// No description provided for @payModeCredit.
  ///
  /// In id, this message translates to:
  /// **'Kredit'**
  String get payModeCredit;

  /// No description provided for @payCreditNoMember.
  ///
  /// In id, this message translates to:
  /// **'Kredit hanya untuk member. Pilih member di keranjang dulu.'**
  String get payCreditNoMember;

  /// No description provided for @payCreditNotNeeded.
  ///
  /// In id, this message translates to:
  /// **'Uang muka sudah menutup total nota; gunakan mode Bayar.'**
  String get payCreditNotNeeded;

  /// No description provided for @payCreditDpAdd.
  ///
  /// In id, this message translates to:
  /// **'Tambah uang muka (DP)'**
  String get payCreditDpAdd;

  /// No description provided for @payCreditReceivable.
  ///
  /// In id, this message translates to:
  /// **'Piutang (sisa belum dibayar)'**
  String get payCreditReceivable;

  /// No description provided for @payCreditDue.
  ///
  /// In id, this message translates to:
  /// **'Jatuh tempo'**
  String get payCreditDue;

  /// No description provided for @payCreditDueDays.
  ///
  /// In id, this message translates to:
  /// **'{days} hari setelah nota'**
  String payCreditDueDays(int days);

  /// No description provided for @payCreditNoDue.
  ///
  /// In id, this message translates to:
  /// **'Tanpa jatuh tempo'**
  String get payCreditNoDue;

  /// No description provided for @payCreditLimit.
  ///
  /// In id, this message translates to:
  /// **'Limit kredit'**
  String get payCreditLimit;

  /// No description provided for @payCreditNoLimit.
  ///
  /// In id, this message translates to:
  /// **'Tanpa batas'**
  String get payCreditNoLimit;

  /// No description provided for @payCreditOutstanding.
  ///
  /// In id, this message translates to:
  /// **'Piutang saat ini'**
  String get payCreditOutstanding;

  /// No description provided for @payCreditAfter.
  ///
  /// In id, this message translates to:
  /// **'Piutang setelah nota ini'**
  String get payCreditAfter;

  /// No description provided for @payCreditOverLimit.
  ///
  /// In id, this message translates to:
  /// **'Melewati limit kredit member. Butuh persetujuan penyetuju dengan PIN-nya.'**
  String get payCreditOverLimit;

  /// No description provided for @payCreditSameApprover.
  ///
  /// In id, this message translates to:
  /// **'Penyetuju yang sama (ubah harga/potongan) dipakai untuk limit kredit.'**
  String get payCreditSameApprover;

  /// No description provided for @errorCreditLimit.
  ///
  /// In id, this message translates to:
  /// **'Piutang member melewati limit kredit. Butuh persetujuan penyetuju (PIN).'**
  String get errorCreditLimit;

  /// No description provided for @paySuccessReceivable.
  ///
  /// In id, this message translates to:
  /// **'Piutang {amount}'**
  String paySuccessReceivable(String amount);

  /// No description provided for @paySuccessDue.
  ///
  /// In id, this message translates to:
  /// **'Jatuh tempo {date}'**
  String paySuccessDue(String date);

  /// No description provided for @pendingHoldTitle.
  ///
  /// In id, this message translates to:
  /// **'Tahan'**
  String get pendingHoldTitle;

  /// No description provided for @pendingLabel.
  ///
  /// In id, this message translates to:
  /// **'Keterangan (opsional)'**
  String get pendingLabel;

  /// No description provided for @pendingLabelHint.
  ///
  /// In id, this message translates to:
  /// **'Nama pelanggan atau ciri-cirinya'**
  String get pendingLabelHint;

  /// No description provided for @pendingHold.
  ///
  /// In id, this message translates to:
  /// **'Tahan'**
  String get pendingHold;

  /// No description provided for @pendingHoldTooltip.
  ///
  /// In id, this message translates to:
  /// **'Tahan'**
  String get pendingHoldTooltip;

  /// No description provided for @pendingListTooltip.
  ///
  /// In id, this message translates to:
  /// **'Transaksi Tunggu'**
  String get pendingListTooltip;

  /// No description provided for @pendingFull.
  ///
  /// In id, this message translates to:
  /// **'Nota pending penuh (maks {max}). Buka atau hapus salah satu dulu.'**
  String pendingFull(int max);

  /// No description provided for @pendingSaved.
  ///
  /// In id, this message translates to:
  /// **'Nota ditunda sebagai Pending {no}'**
  String pendingSaved(int no);

  /// No description provided for @pendingOpened.
  ///
  /// In id, this message translates to:
  /// **'Pending {no} dibuka'**
  String pendingOpened(int no);

  /// No description provided for @pendingOpenedSwapped.
  ///
  /// In id, this message translates to:
  /// **'Pending {no} dibuka; isi sebelumnya disimpan sebagai Pending {saved}'**
  String pendingOpenedSwapped(int no, int saved);

  /// No description provided for @pendingTitle.
  ///
  /// In id, this message translates to:
  /// **'Transaksi Tunggu ({count}/{max})'**
  String pendingTitle(int count, int max);

  /// No description provided for @pendingHint.
  ///
  /// In id, this message translates to:
  /// **'Tersimpan di HP ini, kedaluwarsa 24 jam. Harga dan stok dihitung ulang saat dibuka.'**
  String get pendingHint;

  /// No description provided for @pendingEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada nota pending.'**
  String get pendingEmpty;

  /// No description provided for @pendingNo.
  ///
  /// In id, this message translates to:
  /// **'Pending {no}'**
  String pendingNo(int no);

  /// No description provided for @pendingLines.
  ///
  /// In id, this message translates to:
  /// **'{count} baris'**
  String pendingLines(int count);

  /// No description provided for @pendingDelete.
  ///
  /// In id, this message translates to:
  /// **'Hapus'**
  String get pendingDelete;

  /// No description provided for @pendingDeleteAsk.
  ///
  /// In id, this message translates to:
  /// **'Hapus Pending {no}?'**
  String pendingDeleteAsk(int no);

  /// No description provided for @payEraWaitBg.
  ///
  /// In id, this message translates to:
  /// **'Tunggu bayar, lanjut antrean'**
  String get payEraWaitBg;

  /// No description provided for @payEraWaitBgHint.
  ///
  /// In id, this message translates to:
  /// **'Keranjang & QR ini diparkir di Nota Pending. Status bayar dicek otomatis saat layar kasir terbuka; bunyi saat lunas. Batas tunggu yang disarankan 10 menit.'**
  String get payEraWaitBgHint;

  /// No description provided for @pendingEraParked.
  ///
  /// In id, this message translates to:
  /// **'Pending {no}: menunggu pembayaran QRIS. Lanjut ke antrean berikutnya.'**
  String pendingEraParked(int no);

  /// No description provided for @pendingEraWaiting.
  ///
  /// In id, this message translates to:
  /// **'Menunggu bayar {amount}'**
  String pendingEraWaiting(String amount);

  /// No description provided for @pendingEraLeft.
  ///
  /// In id, this message translates to:
  /// **'sisa {time}'**
  String pendingEraLeft(String time);

  /// No description provided for @pendingEraOver.
  ///
  /// In id, this message translates to:
  /// **'lewat 10 menit'**
  String get pendingEraOver;

  /// No description provided for @pendingEraPaid.
  ///
  /// In id, this message translates to:
  /// **'LUNAS: buka nota ini, nota tersimpan otomatis'**
  String get pendingEraPaid;

  /// No description provided for @pendingEraDead.
  ///
  /// In id, this message translates to:
  /// **'QR gagal/kedaluwarsa: buka untuk membuat QR baru'**
  String get pendingEraDead;

  /// No description provided for @pendingEraPaidToast.
  ///
  /// In id, this message translates to:
  /// **'{name} lunas: {amount}. Buka di Nota Pending untuk menyimpan.'**
  String pendingEraPaidToast(String name, String amount);

  /// No description provided for @pendingEraCheck.
  ///
  /// In id, this message translates to:
  /// **'Cek bayar'**
  String get pendingEraCheck;

  /// No description provided for @pendingEraCheckFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal menghubungi server. Coba cek lagi.'**
  String get pendingEraCheckFailed;

  /// No description provided for @pendingEraNotYet.
  ///
  /// In id, this message translates to:
  /// **'{label}: belum ada pembayaran masuk.'**
  String pendingEraNotYet(String label);

  /// No description provided for @pendingEraLimit.
  ///
  /// In id, this message translates to:
  /// **'Batas tunggu bayar QRIS yang disarankan 10 menit sejak QR dibuat. Nota pending tidak dihapus otomatis: bila lewat dan belum lunas, hapus manual.'**
  String get pendingEraLimit;

  /// No description provided for @pendingEraDeleteAsk.
  ///
  /// In id, this message translates to:
  /// **'Pending {no} masih punya tagihan QRIS. Bila pelanggan sudah membayar, uangnya masuk tanpa nota. Hapus tetap?'**
  String pendingEraDeleteAsk(int no);

  /// No description provided for @shortcutsEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada pintasan. Ketuk ikon di kanan untuk mengatur.'**
  String get shortcutsEmpty;

  /// No description provided for @shortcutsManage.
  ///
  /// In id, this message translates to:
  /// **'Atur pintasan barang'**
  String get shortcutsManage;

  /// No description provided for @shortcutsTitle.
  ///
  /// In id, this message translates to:
  /// **'Pintasan barang'**
  String get shortcutsTitle;

  /// No description provided for @shortcutsHint.
  ///
  /// In id, this message translates to:
  /// **'16 slot milik Anda, sama dengan kasir web. Ketuk slot untuk memasang barang.'**
  String get shortcutsHint;

  /// No description provided for @shortcutsSlotEmpty.
  ///
  /// In id, this message translates to:
  /// **'Kosong — ketuk untuk memasang barang'**
  String get shortcutsSlotEmpty;

  /// No description provided for @shortcutsInactive.
  ///
  /// In id, this message translates to:
  /// **'Barang nonaktif'**
  String get shortcutsInactive;

  /// No description provided for @shortcutsClear.
  ///
  /// In id, this message translates to:
  /// **'Kosongkan slot'**
  String get shortcutsClear;

  /// No description provided for @salespersonLabel.
  ///
  /// In id, this message translates to:
  /// **'Salesman'**
  String get salespersonLabel;

  /// No description provided for @salespersonNone.
  ///
  /// In id, this message translates to:
  /// **'Umum (tanpa salesman)'**
  String get salespersonNone;

  /// No description provided for @salespersonSearch.
  ///
  /// In id, this message translates to:
  /// **'Cari salesman'**
  String get salespersonSearch;

  /// No description provided for @salespersonEmpty.
  ///
  /// In id, this message translates to:
  /// **'Salesman tidak ditemukan.'**
  String get salespersonEmpty;

  /// No description provided for @payQuickAmounts.
  ///
  /// In id, this message translates to:
  /// **'Uang diterima'**
  String get payQuickAmounts;

  /// No description provided for @categoryAll.
  ///
  /// In id, this message translates to:
  /// **'Semua'**
  String get categoryAll;

  /// No description provided for @noteLabel.
  ///
  /// In id, this message translates to:
  /// **'Keterangan nota'**
  String get noteLabel;

  /// No description provided for @noteHint.
  ///
  /// In id, this message translates to:
  /// **'Mis. nama pelanggan, titipan, alamat kirim'**
  String get noteHint;

  /// No description provided for @homeGreetMorning.
  ///
  /// In id, this message translates to:
  /// **'Selamat pagi, {name}'**
  String homeGreetMorning(String name);

  /// No description provided for @homeGreetNoon.
  ///
  /// In id, this message translates to:
  /// **'Selamat siang, {name}'**
  String homeGreetNoon(String name);

  /// No description provided for @homeGreetAfternoon.
  ///
  /// In id, this message translates to:
  /// **'Selamat sore, {name}'**
  String homeGreetAfternoon(String name);

  /// No description provided for @homeGreetNight.
  ///
  /// In id, this message translates to:
  /// **'Selamat malam, {name}'**
  String homeGreetNight(String name);

  /// No description provided for @homeTodayTitle.
  ///
  /// In id, this message translates to:
  /// **'Penjualan hari ini'**
  String get homeTodayTitle;

  /// No description provided for @homeTodayNotes.
  ///
  /// In id, this message translates to:
  /// **'Nota'**
  String get homeTodayNotes;

  /// No description provided for @homeShiftLabel.
  ///
  /// In id, this message translates to:
  /// **'Shift'**
  String get homeShiftLabel;

  /// No description provided for @homeStallHint.
  ///
  /// In id, this message translates to:
  /// **'Ketuk untuk mulai berjualan'**
  String get homeStallHint;

  /// No description provided for @errorNoCashMethod.
  ///
  /// In id, this message translates to:
  /// **'Metode pembayaran tunai belum tersedia.'**
  String get errorNoCashMethod;

  /// No description provided for @updateTitle.
  ///
  /// In id, this message translates to:
  /// **'Pembaruan tersedia'**
  String get updateTitle;

  /// No description provided for @updateVersions.
  ///
  /// In id, this message translates to:
  /// **'Versi terpasang {current} → versi baru {latest}'**
  String updateVersions(String current, String latest);

  /// No description provided for @updateBody.
  ///
  /// In id, this message translates to:
  /// **'Perbarui ARUS ke versi terbaru untuk melanjutkan.'**
  String get updateBody;

  /// No description provided for @updateNow.
  ///
  /// In id, this message translates to:
  /// **'Perbarui sekarang'**
  String get updateNow;

  /// No description provided for @updCheckTitle.
  ///
  /// In id, this message translates to:
  /// **'Cek pembaruan'**
  String get updCheckTitle;

  /// No description provided for @updChecking.
  ///
  /// In id, this message translates to:
  /// **'Memeriksa pembaruan…'**
  String get updChecking;

  /// No description provided for @updUpToDate.
  ///
  /// In id, this message translates to:
  /// **'Sudah versi terbaru'**
  String get updUpToDate;

  /// No description provided for @updUpToDateBody.
  ///
  /// In id, this message translates to:
  /// **'ARUS yang Anda pakai sudah versi paling baru.'**
  String get updUpToDateBody;

  /// No description provided for @updFailedTitle.
  ///
  /// In id, this message translates to:
  /// **'Tidak bisa memeriksa'**
  String get updFailedTitle;

  /// No description provided for @updPlayUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Tidak bisa terhubung ke Google Play. Periksa koneksi lalu coba lagi.'**
  String get updPlayUnavailable;

  /// No description provided for @updPlayBody.
  ///
  /// In id, this message translates to:
  /// **'Versi terbaru ARUS tersedia di Google Play. Perbarui untuk mendapat perbaikan dan fitur baru.'**
  String get updPlayBody;

  /// No description provided for @updForcedBody.
  ///
  /// In id, this message translates to:
  /// **'Pembaruan ini wajib dipasang untuk melanjutkan memakai ARUS.'**
  String get updForcedBody;

  /// No description provided for @updLater.
  ///
  /// In id, this message translates to:
  /// **'Nanti'**
  String get updLater;

  /// No description provided for @updReadyTitle.
  ///
  /// In id, this message translates to:
  /// **'Pembaruan siap dipasang'**
  String get updReadyTitle;

  /// No description provided for @updReadyBody.
  ///
  /// In id, this message translates to:
  /// **'Pembaruan sudah diunduh. Mulai ulang aplikasi untuk memasangnya.'**
  String get updReadyBody;

  /// No description provided for @updRestart.
  ///
  /// In id, this message translates to:
  /// **'Mulai ulang & pasang'**
  String get updRestart;

  /// No description provided for @updAvailableBadge.
  ///
  /// In id, this message translates to:
  /// **'Versi baru tersedia'**
  String get updAvailableBadge;

  /// No description provided for @updateRetry.
  ///
  /// In id, this message translates to:
  /// **'Coba lagi'**
  String get updateRetry;

  /// No description provided for @updateDownloading.
  ///
  /// In id, this message translates to:
  /// **'Mengunduh pembaruan…'**
  String get updateDownloading;

  /// No description provided for @updateInstalling.
  ///
  /// In id, this message translates to:
  /// **'Membuka pemasang…'**
  String get updateInstalling;

  /// No description provided for @updatePermission.
  ///
  /// In id, this message translates to:
  /// **'Izinkan ARUS memasang aplikasi pada layar yang terbuka, lalu kembali ke sini dan ketuk Perbarui sekarang.'**
  String get updatePermission;

  /// No description provided for @updateFailed.
  ///
  /// In id, this message translates to:
  /// **'Pembaruan gagal diunduh. Periksa koneksi lalu coba lagi.'**
  String get updateFailed;

  /// No description provided for @appVersion.
  ///
  /// In id, this message translates to:
  /// **'Versi {version}'**
  String appVersion(String version);

  /// No description provided for @serverPresetProd.
  ///
  /// In id, this message translates to:
  /// **'Produksi'**
  String get serverPresetProd;

  /// No description provided for @serverPresetEmulator.
  ///
  /// In id, this message translates to:
  /// **'Emulator'**
  String get serverPresetEmulator;

  /// No description provided for @serverPresetCustom.
  ///
  /// In id, this message translates to:
  /// **'Atau ketik alamat lain:'**
  String get serverPresetCustom;

  /// No description provided for @posPanelVersion.
  ///
  /// In id, this message translates to:
  /// **'Versi aplikasi'**
  String get posPanelVersion;

  /// No description provided for @printerMenu.
  ///
  /// In id, this message translates to:
  /// **'Printer struk'**
  String get printerMenu;

  /// No description provided for @printerTitle.
  ///
  /// In id, this message translates to:
  /// **'Printer struk (Bluetooth)'**
  String get printerTitle;

  /// No description provided for @printerHint.
  ///
  /// In id, this message translates to:
  /// **'Pasangkan printer lebih dulu di Pengaturan Android > Bluetooth, lalu pilih di sini. Pengaturan ini berlaku untuk HP ini saja.'**
  String get printerHint;

  /// No description provided for @printerRefresh.
  ///
  /// In id, this message translates to:
  /// **'Muat ulang daftar'**
  String get printerRefresh;

  /// No description provided for @printerNonePaired.
  ///
  /// In id, this message translates to:
  /// **'Belum ada perangkat Bluetooth yang dipasangkan. Pasangkan printer di Pengaturan Android, lalu muat ulang.'**
  String get printerNonePaired;

  /// No description provided for @printerRename.
  ///
  /// In id, this message translates to:
  /// **'Ubah nama tampilan'**
  String get printerRename;

  /// No description provided for @printerPaper.
  ///
  /// In id, this message translates to:
  /// **'Lebar kertas'**
  String get printerPaper;

  /// No description provided for @printerPaper58.
  ///
  /// In id, this message translates to:
  /// **'58 mm'**
  String get printerPaper58;

  /// No description provided for @printerPaper80.
  ///
  /// In id, this message translates to:
  /// **'80 mm'**
  String get printerPaper80;

  /// No description provided for @printerCut.
  ///
  /// In id, this message translates to:
  /// **'Potong kertas otomatis'**
  String get printerCut;

  /// No description provided for @printerAuto.
  ///
  /// In id, this message translates to:
  /// **'Cetak struk otomatis setelah bayar'**
  String get printerAuto;

  /// No description provided for @voiceKinds.
  ///
  /// In id, this message translates to:
  /// **'Ucapkan nominal untuk metode'**
  String get voiceKinds;

  /// No description provided for @printerTest.
  ///
  /// In id, this message translates to:
  /// **'Tes printer'**
  String get printerTest;

  /// No description provided for @printerTestSent.
  ///
  /// In id, this message translates to:
  /// **'Halaman uji terkirim.'**
  String get printerTestSent;

  /// No description provided for @printerNotConfigured.
  ///
  /// In id, this message translates to:
  /// **'Printer belum dipilih. Pilih printer Bluetooth dulu.'**
  String get printerNotConfigured;

  /// No description provided for @printerPermissionDenied.
  ///
  /// In id, this message translates to:
  /// **'Izin Bluetooth ditolak. Izinkan ARUS memakai Bluetooth di pengaturan aplikasi.'**
  String get printerPermissionDenied;

  /// No description provided for @printerBluetoothOff.
  ///
  /// In id, this message translates to:
  /// **'Bluetooth mati. Nyalakan Bluetooth lalu coba lagi.'**
  String get printerBluetoothOff;

  /// No description provided for @printerConnectFailed.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat terhubung ke printer. Pastikan printer menyala dan berada di dekat HP.'**
  String get printerConnectFailed;

  /// No description provided for @printerWriteFailed.
  ///
  /// In id, this message translates to:
  /// **'Data gagal dikirim ke printer. Periksa printer lalu coba lagi.'**
  String get printerWriteFailed;

  /// No description provided for @printReceipt.
  ///
  /// In id, this message translates to:
  /// **'Cetak struk'**
  String get printReceipt;

  /// No description provided for @printReprint.
  ///
  /// In id, this message translates to:
  /// **'Cetak ulang'**
  String get printReprint;

  /// No description provided for @printPrinting.
  ///
  /// In id, this message translates to:
  /// **'Mencetak…'**
  String get printPrinting;

  /// No description provided for @printFailed.
  ///
  /// In id, this message translates to:
  /// **'Struk gagal dicetak: {error}'**
  String printFailed(String error);

  /// No description provided for @receiptNo.
  ///
  /// In id, this message translates to:
  /// **'No'**
  String get receiptNo;

  /// No description provided for @receiptDate.
  ///
  /// In id, this message translates to:
  /// **'Tgl'**
  String get receiptDate;

  /// No description provided for @receiptCashier.
  ///
  /// In id, this message translates to:
  /// **'Kasir'**
  String get receiptCashier;

  /// No description provided for @receiptMember.
  ///
  /// In id, this message translates to:
  /// **'Member'**
  String get receiptMember;

  /// No description provided for @receiptSalesperson.
  ///
  /// In id, this message translates to:
  /// **'Sales'**
  String get receiptSalesperson;

  /// No description provided for @receiptCopy.
  ///
  /// In id, this message translates to:
  /// **'*** SALINAN KE-{n} ***'**
  String receiptCopy(int n);

  /// No description provided for @receiptVoid.
  ///
  /// In id, this message translates to:
  /// **'*** NOTA DIBATALKAN ***'**
  String get receiptVoid;

  /// No description provided for @receiptSuperseded.
  ///
  /// In id, this message translates to:
  /// **'*** DIGANTI REVISI ***'**
  String get receiptSuperseded;

  /// No description provided for @receiptEraPending.
  ///
  /// In id, this message translates to:
  /// **'*** PERLU DI CEK DI ERAPAY ***'**
  String get receiptEraPending;

  /// No description provided for @receiptLineDiscount.
  ///
  /// In id, this message translates to:
  /// **'Potongan'**
  String get receiptLineDiscount;

  /// No description provided for @receiptSubtotal.
  ///
  /// In id, this message translates to:
  /// **'Subtotal'**
  String get receiptSubtotal;

  /// No description provided for @receiptDiscount.
  ///
  /// In id, this message translates to:
  /// **'Diskon'**
  String get receiptDiscount;

  /// No description provided for @receiptVoucher.
  ///
  /// In id, this message translates to:
  /// **'Kupon {code}'**
  String receiptVoucher(String code);

  /// No description provided for @receiptRedeem.
  ///
  /// In id, this message translates to:
  /// **'Tukar {points} poin'**
  String receiptRedeem(int points);

  /// No description provided for @receiptTaxStore.
  ///
  /// In id, this message translates to:
  /// **'Pajak toko {pct}%'**
  String receiptTaxStore(String pct);

  /// No description provided for @receiptTaxGov.
  ///
  /// In id, this message translates to:
  /// **'Pajak {pct}%'**
  String receiptTaxGov(String pct);

  /// No description provided for @receiptOtherCost.
  ///
  /// In id, this message translates to:
  /// **'Biaya lain'**
  String get receiptOtherCost;

  /// No description provided for @receiptTotal.
  ///
  /// In id, this message translates to:
  /// **'TOTAL'**
  String get receiptTotal;

  /// No description provided for @receiptSurcharge.
  ///
  /// In id, this message translates to:
  /// **'Biaya metode'**
  String get receiptSurcharge;

  /// No description provided for @receiptCharged.
  ///
  /// In id, this message translates to:
  /// **'Total ditagih'**
  String get receiptCharged;

  /// No description provided for @receiptReceivable.
  ///
  /// In id, this message translates to:
  /// **'Piutang'**
  String get receiptReceivable;

  /// No description provided for @receiptDue.
  ///
  /// In id, this message translates to:
  /// **'Jatuh tempo'**
  String get receiptDue;

  /// No description provided for @receiptChange.
  ///
  /// In id, this message translates to:
  /// **'Kembali'**
  String get receiptChange;

  /// No description provided for @receiptSaved.
  ///
  /// In id, this message translates to:
  /// **'Anda hemat'**
  String get receiptSaved;

  /// No description provided for @receiptPointsEarned.
  ///
  /// In id, this message translates to:
  /// **'Poin didapat'**
  String get receiptPointsEarned;

  /// No description provided for @receiptTestTitle.
  ///
  /// In id, this message translates to:
  /// **'Halaman uji printer'**
  String get receiptTestTitle;

  /// No description provided for @salesFrom.
  ///
  /// In id, this message translates to:
  /// **'Dari'**
  String get salesFrom;

  /// No description provided for @salesTo.
  ///
  /// In id, this message translates to:
  /// **'Sampai'**
  String get salesTo;

  /// No description provided for @salesPresetToday.
  ///
  /// In id, this message translates to:
  /// **'Hari ini'**
  String get salesPresetToday;

  /// No description provided for @salesRangeInvalid.
  ///
  /// In id, this message translates to:
  /// **'Waktu akhir harus setelah waktu awal.'**
  String get salesRangeInvalid;

  /// No description provided for @salesRangeTooLong.
  ///
  /// In id, this message translates to:
  /// **'Rentang maksimal 62 hari.'**
  String get salesRangeTooLong;

  /// No description provided for @salesPrintRecap.
  ///
  /// In id, this message translates to:
  /// **'Cetak rekap'**
  String get salesPrintRecap;

  /// No description provided for @salesMethodsTitle.
  ///
  /// In id, this message translates to:
  /// **'Laporan per metode bayar'**
  String get salesMethodsTitle;

  /// No description provided for @salesMethodNotes.
  ///
  /// In id, this message translates to:
  /// **'{count} nota'**
  String salesMethodNotes(String count);

  /// No description provided for @salesDrawerTitle.
  ///
  /// In id, this message translates to:
  /// **'Seharusnya ada (cek fisik)'**
  String get salesDrawerTitle;

  /// No description provided for @salesFlowsTitle.
  ///
  /// In id, this message translates to:
  /// **'Uang lain lewat kasir ini'**
  String get salesFlowsTitle;

  /// No description provided for @salesReturnsRow.
  ///
  /// In id, this message translates to:
  /// **'Retur ({count})'**
  String salesReturnsRow(String count);

  /// No description provided for @salesNetTotal.
  ///
  /// In id, this message translates to:
  /// **'Penjualan bersih setelah retur'**
  String get salesNetTotal;

  /// No description provided for @salesCreditRow.
  ///
  /// In id, this message translates to:
  /// **'Piutang'**
  String get salesCreditRow;

  /// No description provided for @salesSurchargeRow.
  ///
  /// In id, this message translates to:
  /// **'Biaya metode (pelanggan)'**
  String get salesSurchargeRow;

  /// No description provided for @flowReceivablePayment.
  ///
  /// In id, this message translates to:
  /// **'Bayar piutang'**
  String get flowReceivablePayment;

  /// No description provided for @flowDepositTopup.
  ///
  /// In id, this message translates to:
  /// **'Top-up deposit'**
  String get flowDepositTopup;

  /// No description provided for @flowDepositWithdraw.
  ///
  /// In id, this message translates to:
  /// **'Tarik deposit'**
  String get flowDepositWithdraw;

  /// No description provided for @flowSaleReturn.
  ///
  /// In id, this message translates to:
  /// **'Dana kembali retur jual'**
  String get flowSaleReturn;

  /// No description provided for @flowPayablePayment.
  ///
  /// In id, this message translates to:
  /// **'Bayar hutang pemasok'**
  String get flowPayablePayment;

  /// No description provided for @flowPurchaseReturn.
  ///
  /// In id, this message translates to:
  /// **'Dana kembali retur beli'**
  String get flowPurchaseReturn;

  /// No description provided for @flowSupplierCashout.
  ///
  /// In id, this message translates to:
  /// **'Pencairan kredit pemasok'**
  String get flowSupplierCashout;

  /// No description provided for @flowReservationDeposit.
  ///
  /// In id, this message translates to:
  /// **'DP reservasi diterima'**
  String get flowReservationDeposit;

  /// No description provided for @flowReservationRefund.
  ///
  /// In id, this message translates to:
  /// **'DP reservasi dikembalikan'**
  String get flowReservationRefund;

  /// No description provided for @recapTitle.
  ///
  /// In id, this message translates to:
  /// **'REKAP PENJUALAN'**
  String get recapTitle;

  /// No description provided for @recapCashier.
  ///
  /// In id, this message translates to:
  /// **'Kasir'**
  String get recapCashier;

  /// No description provided for @recapPeriod.
  ///
  /// In id, this message translates to:
  /// **'Periode'**
  String get recapPeriod;

  /// No description provided for @recapCount.
  ///
  /// In id, this message translates to:
  /// **'Jumlah nota'**
  String get recapCount;

  /// No description provided for @recapVoided.
  ///
  /// In id, this message translates to:
  /// **'Nota batal'**
  String get recapVoided;

  /// No description provided for @recapRevenue.
  ///
  /// In id, this message translates to:
  /// **'OMZET'**
  String get recapRevenue;

  /// No description provided for @recapByMethod.
  ///
  /// In id, this message translates to:
  /// **'Penjualan per metode'**
  String get recapByMethod;

  /// No description provided for @itemAddTooltip.
  ///
  /// In id, this message translates to:
  /// **'Tambah barang'**
  String get itemAddTooltip;

  /// No description provided for @itemAddTitle.
  ///
  /// In id, this message translates to:
  /// **'Tambah barang baru'**
  String get itemAddTitle;

  /// No description provided for @itemName.
  ///
  /// In id, this message translates to:
  /// **'Nama barang'**
  String get itemName;

  /// No description provided for @itemSellPrice.
  ///
  /// In id, this message translates to:
  /// **'Harga jual'**
  String get itemSellPrice;

  /// No description provided for @itemCost.
  ///
  /// In id, this message translates to:
  /// **'Harga modal'**
  String get itemCost;

  /// No description provided for @itemUnit.
  ///
  /// In id, this message translates to:
  /// **'Satuan'**
  String get itemUnit;

  /// No description provided for @itemCategory.
  ///
  /// In id, this message translates to:
  /// **'Kategori (opsional)'**
  String get itemCategory;

  /// No description provided for @itemCategoryNone.
  ///
  /// In id, this message translates to:
  /// **'Tanpa kategori'**
  String get itemCategoryNone;

  /// No description provided for @itemAddUnit.
  ///
  /// In id, this message translates to:
  /// **'Tambah satuan'**
  String get itemAddUnit;

  /// No description provided for @itemAddCategory.
  ///
  /// In id, this message translates to:
  /// **'Tambah kategori'**
  String get itemAddCategory;

  /// No description provided for @itemMasterName.
  ///
  /// In id, this message translates to:
  /// **'Nama'**
  String get itemMasterName;

  /// No description provided for @itemBarcode.
  ///
  /// In id, this message translates to:
  /// **'Barcode (opsional)'**
  String get itemBarcode;

  /// No description provided for @itemKind.
  ///
  /// In id, this message translates to:
  /// **'Jenis'**
  String get itemKind;

  /// No description provided for @itemKindGoods.
  ///
  /// In id, this message translates to:
  /// **'Barang'**
  String get itemKindGoods;

  /// No description provided for @itemKindService.
  ///
  /// In id, this message translates to:
  /// **'Jasa'**
  String get itemKindService;

  /// No description provided for @itemInitialStock.
  ///
  /// In id, this message translates to:
  /// **'Stok awal (opsional)'**
  String get itemInitialStock;

  /// No description provided for @itemAllowNegative.
  ///
  /// In id, this message translates to:
  /// **'Boleh stok minus'**
  String get itemAllowNegative;

  /// No description provided for @itemAllowNegativeHint.
  ///
  /// In id, this message translates to:
  /// **'Barang tetap bisa dijual walau stok belum diisi; stok jadi minus sampai ada pembelian.'**
  String get itemAllowNegativeHint;

  /// No description provided for @itemStockHint.
  ///
  /// In id, this message translates to:
  /// **'Tanpa stok awal dan tanpa stok minus, barang belum bisa dijual sampai stok diisi.'**
  String get itemStockHint;

  /// No description provided for @itemServiceHint.
  ///
  /// In id, this message translates to:
  /// **'Jasa tidak memakai stok.'**
  String get itemServiceHint;

  /// No description provided for @itemSaved.
  ///
  /// In id, this message translates to:
  /// **'{name} ditambahkan'**
  String itemSaved(String name);

  /// No description provided for @itemRequired.
  ///
  /// In id, this message translates to:
  /// **'Wajib diisi'**
  String get itemRequired;

  /// No description provided for @itemInvalidNumber.
  ///
  /// In id, this message translates to:
  /// **'Angka tidak valid'**
  String get itemInvalidNumber;

  /// No description provided for @itemNoUnits.
  ///
  /// In id, this message translates to:
  /// **'Belum ada satuan. Tambahkan satuan di web terlebih dulu.'**
  String get itemNoUnits;

  /// No description provided for @itemScanBarcode.
  ///
  /// In id, this message translates to:
  /// **'Pindai barcode'**
  String get itemScanBarcode;

  /// No description provided for @itemScanned.
  ///
  /// In id, this message translates to:
  /// **'Barcode terbaca'**
  String get itemScanned;

  /// No description provided for @itemLoadFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal memuat satuan/kategori.'**
  String get itemLoadFailed;

  /// No description provided for @reportToday.
  ///
  /// In id, this message translates to:
  /// **'Hari ini'**
  String get reportToday;

  /// No description provided for @report7Days.
  ///
  /// In id, this message translates to:
  /// **'7 hari'**
  String get report7Days;

  /// No description provided for @reportThisMonth.
  ///
  /// In id, this message translates to:
  /// **'Bulan ini'**
  String get reportThisMonth;

  /// No description provided for @reportLastMonth.
  ///
  /// In id, this message translates to:
  /// **'Bulan lalu'**
  String get reportLastMonth;

  /// No description provided for @reportCustom.
  ///
  /// In id, this message translates to:
  /// **'Pilih tanggal'**
  String get reportCustom;

  /// No description provided for @reportAllOutlets.
  ///
  /// In id, this message translates to:
  /// **'Semua cabang'**
  String get reportAllOutlets;

  /// No description provided for @reportEmpty.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada penjualan pada rentang ini.'**
  String get reportEmpty;

  /// No description provided for @menuItems.
  ///
  /// In id, this message translates to:
  /// **'Barang'**
  String get menuItems;

  /// No description provided for @menuSales.
  ///
  /// In id, this message translates to:
  /// **'Laporan'**
  String get menuSales;

  /// No description provided for @reportItems.
  ///
  /// In id, this message translates to:
  /// **'Laporan Barang'**
  String get reportItems;

  /// No description provided for @reportSales.
  ///
  /// In id, this message translates to:
  /// **'Laporan Penjualan'**
  String get reportSales;

  /// No description provided for @reportPerInvoice.
  ///
  /// In id, this message translates to:
  /// **'Laporan per faktur'**
  String get reportPerInvoice;

  /// No description provided for @reportTopItems.
  ///
  /// In id, this message translates to:
  /// **'Barang terlaris'**
  String get reportTopItems;

  /// No description provided for @reportSalesDetail.
  ///
  /// In id, this message translates to:
  /// **'Penjualan detail'**
  String get reportSalesDetail;

  /// No description provided for @reportByDate.
  ///
  /// In id, this message translates to:
  /// **'Per tanggal'**
  String get reportByDate;

  /// No description provided for @reportInvoiceDetail.
  ///
  /// In id, this message translates to:
  /// **'Per faktur detail'**
  String get reportInvoiceDetail;

  /// No description provided for @reportCashiers.
  ///
  /// In id, this message translates to:
  /// **'Per kasir'**
  String get reportCashiers;

  /// No description provided for @reportCustomers.
  ///
  /// In id, this message translates to:
  /// **'Omset pelanggan'**
  String get reportCustomers;

  /// No description provided for @reportCustomerInvoices.
  ///
  /// In id, this message translates to:
  /// **'Pelanggan per faktur'**
  String get reportCustomerInvoices;

  /// No description provided for @reportExpected.
  ///
  /// In id, this message translates to:
  /// **'Seharusnya'**
  String get reportExpected;

  /// No description provided for @reportCounted.
  ///
  /// In id, this message translates to:
  /// **'Fisik'**
  String get reportCounted;

  /// No description provided for @reportDiff.
  ///
  /// In id, this message translates to:
  /// **'Selisih'**
  String get reportDiff;

  /// No description provided for @reportInvoiceCount.
  ///
  /// In id, this message translates to:
  /// **'{count} faktur'**
  String reportInvoiceCount(String count);

  /// No description provided for @reportComingSoon.
  ///
  /// In id, this message translates to:
  /// **'Segera hadir.'**
  String get reportComingSoon;

  /// No description provided for @reportLoadMore.
  ///
  /// In id, this message translates to:
  /// **'Muat lagi'**
  String get reportLoadMore;

  /// No description provided for @menuAll.
  ///
  /// In id, this message translates to:
  /// **'Semua menu'**
  String get menuAll;

  /// No description provided for @menuPurchases.
  ///
  /// In id, this message translates to:
  /// **'Pembelian'**
  String get menuPurchases;

  /// No description provided for @itemsTitle.
  ///
  /// In id, this message translates to:
  /// **'Barang'**
  String get itemsTitle;

  /// No description provided for @itemsSearch.
  ///
  /// In id, this message translates to:
  /// **'Cari nama, kode, atau barcode'**
  String get itemsSearch;

  /// No description provided for @itemsEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada barang.'**
  String get itemsEmpty;

  /// No description provided for @itemsTabActive.
  ///
  /// In id, this message translates to:
  /// **'Aktif'**
  String get itemsTabActive;

  /// No description provided for @itemsTabArchived.
  ///
  /// In id, this message translates to:
  /// **'Diarsipkan'**
  String get itemsTabArchived;

  /// No description provided for @itemsEdit.
  ///
  /// In id, this message translates to:
  /// **'Ubah barang'**
  String get itemsEdit;

  /// No description provided for @itemsArchive.
  ///
  /// In id, this message translates to:
  /// **'Arsipkan'**
  String get itemsArchive;

  /// No description provided for @itemsRestore.
  ///
  /// In id, this message translates to:
  /// **'Aktifkan kembali'**
  String get itemsRestore;

  /// No description provided for @itemsArchiveAsk.
  ///
  /// In id, this message translates to:
  /// **'Arsipkan {name}? Barang tidak muncul di kasir, riwayat transaksi tetap aman.'**
  String itemsArchiveAsk(String name);

  /// No description provided for @itemsArchived.
  ///
  /// In id, this message translates to:
  /// **'{name} diarsipkan'**
  String itemsArchived(String name);

  /// No description provided for @itemsRestored.
  ///
  /// In id, this message translates to:
  /// **'{name} diaktifkan kembali'**
  String itemsRestored(String name);

  /// No description provided for @itemsUpdated.
  ///
  /// In id, this message translates to:
  /// **'{name} diperbarui'**
  String itemsUpdated(String name);

  /// No description provided for @itemsStock.
  ///
  /// In id, this message translates to:
  /// **'Stok {qty}'**
  String itemsStock(String qty);

  /// No description provided for @itemsEditTitle.
  ///
  /// In id, this message translates to:
  /// **'Ubah barang'**
  String get itemsEditTitle;

  /// No description provided for @itemsCostNote.
  ///
  /// In id, this message translates to:
  /// **'Harga modal berubah lewat pembelian, bukan dari sini.'**
  String get itemsCostNote;

  /// No description provided for @itemsArchivedHint.
  ///
  /// In id, this message translates to:
  /// **'Menampilkan maksimal 30 barang diarsipkan; persempit dengan pencarian.'**
  String get itemsArchivedHint;

  /// No description provided for @commonCancel.
  ///
  /// In id, this message translates to:
  /// **'Batal'**
  String get commonCancel;

  /// No description provided for @commonSave.
  ///
  /// In id, this message translates to:
  /// **'Simpan'**
  String get commonSave;

  /// No description provided for @commonRetry.
  ///
  /// In id, this message translates to:
  /// **'Coba lagi'**
  String get commonRetry;

  /// No description provided for @purTitle.
  ///
  /// In id, this message translates to:
  /// **'Pembelian'**
  String get purTitle;

  /// No description provided for @purAdd.
  ///
  /// In id, this message translates to:
  /// **'Pembelian baru'**
  String get purAdd;

  /// No description provided for @purCashNote.
  ///
  /// In id, this message translates to:
  /// **'Pembelian dari HP selalu tunai dan langsung menambah stok.'**
  String get purCashNote;

  /// No description provided for @purSupplier.
  ///
  /// In id, this message translates to:
  /// **'Pemasok'**
  String get purSupplier;

  /// No description provided for @purPickSupplier.
  ///
  /// In id, this message translates to:
  /// **'Pilih pemasok'**
  String get purPickSupplier;

  /// No description provided for @purSearchSupplier.
  ///
  /// In id, this message translates to:
  /// **'Cari pemasok'**
  String get purSearchSupplier;

  /// No description provided for @purNoSupplier.
  ///
  /// In id, this message translates to:
  /// **'Pemasok tidak ditemukan.'**
  String get purNoSupplier;

  /// No description provided for @purAddSupplier.
  ///
  /// In id, this message translates to:
  /// **'Tambah pemasok'**
  String get purAddSupplier;

  /// No description provided for @purSupplierName.
  ///
  /// In id, this message translates to:
  /// **'Nama pemasok'**
  String get purSupplierName;

  /// No description provided for @purDate.
  ///
  /// In id, this message translates to:
  /// **'Tanggal'**
  String get purDate;

  /// No description provided for @purInvoiceNo.
  ///
  /// In id, this message translates to:
  /// **'No. faktur pemasok (opsional)'**
  String get purInvoiceNo;

  /// No description provided for @purNote.
  ///
  /// In id, this message translates to:
  /// **'Catatan (opsional)'**
  String get purNote;

  /// No description provided for @purLines.
  ///
  /// In id, this message translates to:
  /// **'Barang dibeli'**
  String get purLines;

  /// No description provided for @purAddItem.
  ///
  /// In id, this message translates to:
  /// **'Tambah barang'**
  String get purAddItem;

  /// No description provided for @purSearchItem.
  ///
  /// In id, this message translates to:
  /// **'Cari barang'**
  String get purSearchItem;

  /// No description provided for @purQty.
  ///
  /// In id, this message translates to:
  /// **'Qty'**
  String get purQty;

  /// No description provided for @purPrice.
  ///
  /// In id, this message translates to:
  /// **'Harga beli'**
  String get purPrice;

  /// No description provided for @purSubtotal.
  ///
  /// In id, this message translates to:
  /// **'Subtotal'**
  String get purSubtotal;

  /// No description provided for @purTax.
  ///
  /// In id, this message translates to:
  /// **'PPN'**
  String get purTax;

  /// No description provided for @purOtherCost.
  ///
  /// In id, this message translates to:
  /// **'Biaya lain'**
  String get purOtherCost;

  /// No description provided for @purTotal.
  ///
  /// In id, this message translates to:
  /// **'Total tunai'**
  String get purTotal;

  /// No description provided for @purSave.
  ///
  /// In id, this message translates to:
  /// **'Simpan pembelian'**
  String get purSave;

  /// No description provided for @purSaved.
  ///
  /// In id, this message translates to:
  /// **'Pembelian {doc} tersimpan, stok bertambah'**
  String purSaved(String doc);

  /// No description provided for @purNoLines.
  ///
  /// In id, this message translates to:
  /// **'Tambah minimal satu barang.'**
  String get purNoLines;

  /// No description provided for @purNeedSupplier.
  ///
  /// In id, this message translates to:
  /// **'Pilih pemasok dulu.'**
  String get purNeedSupplier;

  /// No description provided for @purBadLine.
  ///
  /// In id, this message translates to:
  /// **'Qty harus lebih dari 0 dan harga tidak boleh kosong.'**
  String get purBadLine;

  /// No description provided for @purEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada pembelian pada rentang ini.'**
  String get purEmpty;

  /// No description provided for @purSummary.
  ///
  /// In id, this message translates to:
  /// **'{count} pembelian, {total}'**
  String purSummary(String count, String total);

  /// No description provided for @purRange30.
  ///
  /// In id, this message translates to:
  /// **'30 hari'**
  String get purRange30;

  /// No description provided for @purDetailTitle.
  ///
  /// In id, this message translates to:
  /// **'Detail pembelian'**
  String get purDetailTitle;

  /// No description provided for @purEdit.
  ///
  /// In id, this message translates to:
  /// **'Ubah'**
  String get purEdit;

  /// No description provided for @purEditTitle.
  ///
  /// In id, this message translates to:
  /// **'Ubah pembelian'**
  String get purEditTitle;

  /// No description provided for @purVoid.
  ///
  /// In id, this message translates to:
  /// **'Batalkan'**
  String get purVoid;

  /// No description provided for @purVoidAsk.
  ///
  /// In id, this message translates to:
  /// **'Batalkan pembelian {doc}? Stok akan dikurangi lagi.'**
  String purVoidAsk(String doc);

  /// No description provided for @purReason.
  ///
  /// In id, this message translates to:
  /// **'Alasan (minimal 3 huruf)'**
  String get purReason;

  /// No description provided for @purVoided.
  ///
  /// In id, this message translates to:
  /// **'Pembelian dibatalkan'**
  String get purVoided;

  /// No description provided for @purEdited.
  ///
  /// In id, this message translates to:
  /// **'Pembelian diperbarui'**
  String get purEdited;

  /// No description provided for @purStatusVoid.
  ///
  /// In id, this message translates to:
  /// **'BATAL'**
  String get purStatusVoid;

  /// No description provided for @purStatusRevised.
  ///
  /// In id, this message translates to:
  /// **'DIREVISI'**
  String get purStatusRevised;

  /// No description provided for @purVoidReason.
  ///
  /// In id, this message translates to:
  /// **'Alasan batal: {reason}'**
  String purVoidReason(String reason);

  /// No description provided for @purBy.
  ///
  /// In id, this message translates to:
  /// **'Dicatat oleh {name}'**
  String purBy(String name);

  /// No description provided for @errorPurchaseNotEditable.
  ///
  /// In id, this message translates to:
  /// **'Nota ini tidak dapat diubah lagi (sudah dibatalkan atau digantikan revisi).'**
  String get errorPurchaseNotEditable;

  /// No description provided for @errorPurchaseHasReturns.
  ///
  /// In id, this message translates to:
  /// **'Nota ini sudah diretur; batalkan returnya dulu.'**
  String get errorPurchaseHasReturns;

  /// No description provided for @errorItemUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Barang tidak tersedia untuk pembelian.'**
  String get errorItemUnavailable;

  /// No description provided for @errorCodeTaken.
  ///
  /// In id, this message translates to:
  /// **'Kode barang sudah dipakai.'**
  String get errorCodeTaken;

  /// No description provided for @errorEditWindowClosed.
  ///
  /// In id, this message translates to:
  /// **'Batas waktu edit sudah lewat.'**
  String get errorEditWindowClosed;

  /// No description provided for @errorPlanTxLimit.
  ///
  /// In id, this message translates to:
  /// **'Batas transaksi harian paket Anda tercapai. Upgrade paket di menu Langganan untuk menambah batas.'**
  String get errorPlanTxLimit;

  /// No description provided for @errorPlanItemLimit.
  ///
  /// In id, this message translates to:
  /// **'Batas jumlah barang aktif paket Anda tercapai. Arsipkan barang yang tidak dipakai atau upgrade paket di menu Langganan.'**
  String get errorPlanItemLimit;

  /// No description provided for @errorPlanUserLimit.
  ///
  /// In id, this message translates to:
  /// **'Batas jumlah pengguna paket Anda tercapai. Upgrade paket di menu Langganan atau nonaktifkan pengguna lain.'**
  String get errorPlanUserLimit;

  /// No description provided for @errorStockReverse.
  ///
  /// In id, this message translates to:
  /// **'Stok tidak cukup untuk membalik nota ini (sebagian sudah terjual).'**
  String get errorStockReverse;

  /// No description provided for @menuSettlement.
  ///
  /// In id, this message translates to:
  /// **'Settlement'**
  String get menuSettlement;

  /// No description provided for @setTitle.
  ///
  /// In id, this message translates to:
  /// **'Settlement EraPay'**
  String get setTitle;

  /// No description provided for @setCheck.
  ///
  /// In id, this message translates to:
  /// **'Cek'**
  String get setCheck;

  /// No description provided for @setChecking.
  ///
  /// In id, this message translates to:
  /// **'Mengecek ke EraPay...'**
  String get setChecking;

  /// No description provided for @setArus.
  ///
  /// In id, this message translates to:
  /// **'UANG ARUS'**
  String get setArus;

  /// No description provided for @setEra.
  ///
  /// In id, this message translates to:
  /// **'UANG ERAPAY'**
  String get setEra;

  /// No description provided for @setArusHint.
  ///
  /// In id, this message translates to:
  /// **'QRIS pada nota aktif'**
  String get setArusHint;

  /// No description provided for @setEraHint.
  ///
  /// In id, this message translates to:
  /// **'Tagihan lunas di EraPay'**
  String get setEraHint;

  /// No description provided for @setMatchedAll.
  ///
  /// In id, this message translates to:
  /// **'Cocok: uang ARUS sama dengan uang EraPay.'**
  String get setMatchedAll;

  /// No description provided for @setDiffMore.
  ///
  /// In id, this message translates to:
  /// **'Selisih {amount}: ada uang lunas di EraPay yang belum tercatat sebagai nota aktif.'**
  String setDiffMore(String amount);

  /// No description provided for @setDiffLess.
  ///
  /// In id, this message translates to:
  /// **'Selisih {amount}: ada nota QRIS yang belum lunas di EraPay.'**
  String setDiffLess(String amount);

  /// No description provided for @setCount.
  ///
  /// In id, this message translates to:
  /// **'{count} transaksi'**
  String setCount(String count);

  /// No description provided for @setFilterAll.
  ///
  /// In id, this message translates to:
  /// **'Semua'**
  String get setFilterAll;

  /// No description provided for @setFilterAttention.
  ///
  /// In id, this message translates to:
  /// **'Perlu dicek'**
  String get setFilterAttention;

  /// No description provided for @setFilterWaiting.
  ///
  /// In id, this message translates to:
  /// **'Menunggu'**
  String get setFilterWaiting;

  /// No description provided for @setFilterMatched.
  ///
  /// In id, this message translates to:
  /// **'Cocok'**
  String get setFilterMatched;

  /// No description provided for @setColArus.
  ///
  /// In id, this message translates to:
  /// **'ARUS'**
  String get setColArus;

  /// No description provided for @setColEra.
  ///
  /// In id, this message translates to:
  /// **'ERAPAY'**
  String get setColEra;

  /// No description provided for @setStatusLabel.
  ///
  /// In id, this message translates to:
  /// **'Status'**
  String get setStatusLabel;

  /// No description provided for @setIdLabel.
  ///
  /// In id, this message translates to:
  /// **'ID EraPay'**
  String get setIdLabel;

  /// No description provided for @setIdCopied.
  ///
  /// In id, this message translates to:
  /// **'ID disalin'**
  String get setIdCopied;

  /// No description provided for @setNoId.
  ///
  /// In id, this message translates to:
  /// **'Belum ada ID'**
  String get setNoId;

  /// No description provided for @setStateMatched.
  ///
  /// In id, this message translates to:
  /// **'Cocok'**
  String get setStateMatched;

  /// No description provided for @setStateMatchedSub.
  ///
  /// In id, this message translates to:
  /// **'Lunas di EraPay dan tercatat di nota'**
  String get setStateMatchedSub;

  /// No description provided for @setStateWaiting.
  ///
  /// In id, this message translates to:
  /// **'Menunggu'**
  String get setStateWaiting;

  /// No description provided for @setStateWaitingSub.
  ///
  /// In id, this message translates to:
  /// **'EraPay belum memutuskan (QR belum dibayar)'**
  String get setStateWaitingSub;

  /// No description provided for @setStateOrphan.
  ///
  /// In id, this message translates to:
  /// **'Belum tercatat'**
  String get setStateOrphan;

  /// No description provided for @setStateOrphanSub.
  ///
  /// In id, this message translates to:
  /// **'Lunas di EraPay tetapi belum jadi nota'**
  String get setStateOrphanSub;

  /// No description provided for @setStateRefund.
  ///
  /// In id, this message translates to:
  /// **'Perlu refund'**
  String get setStateRefund;

  /// No description provided for @setStateRefundSub.
  ///
  /// In id, this message translates to:
  /// **'Nota dibatalkan, uang masih di EraPay'**
  String get setStateRefundSub;

  /// No description provided for @setStateUnpaid.
  ///
  /// In id, this message translates to:
  /// **'Tidak lunas'**
  String get setStateUnpaid;

  /// No description provided for @setStateUnpaidSub.
  ///
  /// In id, this message translates to:
  /// **'Nota ada tetapi EraPay gagal atau kedaluwarsa'**
  String get setStateUnpaidSub;

  /// No description provided for @setStateClosed.
  ///
  /// In id, this message translates to:
  /// **'Tidak dibayar'**
  String get setStateClosed;

  /// No description provided for @setStateClosedSub.
  ///
  /// In id, this message translates to:
  /// **'Tagihan gagal atau kedaluwarsa, tidak ada uang'**
  String get setStateClosedSub;

  /// No description provided for @setEraSucceeded.
  ///
  /// In id, this message translates to:
  /// **'Lunas'**
  String get setEraSucceeded;

  /// No description provided for @setEraPending.
  ///
  /// In id, this message translates to:
  /// **'Menunggu'**
  String get setEraPending;

  /// No description provided for @setEraFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal'**
  String get setEraFailed;

  /// No description provided for @setEraExpired.
  ///
  /// In id, this message translates to:
  /// **'Kedaluwarsa'**
  String get setEraExpired;

  /// No description provided for @setEraCancelled.
  ///
  /// In id, this message translates to:
  /// **'Dibatalkan'**
  String get setEraCancelled;

  /// No description provided for @setEraUnknown.
  ///
  /// In id, this message translates to:
  /// **'Belum pasti'**
  String get setEraUnknown;

  /// No description provided for @setNotConfigured.
  ///
  /// In id, this message translates to:
  /// **'EraPay belum dipasang untuk toko ini. Pasang API key di Metode Pembayaran (web).'**
  String get setNotConfigured;

  /// No description provided for @setEmpty.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada transaksi QRIS EraPay pada rentang ini.'**
  String get setEmpty;

  /// No description provided for @setRefreshed.
  ///
  /// In id, this message translates to:
  /// **'Status diperbarui dari EraPay: {count} transaksi'**
  String setRefreshed(String count);

  /// No description provided for @setTruncated.
  ///
  /// In id, this message translates to:
  /// **'Daftar dipotong 300 transaksi terbaru; persempit rentang tanggal.'**
  String get setTruncated;

  /// No description provided for @setNote.
  ///
  /// In id, this message translates to:
  /// **'Uang EraPay = tagihan berstatus lunas di EraPay. Pencairan ke rekening bank mengikuti jadwal EraPay dan belum tersedia di sini.'**
  String get setNote;

  /// No description provided for @loginOrEmail.
  ///
  /// In id, this message translates to:
  /// **'atau masuk dengan email'**
  String get loginOrEmail;

  /// No description provided for @loginGoogle.
  ///
  /// In id, this message translates to:
  /// **'Masuk dengan Google'**
  String get loginGoogle;

  /// No description provided for @googleCancelled.
  ///
  /// In id, this message translates to:
  /// **'Login Google dibatalkan.'**
  String get googleCancelled;

  /// No description provided for @googleFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal masuk dengan Google. Coba lagi.'**
  String get googleFailed;

  /// No description provided for @mfaTitle.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi dua langkah'**
  String get mfaTitle;

  /// No description provided for @mfaIntro.
  ///
  /// In id, this message translates to:
  /// **'Masukkan kode 6 digit dari aplikasi autentikator Anda, atau salah satu kode pemulihan.'**
  String get mfaIntro;

  /// No description provided for @mfaCode.
  ///
  /// In id, this message translates to:
  /// **'Kode verifikasi'**
  String get mfaCode;

  /// No description provided for @mfaSubmit.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi'**
  String get mfaSubmit;

  /// No description provided for @mfaCancel.
  ///
  /// In id, this message translates to:
  /// **'Batal'**
  String get mfaCancel;

  /// No description provided for @errorMfaCodeInvalid.
  ///
  /// In id, this message translates to:
  /// **'Kode verifikasi salah.'**
  String get errorMfaCodeInvalid;

  /// No description provided for @errorMfaTokenInvalid.
  ///
  /// In id, this message translates to:
  /// **'Sesi verifikasi berakhir. Silakan masuk kembali.'**
  String get errorMfaTokenInvalid;

  /// No description provided for @errorMfaCodeInvalidLeft.
  ///
  /// In id, this message translates to:
  /// **'Kode verifikasi salah. Sisa {count} percobaan sebelum dikunci sementara.'**
  String errorMfaCodeInvalidLeft(int count);

  /// No description provided for @googleRegTitle.
  ///
  /// In id, this message translates to:
  /// **'Daftar dengan Google'**
  String get googleRegTitle;

  /// No description provided for @googleRegIntro.
  ///
  /// In id, this message translates to:
  /// **'Lengkapi data usaha untuk membuat akun ARUS.'**
  String get googleRegIntro;

  /// No description provided for @googleRegBusiness.
  ///
  /// In id, this message translates to:
  /// **'Nama bisnis'**
  String get googleRegBusiness;

  /// No description provided for @googleRegOutlet.
  ///
  /// In id, this message translates to:
  /// **'Nama outlet'**
  String get googleRegOutlet;

  /// No description provided for @googleRegPhone.
  ///
  /// In id, this message translates to:
  /// **'Nomor telepon'**
  String get googleRegPhone;

  /// No description provided for @googleRegTerms.
  ///
  /// In id, this message translates to:
  /// **'Saya menyetujui Syarat Layanan dan Kebijakan Privasi'**
  String get googleRegTerms;

  /// No description provided for @googleRegSubmit.
  ///
  /// In id, this message translates to:
  /// **'Daftar'**
  String get googleRegSubmit;

  /// No description provided for @googleRegRequired.
  ///
  /// In id, this message translates to:
  /// **'Wajib diisi.'**
  String get googleRegRequired;

  /// No description provided for @googleRegTermsRequired.
  ///
  /// In id, this message translates to:
  /// **'Anda harus menyetujui syarat.'**
  String get googleRegTermsRequired;

  /// No description provided for @errorGoogleNotRegistered.
  ///
  /// In id, this message translates to:
  /// **'Akun Google ini belum terdaftar.'**
  String get errorGoogleNotRegistered;

  /// No description provided for @errorGoogleInvalidToken.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Google gagal atau kedaluwarsa. Coba lagi.'**
  String get errorGoogleInvalidToken;

  /// No description provided for @errorGoogleEmailUnverified.
  ///
  /// In id, this message translates to:
  /// **'Email akun Google Anda belum terverifikasi.'**
  String get errorGoogleEmailUnverified;

  /// No description provided for @errorGoogleLinked.
  ///
  /// In id, this message translates to:
  /// **'Akun ini sudah tertaut ke akun Google lain.'**
  String get errorGoogleLinked;

  /// No description provided for @errorGoogleDisabled.
  ///
  /// In id, this message translates to:
  /// **'Login dengan Google belum diaktifkan.'**
  String get errorGoogleDisabled;

  /// No description provided for @errorEmailTaken.
  ///
  /// In id, this message translates to:
  /// **'Email ini sudah terdaftar. Silakan masuk.'**
  String get errorEmailTaken;

  /// No description provided for @loginEraya.
  ///
  /// In id, this message translates to:
  /// **'Masuk dengan Eraya'**
  String get loginEraya;

  /// No description provided for @erayaCancelled.
  ///
  /// In id, this message translates to:
  /// **'Login Eraya dibatalkan.'**
  String get erayaCancelled;

  /// No description provided for @erayaFailed.
  ///
  /// In id, this message translates to:
  /// **'Gagal masuk dengan Eraya. Coba lagi.'**
  String get erayaFailed;

  /// No description provided for @erayaRegTitle.
  ///
  /// In id, this message translates to:
  /// **'Daftar dengan Eraya'**
  String get erayaRegTitle;

  /// No description provided for @errorErayaNotRegistered.
  ///
  /// In id, this message translates to:
  /// **'Akun Eraya ini belum terdaftar.'**
  String get errorErayaNotRegistered;

  /// No description provided for @errorErayaInvalidToken.
  ///
  /// In id, this message translates to:
  /// **'Verifikasi Eraya gagal atau kedaluwarsa. Coba lagi.'**
  String get errorErayaInvalidToken;

  /// No description provided for @errorErayaEmailUnverified.
  ///
  /// In id, this message translates to:
  /// **'Email akun Eraya Anda belum terverifikasi.'**
  String get errorErayaEmailUnverified;

  /// No description provided for @errorErayaLinked.
  ///
  /// In id, this message translates to:
  /// **'Akun ini sudah tertaut ke akun Eraya lain.'**
  String get errorErayaLinked;

  /// No description provided for @errorErayaDisabled.
  ///
  /// In id, this message translates to:
  /// **'Login dengan Eraya belum diaktifkan.'**
  String get errorErayaDisabled;

  /// No description provided for @halloArusEmpty.
  ///
  /// In id, this message translates to:
  /// **'Tanya apa saja soal usaha Anda: omzet, stok, pembelian.'**
  String get halloArusEmpty;

  /// No description provided for @halloArusHint.
  ///
  /// In id, this message translates to:
  /// **'ketik pertanyaan…'**
  String get halloArusHint;

  /// No description provided for @halloArusThinking.
  ///
  /// In id, this message translates to:
  /// **'memproses'**
  String get halloArusThinking;

  /// No description provided for @itemsPhoto.
  ///
  /// In id, this message translates to:
  /// **'Foto barang'**
  String get itemsPhoto;

  /// No description provided for @itemsPhotoCamera.
  ///
  /// In id, this message translates to:
  /// **'Ambil foto'**
  String get itemsPhotoCamera;

  /// No description provided for @itemsPhotoGallery.
  ///
  /// In id, this message translates to:
  /// **'Pilih dari galeri'**
  String get itemsPhotoGallery;

  /// No description provided for @itemsPhotoSaved.
  ///
  /// In id, this message translates to:
  /// **'Foto {name} tersimpan'**
  String itemsPhotoSaved(String name);

  /// No description provided for @itemsPhotoFailed.
  ///
  /// In id, this message translates to:
  /// **'Foto gagal diunggah'**
  String get itemsPhotoFailed;

  /// No description provided for @settingsTooltip.
  ///
  /// In id, this message translates to:
  /// **'Pengaturan'**
  String get settingsTooltip;

  /// No description provided for @settingsTitle.
  ///
  /// In id, this message translates to:
  /// **'Pengaturan'**
  String get settingsTitle;

  /// No description provided for @settingsLanguage.
  ///
  /// In id, this message translates to:
  /// **'Bahasa'**
  String get settingsLanguage;

  /// No description provided for @settingsTextSize.
  ///
  /// In id, this message translates to:
  /// **'Ukuran teks'**
  String get settingsTextSize;

  /// No description provided for @settingsTheme.
  ///
  /// In id, this message translates to:
  /// **'Tampilan'**
  String get settingsTheme;

  /// No description provided for @settingsUpdateHint.
  ///
  /// In id, this message translates to:
  /// **'Periksa versi terbaru aplikasi'**
  String get settingsUpdateHint;

  /// No description provided for @modeTooltip.
  ///
  /// In id, this message translates to:
  /// **'Mode'**
  String get modeTooltip;

  /// No description provided for @modeTitle.
  ///
  /// In id, this message translates to:
  /// **'Mode kerja'**
  String get modeTitle;

  /// No description provided for @modeSalesName.
  ///
  /// In id, this message translates to:
  /// **'Mode Penjualan'**
  String get modeSalesName;

  /// No description provided for @modeSalesDesc.
  ///
  /// In id, this message translates to:
  /// **'Fokus berjualan: barang baru otomatis boleh stok minus dan sisa stok disembunyikan di kasir.'**
  String get modeSalesDesc;

  /// No description provided for @modeStockName.
  ///
  /// In id, this message translates to:
  /// **'Mode Persediaan'**
  String get modeStockName;

  /// No description provided for @modeStockDesc.
  ///
  /// In id, this message translates to:
  /// **'Fokus stok: stok dijaga tidak minus dan sisa stok ditampilkan di kasir.'**
  String get modeStockDesc;

  /// No description provided for @itemsPhotoAdd.
  ///
  /// In id, this message translates to:
  /// **'Tambah foto'**
  String get itemsPhotoAdd;

  /// No description provided for @itemsPhotoReplace.
  ///
  /// In id, this message translates to:
  /// **'Ganti foto'**
  String get itemsPhotoReplace;

  /// No description provided for @itemsPhotoDelete.
  ///
  /// In id, this message translates to:
  /// **'Hapus foto'**
  String get itemsPhotoDelete;

  /// No description provided for @itemsPhotoMain.
  ///
  /// In id, this message translates to:
  /// **'Jadikan utama'**
  String get itemsPhotoMain;

  /// No description provided for @itemsPhotoMainBadge.
  ///
  /// In id, this message translates to:
  /// **'Utama'**
  String get itemsPhotoMainBadge;

  /// No description provided for @itemsPhotoDeleteAsk.
  ///
  /// In id, this message translates to:
  /// **'Hapus foto ini dari barang {name}?'**
  String itemsPhotoDeleteAsk(String name);

  /// No description provided for @itemsPhotoDeleted.
  ///
  /// In id, this message translates to:
  /// **'Foto dihapus'**
  String get itemsPhotoDeleted;

  /// No description provided for @itemsPhotoLimit.
  ///
  /// In id, this message translates to:
  /// **'Maksimal 5 foto per barang'**
  String get itemsPhotoLimit;

  /// No description provided for @itemsPhotoEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada foto'**
  String get itemsPhotoEmpty;

  /// No description provided for @commonDone.
  ///
  /// In id, this message translates to:
  /// **'Selesai'**
  String get commonDone;

  /// No description provided for @opnameTitle.
  ///
  /// In id, this message translates to:
  /// **'Stok Opname Cepat'**
  String get opnameTitle;

  /// No description provided for @opnameHint.
  ///
  /// In id, this message translates to:
  /// **'Isi stok fisik di rak. Kosongkan barang yang tidak dihitung.'**
  String get opnameHint;

  /// No description provided for @opnameSave.
  ///
  /// In id, this message translates to:
  /// **'Simpan opname'**
  String get opnameSave;

  /// No description provided for @opnameSystem.
  ///
  /// In id, this message translates to:
  /// **'Stok sistem: {qty} {unit}'**
  String opnameSystem(String qty, String unit);

  /// No description provided for @opnameDone.
  ///
  /// In id, this message translates to:
  /// **'{n} barang disesuaikan'**
  String opnameDone(int n);

  /// No description provided for @outboxTitle.
  ///
  /// In id, this message translates to:
  /// **'Transaksi menunggu sinkron'**
  String get outboxTitle;

  /// No description provided for @notifTitle.
  ///
  /// In id, this message translates to:
  /// **'Notifikasi'**
  String get notifTitle;

  /// No description provided for @notifEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada notifikasi.'**
  String get notifEmpty;

  /// No description provided for @notifClear.
  ///
  /// In id, this message translates to:
  /// **'Bersihkan'**
  String get notifClear;

  /// No description provided for @notifMarkRead.
  ///
  /// In id, this message translates to:
  /// **'Tandai'**
  String get notifMarkRead;

  /// No description provided for @notifRead.
  ///
  /// In id, this message translates to:
  /// **'Dibaca'**
  String get notifRead;

  /// No description provided for @notifDelete.
  ///
  /// In id, this message translates to:
  /// **'Hapus'**
  String get notifDelete;

  /// No description provided for @outboxSendNow.
  ///
  /// In id, this message translates to:
  /// **'Kirim sekarang'**
  String get outboxSendNow;

  /// No description provided for @outboxRetry.
  ///
  /// In id, this message translates to:
  /// **'Coba kirim ulang'**
  String get outboxRetry;

  /// No description provided for @outboxDelete.
  ///
  /// In id, this message translates to:
  /// **'Hapus'**
  String get outboxDelete;

  /// No description provided for @outboxRejected.
  ///
  /// In id, this message translates to:
  /// **'Ditolak server ({code}) — perlu ditinjau'**
  String outboxRejected(String code);

  /// No description provided for @outboxSavedOffline.
  ///
  /// In id, this message translates to:
  /// **'Tersimpan OFFLINE. Dikirim otomatis saat jaringan pulih; nomor nota resmi menyusul.'**
  String get outboxSavedOffline;

  /// No description provided for @errorOutboxPending.
  ///
  /// In id, this message translates to:
  /// **'Masih ada transaksi offline yang belum terkirim. Sambungkan internet dan tunggu sinkron selesai sebelum menutup shift.'**
  String get errorOutboxPending;

  /// No description provided for @payCloseTitle.
  ///
  /// In id, this message translates to:
  /// **'Tutup layar bayar?'**
  String get payCloseTitle;

  /// No description provided for @payCloseBody.
  ///
  /// In id, this message translates to:
  /// **'QRIS sudah dibuat dan menunggu pembayaran. Anda bisa membukanya lagi: QR yang sama dipakai selama nominalnya sama.'**
  String get payCloseBody;

  /// No description provided for @payCloseStay.
  ///
  /// In id, this message translates to:
  /// **'Tetap di sini'**
  String get payCloseStay;

  /// No description provided for @payCloseLeave.
  ///
  /// In id, this message translates to:
  /// **'Tutup'**
  String get payCloseLeave;

  /// No description provided for @payCloseTooltip.
  ///
  /// In id, this message translates to:
  /// **'Tutup'**
  String get payCloseTooltip;

  /// No description provided for @eraCheckStatus.
  ///
  /// In id, this message translates to:
  /// **'Cek Status'**
  String get eraCheckStatus;

  /// No description provided for @eraCheckStillPending.
  ///
  /// In id, this message translates to:
  /// **'EraPay belum mengonfirmasi pembayaran ini. Coba lagi sebentar lagi.'**
  String get eraCheckStillPending;

  /// No description provided for @eraCheckPaid.
  ///
  /// In id, this message translates to:
  /// **'Lunas di EraPay'**
  String get eraCheckPaid;

  /// No description provided for @eraCheckVoided.
  ///
  /// In id, this message translates to:
  /// **'Tidak lunas di EraPay: nota dibatalkan'**
  String get eraCheckVoided;

  /// No description provided for @payCancelTx.
  ///
  /// In id, this message translates to:
  /// **'Batalkan transaksi'**
  String get payCancelTx;

  /// No description provided for @payCancelTitle.
  ///
  /// In id, this message translates to:
  /// **'Batalkan transaksi?'**
  String get payCancelTitle;

  /// No description provided for @payCancelBody.
  ///
  /// In id, this message translates to:
  /// **'Keranjang akan dikosongkan dan QRIS ini ditinggalkan. Jika pelanggan sudah membayar, periksa dulu di EraPay. Masukkan PIN penyetuju untuk melanjutkan.'**
  String get payCancelBody;

  /// No description provided for @payCancelConfirm.
  ///
  /// In id, this message translates to:
  /// **'Batalkan & kosongkan'**
  String get payCancelConfirm;

  /// No description provided for @itemsOpname.
  ///
  /// In id, this message translates to:
  /// **'Stok Opname'**
  String get itemsOpname;

  /// No description provided for @serverProdDesc.
  ///
  /// In id, this message translates to:
  /// **'Server utama untuk pemakaian sehari-hari.'**
  String get serverProdDesc;

  /// No description provided for @serverEmuDesc.
  ///
  /// In id, this message translates to:
  /// **'Server pengembangan di komputer, khusus uji coba.'**
  String get serverEmuDesc;

  /// No description provided for @serverCustomTitle.
  ///
  /// In id, this message translates to:
  /// **'Alamat lain'**
  String get serverCustomTitle;

  /// No description provided for @serverCustomDesc.
  ///
  /// In id, this message translates to:
  /// **'Ketik alamat server sendiri, mis. IP komputer di jaringan yang sama.'**
  String get serverCustomDesc;

  /// No description provided for @serverSecure.
  ///
  /// In id, this message translates to:
  /// **'HTTPS · terenkripsi'**
  String get serverSecure;

  /// No description provided for @serverInsecure.
  ///
  /// In id, this message translates to:
  /// **'HTTP · tidak terenkripsi'**
  String get serverInsecure;

  /// No description provided for @serverTest.
  ///
  /// In id, this message translates to:
  /// **'Tes koneksi'**
  String get serverTest;

  /// No description provided for @serverTesting.
  ///
  /// In id, this message translates to:
  /// **'Menguji…'**
  String get serverTesting;

  /// No description provided for @serverOk.
  ///
  /// In id, this message translates to:
  /// **'Terhubung · {ms} ms'**
  String serverOk(int ms);

  /// No description provided for @serverFail.
  ///
  /// In id, this message translates to:
  /// **'Tidak dapat terhubung ke alamat ini'**
  String get serverFail;

  /// No description provided for @qrisTokoTitle.
  ///
  /// In id, this message translates to:
  /// **'QRIS toko'**
  String get qrisTokoTitle;

  /// No description provided for @qrisTokoNone.
  ///
  /// In id, this message translates to:
  /// **'Belum ada QRIS tersimpan'**
  String get qrisTokoNone;

  /// No description provided for @qrisTokoHint.
  ///
  /// In id, this message translates to:
  /// **'QRIS ini menentukan rekening tujuan uang pelanggan (QRISGate). Ganti hanya dengan QRIS statis toko Anda sendiri.'**
  String get qrisTokoHint;

  /// No description provided for @qrisTokoScan.
  ///
  /// In id, this message translates to:
  /// **'Pindai QRIS baru'**
  String get qrisTokoScan;

  /// No description provided for @qrisTokoPaste.
  ///
  /// In id, this message translates to:
  /// **'Tempel teks QRIS'**
  String get qrisTokoPaste;

  /// No description provided for @qrisTokoPasteTitle.
  ///
  /// In id, this message translates to:
  /// **'Tempel teks QRIS'**
  String get qrisTokoPasteTitle;

  /// No description provided for @qrisTokoPasteHint.
  ///
  /// In id, this message translates to:
  /// **'Teks QRIS statis (diawali 000201…)'**
  String get qrisTokoPasteHint;

  /// No description provided for @qrisTokoConfirmTitle.
  ///
  /// In id, this message translates to:
  /// **'Ganti QRIS toko?'**
  String get qrisTokoConfirmTitle;

  /// No description provided for @qrisTokoConfirmBody.
  ///
  /// In id, this message translates to:
  /// **'Pembayaran QRIS berikutnya akan masuk ke rekening pada QRIS yang baru. Pastikan itu QRIS toko Anda.'**
  String get qrisTokoConfirmBody;

  /// No description provided for @qrisTokoConfirmYes.
  ///
  /// In id, this message translates to:
  /// **'Ganti QRIS'**
  String get qrisTokoConfirmYes;

  /// No description provided for @qrisTokoSaved.
  ///
  /// In id, this message translates to:
  /// **'QRIS toko diperbarui'**
  String get qrisTokoSaved;

  /// No description provided for @errorQrisInvalid.
  ///
  /// In id, this message translates to:
  /// **'QRIS tidak valid. Gunakan QRIS statis toko yang utuh, tanpa nominal.'**
  String get errorQrisInvalid;

  /// No description provided for @qrisTokoUpload.
  ///
  /// In id, this message translates to:
  /// **'Unggah gambar QRIS'**
  String get qrisTokoUpload;

  /// No description provided for @qrisTokoUploadFail.
  ///
  /// In id, this message translates to:
  /// **'QRIS tidak terbaca dari gambar. Pilih foto atau tangkapan layar QRIS yang jelas dan utuh.'**
  String get qrisTokoUploadFail;

  /// No description provided for @qrisTokoUploadedLabel.
  ///
  /// In id, this message translates to:
  /// **'Gambar yang Anda unggah'**
  String get qrisTokoUploadedLabel;

  /// No description provided for @qrisTokoSavedLabel.
  ///
  /// In id, this message translates to:
  /// **'QRIS yang kini tersimpan di server'**
  String get qrisTokoSavedLabel;

  /// No description provided for @listenerTitle.
  ///
  /// In id, this message translates to:
  /// **'EraPay Listener'**
  String get listenerTitle;

  /// No description provided for @listenerSubtitle.
  ///
  /// In id, this message translates to:
  /// **'Install atau buka; pengaturan terisi otomatis'**
  String get listenerSubtitle;

  /// No description provided for @listenerNotInstalled.
  ///
  /// In id, this message translates to:
  /// **'EraPay Listener belum terpasang. Unduh dari dashboard EraPay (Integrasi).'**
  String get listenerNotInstalled;

  /// No description provided for @listenerActive.
  ///
  /// In id, this message translates to:
  /// **'Listener aktif'**
  String get listenerActive;

  /// No description provided for @listenerStale.
  ///
  /// In id, this message translates to:
  /// **'Listener tidak terdeteksi {minutes} menit. Buka aplikasi Listener di HP toko.'**
  String listenerStale(int minutes);

  /// No description provided for @listenerDownload.
  ///
  /// In id, this message translates to:
  /// **'Unduh EraPay Listener'**
  String get listenerDownload;

  /// No description provided for @updateWaitingWifi.
  ///
  /// In id, this message translates to:
  /// **'Menunggu Wi-Fi untuk mengunduh pembaruan…'**
  String get updateWaitingWifi;

  /// No description provided for @updateUseData.
  ///
  /// In id, this message translates to:
  /// **'Unduh pakai data seluler'**
  String get updateUseData;

  /// No description provided for @settingsUpdateWifiOnly.
  ///
  /// In id, this message translates to:
  /// **'Unduh pembaruan hanya lewat Wi-Fi'**
  String get settingsUpdateWifiOnly;

  /// No description provided for @settingsUpdateWifiOnlyHint.
  ///
  /// In id, this message translates to:
  /// **'Matikan agar pembaruan boleh diunduh otomatis memakai data seluler.'**
  String get settingsUpdateWifiOnlyHint;

  /// No description provided for @profileTitle.
  ///
  /// In id, this message translates to:
  /// **'Profil'**
  String get profileTitle;

  /// No description provided for @profileInfo.
  ///
  /// In id, this message translates to:
  /// **'Informasi'**
  String get profileInfo;

  /// No description provided for @profileName.
  ///
  /// In id, this message translates to:
  /// **'Nama lengkap'**
  String get profileName;

  /// No description provided for @profileEmail.
  ///
  /// In id, this message translates to:
  /// **'Email'**
  String get profileEmail;

  /// No description provided for @profileEmailHint.
  ///
  /// In id, this message translates to:
  /// **'Email tidak dapat diubah.'**
  String get profileEmailHint;

  /// No description provided for @profilePhone.
  ///
  /// In id, this message translates to:
  /// **'Nomor HP'**
  String get profilePhone;

  /// No description provided for @profileJob.
  ///
  /// In id, this message translates to:
  /// **'Jabatan'**
  String get profileJob;

  /// No description provided for @profileLocation.
  ///
  /// In id, this message translates to:
  /// **'Lokasi'**
  String get profileLocation;

  /// No description provided for @profileBio.
  ///
  /// In id, this message translates to:
  /// **'Tentang saya'**
  String get profileBio;

  /// No description provided for @profileSaved.
  ///
  /// In id, this message translates to:
  /// **'Profil tersimpan.'**
  String get profileSaved;

  /// No description provided for @profileNameRequired.
  ///
  /// In id, this message translates to:
  /// **'Nama wajib diisi.'**
  String get profileNameRequired;

  /// No description provided for @profileSecurity.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi'**
  String get profileSecurity;

  /// No description provided for @profilePwCurrent.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi saat ini'**
  String get profilePwCurrent;

  /// No description provided for @profilePwNew.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi baru'**
  String get profilePwNew;

  /// No description provided for @profilePwConfirm.
  ///
  /// In id, this message translates to:
  /// **'Ulangi kata sandi baru'**
  String get profilePwConfirm;

  /// No description provided for @profilePwChange.
  ///
  /// In id, this message translates to:
  /// **'Ganti kata sandi'**
  String get profilePwChange;

  /// No description provided for @profilePwHint.
  ///
  /// In id, this message translates to:
  /// **'Minimal 10 karakter, kombinasi huruf dan angka. Setelah diganti, semua perangkat keluar dan harus masuk lagi.'**
  String get profilePwHint;

  /// No description provided for @profilePwWeak.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi terlalu lemah: minimal 10 karakter, harus ada huruf dan angka.'**
  String get profilePwWeak;

  /// No description provided for @profilePwMismatch.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi baru tidak sama.'**
  String get profilePwMismatch;

  /// No description provided for @profilePwWrong.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi saat ini salah.'**
  String get profilePwWrong;

  /// No description provided for @profilePwDone.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi diganti. Silakan masuk lagi.'**
  String get profilePwDone;

  /// No description provided for @profilePinTitle.
  ///
  /// In id, this message translates to:
  /// **'PIN Penyetuju'**
  String get profilePinTitle;

  /// No description provided for @profilePinNote.
  ///
  /// In id, this message translates to:
  /// **'PIN 6 digit untuk menyetujui tindakan sensitif di kasir (ubah harga, batalkan nota, pindah cabang).'**
  String get profilePinNote;

  /// No description provided for @profilePinSet.
  ///
  /// In id, this message translates to:
  /// **'PIN sudah diatur.'**
  String get profilePinSet;

  /// No description provided for @profilePinUnset.
  ///
  /// In id, this message translates to:
  /// **'PIN belum diatur.'**
  String get profilePinUnset;

  /// No description provided for @profilePinPassword.
  ///
  /// In id, this message translates to:
  /// **'Kata sandi akun (konfirmasi)'**
  String get profilePinPassword;

  /// No description provided for @profilePin.
  ///
  /// In id, this message translates to:
  /// **'PIN baru (6 digit)'**
  String get profilePin;

  /// No description provided for @profilePin2.
  ///
  /// In id, this message translates to:
  /// **'Ulangi PIN'**
  String get profilePin2;

  /// No description provided for @profilePinSave.
  ///
  /// In id, this message translates to:
  /// **'Simpan PIN'**
  String get profilePinSave;

  /// No description provided for @profilePinSaved.
  ///
  /// In id, this message translates to:
  /// **'PIN tersimpan.'**
  String get profilePinSaved;

  /// No description provided for @profilePinMismatch.
  ///
  /// In id, this message translates to:
  /// **'PIN tidak sama.'**
  String get profilePinMismatch;

  /// No description provided for @profilePinFormat.
  ///
  /// In id, this message translates to:
  /// **'PIN harus 6 digit angka.'**
  String get profilePinFormat;

  /// No description provided for @profilePinWeak.
  ///
  /// In id, this message translates to:
  /// **'PIN terlalu mudah ditebak (angka sama atau berurutan).'**
  String get profilePinWeak;

  /// No description provided for @reportFilter.
  ///
  /// In id, this message translates to:
  /// **'Filter lanjutan'**
  String get reportFilter;

  /// No description provided for @reportFilterReset.
  ///
  /// In id, this message translates to:
  /// **'Reset filter'**
  String get reportFilterReset;

  /// No description provided for @reportStatusAll.
  ///
  /// In id, this message translates to:
  /// **'Semua'**
  String get reportStatusAll;

  /// No description provided for @reportStatusCompleted.
  ///
  /// In id, this message translates to:
  /// **'Selesai'**
  String get reportStatusCompleted;

  /// No description provided for @reportCategory.
  ///
  /// In id, this message translates to:
  /// **'Kategori'**
  String get reportCategory;

  /// No description provided for @reportSearch.
  ///
  /// In id, this message translates to:
  /// **'Cari (Enter)'**
  String get reportSearch;

  /// No description provided for @reportSumSales.
  ///
  /// In id, this message translates to:
  /// **'Jumlah nota'**
  String get reportSumSales;

  /// No description provided for @reportSumCustomers.
  ///
  /// In id, this message translates to:
  /// **'Jumlah pelanggan'**
  String get reportSumCustomers;

  /// No description provided for @reportSumItems.
  ///
  /// In id, this message translates to:
  /// **'Jumlah barang'**
  String get reportSumItems;

  /// No description provided for @reportSumVoid.
  ///
  /// In id, this message translates to:
  /// **'Nota batal'**
  String get reportSumVoid;

  /// No description provided for @reportSumPaid.
  ///
  /// In id, this message translates to:
  /// **'Dibayar'**
  String get reportSumPaid;

  /// No description provided for @reportSumGrandTotal.
  ///
  /// In id, this message translates to:
  /// **'Total penjualan'**
  String get reportSumGrandTotal;

  /// No description provided for @saleBtnPrint.
  ///
  /// In id, this message translates to:
  /// **'Cetak'**
  String get saleBtnPrint;

  /// No description provided for @saleBtnVoid.
  ///
  /// In id, this message translates to:
  /// **'Batal'**
  String get saleBtnVoid;

  /// No description provided for @reportCustomRange.
  ///
  /// In id, this message translates to:
  /// **'Pilih tanggal'**
  String get reportCustomRange;

  /// No description provided for @setConfirm.
  ///
  /// In id, this message translates to:
  /// **'Konfirmasi Sukses'**
  String get setConfirm;

  /// No description provided for @setConfirmTitle.
  ///
  /// In id, this message translates to:
  /// **'Konfirmasi pembayaran sukses?'**
  String get setConfirmTitle;

  /// No description provided for @setConfirmBody.
  ///
  /// In id, this message translates to:
  /// **'Nota ditandai lunas secara manual tanpa menunggu EraPay. Perlu PIN penyetuju dan tercatat di log audit.'**
  String get setConfirmBody;

  /// No description provided for @setConfirmDo.
  ///
  /// In id, this message translates to:
  /// **'Konfirmasi'**
  String get setConfirmDo;

  /// No description provided for @setConfirmed.
  ///
  /// In id, this message translates to:
  /// **'Nota ditandai lunas.'**
  String get setConfirmed;

  /// No description provided for @setChecked.
  ///
  /// In id, this message translates to:
  /// **'Status diperbarui dari EraPay.'**
  String get setChecked;

  /// No description provided for @fnbDineIn.
  ///
  /// In id, this message translates to:
  /// **'Makan di tempat'**
  String get fnbDineIn;

  /// No description provided for @fnbTakeaway.
  ///
  /// In id, this message translates to:
  /// **'Bawa pulang'**
  String get fnbTakeaway;

  /// No description provided for @fnbService.
  ///
  /// In id, this message translates to:
  /// **'Jenis layanan'**
  String get fnbService;

  /// No description provided for @fnbServiceCharge.
  ///
  /// In id, this message translates to:
  /// **'Layanan {pct}%'**
  String fnbServiceCharge(String pct);

  /// No description provided for @fnbSoldOut.
  ///
  /// In id, this message translates to:
  /// **'Menu ini sedang habis.'**
  String get fnbSoldOut;

  /// No description provided for @optionRequired.
  ///
  /// In id, this message translates to:
  /// **'Wajib, pilih {n}'**
  String optionRequired(int n);

  /// No description provided for @optionOptional.
  ///
  /// In id, this message translates to:
  /// **'Opsional, maks. {n}'**
  String optionOptional(int n);

  /// No description provided for @optionSoldOut.
  ///
  /// In id, this message translates to:
  /// **'Semua pilihan sedang habis.'**
  String get optionSoldOut;

  /// No description provided for @lineNote.
  ///
  /// In id, this message translates to:
  /// **'Catatan item'**
  String get lineNote;

  /// No description provided for @lineNoteHint.
  ///
  /// In id, this message translates to:
  /// **'Catatan, mis. tanpa gula'**
  String get lineNoteHint;

  /// No description provided for @outboxServiceWaived.
  ///
  /// In id, this message translates to:
  /// **'Tanpa jaringan, biaya layanan tidak dikenakan. Tagih sesuai total di atas.'**
  String get outboxServiceWaived;

  /// No description provided for @receiptQueue.
  ///
  /// In id, this message translates to:
  /// **'Pesanan {no}'**
  String receiptQueue(int no);

  /// No description provided for @errorOrderClosed.
  ///
  /// In id, this message translates to:
  /// **'Pesanan ini sudah dibayar, dibatalkan, atau digabung.'**
  String get errorOrderClosed;

  /// No description provided for @errorOrderChanged.
  ///
  /// In id, this message translates to:
  /// **'Pesanan ini baru saja berubah. Periksa lagi isinya, lalu ulangi.'**
  String get errorOrderChanged;

  /// No description provided for @errorOrderPartlyPaid.
  ///
  /// In id, this message translates to:
  /// **'Pesanan ini sudah dibayar sebagian, jadi tidak bisa digabung atau dibatalkan seluruhnya.'**
  String get errorOrderPartlyPaid;

  /// No description provided for @errorOrderLinePaid.
  ///
  /// In id, this message translates to:
  /// **'Item ini sudah dibayar sebagian atau seluruhnya, sehingga tidak bisa dibatalkan.'**
  String get errorOrderLinePaid;

  /// No description provided for @errorTableOccupied.
  ///
  /// In id, this message translates to:
  /// **'Meja ini sedang dipakai pesanan yang belum dibayar.'**
  String get errorTableOccupied;

  /// No description provided for @errorTableUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Meja ini tidak ditemukan atau sudah diarsipkan.'**
  String get errorTableUnavailable;

  /// No description provided for @errorFnbDisabled.
  ///
  /// In id, this message translates to:
  /// **'Mode Restoran tidak aktif di outlet ini.'**
  String get errorFnbDisabled;

  /// No description provided for @errorOptionRequired.
  ///
  /// In id, this message translates to:
  /// **'Pilihan menu belum lengkap atau berlebih. Hapus baris itu lalu tambahkan lagi.'**
  String get errorOptionRequired;

  /// No description provided for @errorOptionUnavailable.
  ///
  /// In id, this message translates to:
  /// **'Pilihan menu sedang habis atau sudah berubah. Hapus baris itu lalu tambahkan lagi.'**
  String get errorOptionUnavailable;

  /// No description provided for @waiterTitle.
  ///
  /// In id, this message translates to:
  /// **'Mode Pelayan'**
  String get waiterTitle;

  /// No description provided for @waiterSend.
  ///
  /// In id, this message translates to:
  /// **'Kirim ke Dapur ({n})'**
  String waiterSend(int n);

  /// No description provided for @waiterSending.
  ///
  /// In id, this message translates to:
  /// **'Mengirim…'**
  String get waiterSending;

  /// No description provided for @waiterResend.
  ///
  /// In id, this message translates to:
  /// **'Kirim ulang'**
  String get waiterResend;

  /// No description provided for @waiterSent.
  ///
  /// In id, this message translates to:
  /// **'{order} terkirim ke dapur.'**
  String waiterSent(String order);

  /// No description provided for @waiterUnsent.
  ///
  /// In id, this message translates to:
  /// **'BELUM TERKIRIM. Dapur belum tentu menerima pesanan ini. Tekan Kirim ulang; pesanan tidak akan tercatat dua kali.'**
  String get waiterUnsent;

  /// No description provided for @waiterUnsentList.
  ///
  /// In id, this message translates to:
  /// **'Belum terkirim ke dapur'**
  String get waiterUnsentList;

  /// No description provided for @waiterUnsentCount.
  ///
  /// In id, this message translates to:
  /// **'{n} item belum terkirim'**
  String waiterUnsentCount(int n);

  /// No description provided for @waiterStale.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada jaringan. Data di layar ini mungkin sudah lama.'**
  String get waiterStale;

  /// No description provided for @waiterDiscard.
  ///
  /// In id, this message translates to:
  /// **'Buang item yang belum terkirim'**
  String get waiterDiscard;

  /// No description provided for @waiterDiscardAsk.
  ///
  /// In id, this message translates to:
  /// **'Item ini dihapus dari HP ini. Bila tadi sempat dikirim, dapur mungkin sudah menerimanya. Periksa daftar pesanan.'**
  String get waiterDiscardAsk;

  /// No description provided for @waiterTabMenu.
  ///
  /// In id, this message translates to:
  /// **'Menu'**
  String get waiterTabMenu;

  /// No description provided for @waiterTabOrder.
  ///
  /// In id, this message translates to:
  /// **'Pesanan'**
  String get waiterTabOrder;

  /// No description provided for @waiterNewItems.
  ///
  /// In id, this message translates to:
  /// **'Item baru'**
  String get waiterNewItems;

  /// No description provided for @waiterEstimate.
  ///
  /// In id, this message translates to:
  /// **'Perkiraan item baru'**
  String get waiterEstimate;

  /// No description provided for @waiterOrdered.
  ///
  /// In id, this message translates to:
  /// **'Sudah dipesan'**
  String get waiterOrdered;

  /// No description provided for @waiterEmpty.
  ///
  /// In id, this message translates to:
  /// **'Belum ada item. Pilih dari tab Menu.'**
  String get waiterEmpty;

  /// No description provided for @waiterGuest.
  ///
  /// In id, this message translates to:
  /// **'Nama tamu (opsional)'**
  String get waiterGuest;

  /// No description provided for @waiterTables.
  ///
  /// In id, this message translates to:
  /// **'Meja'**
  String get waiterTables;

  /// No description provided for @waiterOtherOrders.
  ///
  /// In id, this message translates to:
  /// **'Pesanan tanpa meja'**
  String get waiterOtherOrders;

  /// No description provided for @waiterNoTables.
  ///
  /// In id, this message translates to:
  /// **'Belum ada meja di outlet ini.'**
  String get waiterNoTables;

  /// No description provided for @waiterFree.
  ///
  /// In id, this message translates to:
  /// **'Kosong'**
  String get waiterFree;

  /// No description provided for @waiterTotal.
  ///
  /// In id, this message translates to:
  /// **'Total pesanan'**
  String get waiterTotal;

  /// No description provided for @waiterPaid.
  ///
  /// In id, this message translates to:
  /// **'Sudah dibayar'**
  String get waiterPaid;

  /// No description provided for @waiterDeposit.
  ///
  /// In id, this message translates to:
  /// **'DP reservasi'**
  String get waiterDeposit;

  /// No description provided for @waiterRemaining.
  ///
  /// In id, this message translates to:
  /// **'Sisa'**
  String get waiterRemaining;

  /// No description provided for @waiterMove.
  ///
  /// In id, this message translates to:
  /// **'Pindah meja'**
  String get waiterMove;

  /// No description provided for @waiterMoveHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih meja kosong.'**
  String get waiterMoveHint;

  /// No description provided for @waiterMoved.
  ///
  /// In id, this message translates to:
  /// **'Dipindahkan ke {table}.'**
  String waiterMoved(String table);

  /// No description provided for @waiterMerge.
  ///
  /// In id, this message translates to:
  /// **'Gabung pesanan'**
  String get waiterMerge;

  /// No description provided for @waiterMergeHint.
  ///
  /// In id, this message translates to:
  /// **'Pilih pesanan tujuan. Semua item pindah ke sana.'**
  String get waiterMergeHint;

  /// No description provided for @waiterMergeAsk.
  ///
  /// In id, this message translates to:
  /// **'Gabungkan {from} ke {into}? Pesanan yang sudah digabung tidak bisa dipisah lagi.'**
  String waiterMergeAsk(String from, String into);

  /// No description provided for @waiterMergeEmpty.
  ///
  /// In id, this message translates to:
  /// **'Tidak ada pesanan lain untuk digabungkan.'**
  String get waiterMergeEmpty;

  /// No description provided for @waiterMerged.
  ///
  /// In id, this message translates to:
  /// **'Digabung ke {into}.'**
  String waiterMerged(String into);

  /// No description provided for @waiterUnsentFirst.
  ///
  /// In id, this message translates to:
  /// **'Kirim dulu item yang baru.'**
  String get waiterUnsentFirst;

  /// No description provided for @waiterCancelItem.
  ///
  /// In id, this message translates to:
  /// **'Batalkan {name}'**
  String waiterCancelItem(String name);

  /// No description provided for @waiterCancelHint.
  ///
  /// In id, this message translates to:
  /// **'Seluruh jumlah item ini keluar dari tagihan dan dapur diberi tahu.'**
  String get waiterCancelHint;

  /// No description provided for @waiterCancelledBy.
  ///
  /// In id, this message translates to:
  /// **'{by}, disetujui {approver}'**
  String waiterCancelledBy(String by, String approver);

  /// No description provided for @waiterReady.
  ///
  /// In id, this message translates to:
  /// **'Siap diantar ({n})'**
  String waiterReady(int n);

  /// No description provided for @waiterNowReady.
  ///
  /// In id, this message translates to:
  /// **'Siap diantar: {order} ({items})'**
  String waiterNowReady(String order, String items);

  /// No description provided for @waiterServed.
  ///
  /// In id, this message translates to:
  /// **'Tersaji'**
  String get waiterServed;

  /// No description provided for @waiterStatusNew.
  ///
  /// In id, this message translates to:
  /// **'Baru'**
  String get waiterStatusNew;

  /// No description provided for @waiterStatusCooking.
  ///
  /// In id, this message translates to:
  /// **'Dimasak'**
  String get waiterStatusCooking;

  /// No description provided for @waiterStatusReady.
  ///
  /// In id, this message translates to:
  /// **'Siap'**
  String get waiterStatusReady;
}

class _AppLocalizationsDelegate
    extends LocalizationsDelegate<AppLocalizations> {
  const _AppLocalizationsDelegate();

  @override
  Future<AppLocalizations> load(Locale locale) {
    return SynchronousFuture<AppLocalizations>(lookupAppLocalizations(locale));
  }

  @override
  bool isSupported(Locale locale) =>
      <String>['en', 'id', 'ja'].contains(locale.languageCode);

  @override
  bool shouldReload(_AppLocalizationsDelegate old) => false;
}

AppLocalizations lookupAppLocalizations(Locale locale) {
  // Lookup logic when only language code is specified.
  switch (locale.languageCode) {
    case 'en':
      return AppLocalizationsEn();
    case 'id':
      return AppLocalizationsId();
    case 'ja':
      return AppLocalizationsJa();
  }

  throw FlutterError(
    'AppLocalizations.delegate failed to load unsupported locale "$locale". This is likely '
    'an issue with the localizations generation tool. Please file an issue '
    'on GitHub with a reproducible sample app and the gen-l10n configuration '
    'that was used.',
  );
}
