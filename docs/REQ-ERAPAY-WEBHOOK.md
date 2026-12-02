# Usulan: ARUS menerima webhook EraPay + push notifikasi (QRISGate)

> Status: **usulan** (2026-12-02), belum disetujui/dikerjakan. Arsip permintaan; bukan bagian dokumen inti (PRD/ROADMAP) sampai diputuskan.
> Tujuan: kasir bisa menunggu bayar QRISGate di latar belakang dan diberi tahu saat lunas, termasuk saat aplikasi ARUS Mobile tertutup/layar mati.
> Dasar: kode EraPay di `D:\Coding\apps\erapay` dibaca 2026-12-02 (lihat §1). **EraPay sudah punya webhook keluar ke merchant**, jadi tidak perlu membuat fitur webhook baru di EraPay; ARUS tinggal menerimanya.

## 1. Temuan di kode EraPay (terverifikasi)

- **Listener → EraPay adalah webhook masuk**: `POST /webhooks/qrisgate/<merchant_id>` (`gateway/qrisgate/webhook.go`), ditandatangani `X-Listener-Signature` (HMAC-SHA256 `timestamp.body`, toleransi 5 menit), idempoten per `delivery_id`. `MatchNotification` mencocokkan nominal bayar (harga + kode unik) ke satu klaim aktif lalu memicu transisi status. Jadi status QRISGate **sudah berubah lewat webhook** (dari Listener), tidak lewat polling EraPay.
- **EraPay → merchant (ARUS) sudah ada** (`internal/outbound`, migration `0009_webhook_outbound.sql`): setiap transisi ke status akhir (jalur yang sama dipakai semua gateway, termasuk QRISGate) memasukkan event `payment.<status>` ke outbox **dalam transaksi yang sama** (`payment/payment.go`). Pengiriman at-least-once, endpoint dikelola lewat `/v1/webhook-endpoints` (izin `webhook:manage`).
- **Tanda tangan keluar**: header `X-EraPay-Signature: t=<unix>,v1=<hex(HMAC-SHA256(secret, "<t>." + body))>`, plus `X-EraPay-Event-Id` dan `X-EraPay-Delivery-Attempt`, `User-Agent: EraPay-Webhook/1`. Rahasia berformat `whsec_...`, ditampilkan sekali. Percobaan ulang: backoff eksponensial 30 dtk → 6 jam dengan jitter, maks 8 kali, lalu dead-letter. Ada perlindungan SSRF (`ssrf.go`) untuk URL tujuan.
- **Body**: `{"payment":{"id","merchant_reference","amount","currency","payment_method","status","final_at","fee":{...}}}`; tipe event `payment.succeeded` dst. (`payment.` + status akhir).
- **Belum ditemukan**: pendaftaran endpoint webhook otomatis lewat provisioning ARUS (`onboarding/arus.go` tidak menyebut webhook). Saat ini endpoint dibuat lewat `/v1/webhook-endpoints` oleh pengguna berizin.

## 2. Alur yang diusulkan

```
HP toko (EraPay Listener) --webhook masuk--> EraPay (cocokkan nominal+kode unik -> payment.succeeded)
EraPay --webhook keluar (outbox, HMAC)--> ARUS  POST /webhooks/erapay
ARUS: perbarui status charge (idempoten) -> setelah commit: push FCM ke HP kasir + realtime ke web
```
Penjadwal rekonsiliasi 2 menit di ARUS tetap sebagai jaring pengaman.

## 3. Sisi ARUS (dikerjakan di repo ini)

> **Sudah dibuat (2026-12-02):** `erapay/webhook.go`, route publik `POST /webhooks/erapay/{tenant}` (tenant dari URL; rahasia per tenant), `PUT/DELETE /payments/erapay/webhook-secret` (butuh API key terpasang; `Config` memuat `webhook_path` + `webhook_hint`), migration 00135, `TestEraPayWebhook`. Charge tidak dikenal dijawab `404` (bukan `200`): EraPay mencoba lagi hingga 8 kali, cukup untuk balapan dengan penyimpanan charge. **Pendaftaran endpoint otomatis (2026-12-03):** EraPay `POST /v1/integrations/arus/tenants/{id}/webhook-endpoint` (token key; idempoten, URL sama = putar rahasia; `/v1/webhook-endpoints` biasa hanya menerima sesi dashboard) dipanggil `Service.RegisterWebhookForTenant` (URL = `API_BASE_URL` + `/webhooks/erapay/{tenant}`, rahasia langsung disimpan), tombol di Platform Admin (`POST /platform/tenants/{id}/erapay/webhook`, step-up) dan ikut `ERAPayQuickstart` (best-effort). Butuh EraPay versi baru dideploy lebih dulu.

- Endpoint publik `POST /webhooks/erapay` (tanpa JWT, keamanan lewat signature). Verifikasi format `t=…,v1=…`: hitung ulang atas body mentah, perbandingan waktu-konstan, tolak bila `|now - t| > 5 menit`.
- Rahasia `whsec_...` per tenant, disimpan terenkripsi seperti API key EraPay (`secretbox`); mendukung rotasi.
- Pencocokan: `payment.id` = `erapay_payment_id` pada charge ARUS; tenant diambil dari charge, bukan dari body. Charge tidak dikenal → `200` tanpa efek (bukan `404` agar EraPay tidak mengulang tanpa henti), dengan log.
- Idempotensi: tabel `erapay_webhook_events (event_id UNIQUE)`; INSERT lalu proses dalam satu transaksi. Status akhir tidak diturunkan (fungsi pembaruan charge yang ada sudah menjamin ini). Nominal pada event harus sama dengan charge.
- Efek samping (push, Pub/Sub) dikirim **setelah commit**.
- Pendaftaran endpoint di EraPay: untuk awal manual lewat `/v1/webhook-endpoints`; target akhir otomatis pada penyiapan EraPay/QRISGate satu-tombol di Platform Admin (`ERAPayQuickstart`), mengikuti pola pemasangan key yang sudah ada.
- Test: signature salah/kedaluwarsa, duplikat, urutan terbalik, charge tidak dikenal, nominal tidak cocok, status akhir tidak turun.

## 4. Push notifikasi ke HP kasir

> **Sudah dibuat (2026-12-03):** pendaftaran token otomatis + push FCM (lihat `.agent/SESSION.md`). Belum diuji di HP nyata. Catatan: token milik pengguna yang sesinya kedaluwarsa (bukan logout normal) tetap tersimpan sampai FCM menyatakannya mati; push hanya dikirim ke pengguna pembuat tagihan di cabangnya.

- **Pendaftaran token otomatis, tanpa tindakan kasir** (keputusan pengguna 2026-12-02): begitu pembaruan aplikasi dipasang dan kasir login/membuka aplikasi, ARUS Mobile mengambil token FCM dan mendaftarkannya sendiri ke server per perangkat+pengguna+cabang (endpoint baru, upsert idempoten). Didaftarkan ulang otomatis saat: token FCM berganti (`onTokenRefresh`), pindah cabang, dan login ulang. Dicabut otomatis saat logout atau sesi dicabut. Kasir hanya diminta izin notifikasi Android sekali (Android 13+), tanpa layar pengaturan khusus. Gagal mendaftar (offline) = diulang diam-diam pada pembukaan berikutnya; tidak memblokir kasir.
- Saat charge lunas: ARUS mengirim *data message* ke perangkat kasir pemilik nota (bukan notifikasi massal). Isi minimal: id charge, nominal, label nota; tanpa data pelanggan.
- Aplikasi mobile: tap notifikasi membuka Nota Pending; saat dibuka kembali tetap cek status ke server (push bukan sumber kebenaran).
- Web: status dibaca dari server ARUS (murah, tidak menembak EraPay); realtime lewat Pub/Sub/SSE bila diinginkan.
- **Belum diperiksa:** apakah ARUS sudah punya infrastruktur FCM/akun Firebase. Bila belum, itu pekerjaan tersendiri (akun layanan disimpan sebagai secret, bukan di repo).

## 5. Pertanyaan terbuka

1. Apakah event `payment.expired`/`failed` untuk QRISGate benar-benar dikirim saat klaim kedaluwarsa? (`ClaimExpired` ada di EraPay sebagai pemeriksaan poller; belum dipastikan bahwa itu memicu transisi + event.)
2. Pembuatan endpoint webhook oleh integrasi ARUS: apakah `/v1/webhook-endpoints` bisa dipanggil dengan API key merchant, atau hanya sesi dashboard? (untuk pendaftaran otomatis)
3. Listener mati/offline: apakah EraPay punya penanda yang bisa diteruskan ke ARUS sebagai peringatan?

## 6. Urutan kerja

1. Fitur tunggu bayar di ARUS Mobile dengan cek saat aplikasi dibuka (tanpa webhook).
2. Penerima webhook di ARUS + test; pendaftaran endpoint manual di EraPay untuk uji.
3. Pendaftaran endpoint otomatis di penyiapan QRISGate satu-tombol.
4. Pendaftaran token otomatis & push FCM (ikut rilis mobile berikutnya; kasir tidak perlu daftar manual).
