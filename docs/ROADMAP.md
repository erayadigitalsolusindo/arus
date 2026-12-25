# Roadmap Bertahap

> Dipindah dari AGENTS.md §2b. Centang `[x]` saat selesai; satu sesi = satu kotak (atau sebagian). Status terkini: `.agent/SESSION.md`.


Aturan: kerjakan berurutan; jangan lompat fase tanpa persetujuan pengguna. Setiap kotak selesai = bisa dijalankan + dites + commit.

**Fase 0 — Fondasi (tanpa fitur bisnis)**
- [x] 0.1 `git init`, `.gitignore` (termasuk `.env`, `reference/template/` bila repo akan publik — template berlisensi), struktur folder §5
- [x] 0.2 `source/deploy/docker-compose.yml`: postgres 16, redis 7; `.env.example`
- [x] 0.3 Install Go (atau dev container `golang`), `source/backend/` go module, `cmd/api` + `/healthz` (cek DB & Redis)
- [x] 0.4 goose + sqlc terpasang; migration pertama: `tenants`, `outlets`, `users`, `roles`
- [x] 0.5 `source/web/` SvelteKit SPA + Tailwind v4; layout shell (sidebar/topbar) diport dari `index.html` template; halaman `login` dari `login.html`

**Fase 1 — Aturan bisnis & spec test (paralel dengan Fase 0, tanpa menulis kode produk)**
- [ ] 1.1 Daftar fitur/menu legacy (dari `Routes.php` CI4 + router Node) → tanya pengguna mana yang dipakai → tandai IN/OUT scope di `docs/business-rules.md`
- [ ] 1.2 Rangkum aturan perhitungan dari legacy (harga grosir, diskon, potongan, pajak toko/negara, biaya lain, pembulatan `PEMBULATANANGKA`, poin, piutang/DP, retur) ke `docs/business-rules.md`; tandai yang perlu keputusan pengguna (PRD Q6)
- [ ] 1.3 Tulis 15–20 contoh kasus (tunai, split, kredit, grosir, diskon, pajak, biaya lain, edit, void, retur, saldo awal) dengan hasil yang dihitung manual → `source/tests/spec/*.yaml`; minta persetujuan pengguna

**Fase 2 — Auth & Tenant**
- [x] 2.1 Login email + password (akun baru, bukan migrasi), JWT akses + refresh di Redis, middleware tenant/outlet, RLS — selesai 2026-10-07 (sisa kecil: lihat §2 langkah 2)
- [x] 2.2 Role & permission, UI Pengguna & Role — selesai 2026-10-07 (registri izin baru per menu sidebar, bukan port 1:1 `JSONMENU`; UI mengikuti `permission-matrix.html`)

**Fase 3 — Master data**
- [x] 3.1 Satuan, kategori, brand, principal, supplier — selesai 2026-10-08 (migration `00011`, `internal/catalog`, halaman master + `Combobox`)
- [ ] 3.2 Barang + harga + grosir + diskon (UI `products-list.html`, `product-add.html`) — **sebagian: irisan B + C + D selesai 2026-10-08** (B: item inti + harga per cabang, `00012`; C: gambar, `00013`; D: grosir + konversi satuan, `00014`); sisa: diskon item
- [x] 3.3 Customer/member + poin — selesai 2026-10-08 (`00023_members.sql`, `internal/member`, halaman `/members` + `/member-levels`, member di kasir). Deposit member selesai 2026-10-10 (`00049`, `internal/wallet`)
- [x] 3.3b Metode pembayaran (master per tenant) — selesai 2026-10-08 (`00029_payment_methods.sql`, `internal/paymentmethod`, halaman `/payment-methods`, pilihan metode di layar bayar kasir)
- [ ] 3.4 Import barang & master pendukung dari Excel/CSV: template unduhan, pratinjau, validasi per baris, laporan error (PRD FR-ONB-01/02) — **barang + saldo awal stok selesai 2026-11-12** (`/items/import`, FR-ONB-01/03); master pendukung (kategori/satuan/supplier/member, FR-ONB-02) belum

**Fase 4 — Stok (inti)**
- [x] 4.1 `stock_balances` + `stock_movements` (3 bucket), service + test konkuren (2 kasir jual barang sama) — selesai 2026-10-08 (`00016_stock.sql`, `internal/stock`; belum ada endpoint/UI)
- [x] 4.2 Saldo awal stok (movement `OPENING`, manual + import) + kunci tanggal mulai operasional (FR-ONB-03, FR-ONB-07) — **manual + kunci selesai 2026-10-08** (`00017`, halaman `/stock-opening`); import Excel/CSV ikut 3.4
- [x] 4.3 Opname, mutasi antar outlet/bucket (UI `stock-transfer.html`), pecah satuan, kartu stok (UI `stock-movement-report.html`) — **sebagian: pecah satuan + kartu stok per barang selesai 2026-10-08** (`00020`, `/stock-conversion`; `/stock-card`); opname selesai 2026-10-09 (`00033`, `/stock-opname`); mutasi antar cabang/bucket selesai 2026-10-09 (`00043`, `/stock-transfer`) → **4.3 selesai**

**Fase 5 — Kasir/Penjualan (POS)**
- [ ] 5.1 API simpan penjualan: harga dihitung server, idempotency, multi-payment, piutang otomatis, poin (tanpa bug §8) — **sebagian: tunai + split bayar selesai 2026-10-08** **+ kredit/piutang selesai 2026-10-09**; poin, kupon, override harga + PIN, edit/batal juga sudah (sisa: diskon master)
- [ ] 5.2 UI kasir (layar `/kasir` sudah terhubung ke simpan nota 2026-10-08; pelanggan, pending, cetak, **shortcut keyboard lengkap + bantuan F1 (2026-10-10)** sudah; sisa: catatan per baris, lulus spec test) (acuan `restaurant-pos.html`), keyboard-first; lulus spec test penjualan
- [ ] 5.3 Edit/void nota, retur penjualan, pembayaran piutang, saldo awal piutang (FR-ONB-04) — **sebagian: edit/batal nota, pembayaran piutang/cicilan + daftar piutang, dan retur penjualan (FR-AR-01..03) selesai 2026-10-09**; **batal retur penjualan + deposit member selesai 2026-10-10**; **saldo awal piutang (FR-ONB-04) selesai 2026-10-10**; sisa: pembatalan pembayaran piutang (FR-AR-07, tidak menghalangi go-live)
- [x] 5.4 print-agent Go + cetak struk — **selesai 2026-10-10 (untuk web): cetak struk lewat browser selesai 2026-10-10** (model struk server `GET /sales/{id}/receipt`, cetak ulang tercatat, 58/80 mm, Chrome `--kiosk-printing`; panduan `source/deploy/PC-KASIR.md`); **print-agent ESC/POS selesai 2026-10-10** (`source/print-agent`, template tetap di web `escpos.ts`); **struk tutup shift + cetak rekap Penjualan Hari Ini selesai 2026-10-10** (`lib/pos/report-receipts.ts`); uji printer fisik oleh pengguna: berhasil; sisa: struk retur/bayar piutang/top-up (belum diminta), Bluetooth/Android (Fase 10). Laci uang tidak dipakai Kotak Cantik
- [x] 5.5 **Shift kasir (FR-POS-16)** — selesai 2026-10-10: buka shift wajib + modal awal, tutup shift dengan hitung fisik per metode, selisih wajib catatan + PIN (`shift_close.approve`), rekap beku, Daftar Shift (`/shifts`)
- [x] 5.5b ~~Kas kecil kasir (FR-POS-23)~~ — **dihapus 2026-12-14** bersama modul akuntansi (migration `00159_remove_accounting`).

**Fase 6 — Pembelian** (keputusan 2026-10-09; UI `purchase-orders.html`, `suppliers.html`)
- [x] 6.1 **HPP per cabang**: tabel `item_outlet_costs` (`00035`); `items.avg_cost/last_cost` = HPP awal/bawaan cabang yang belum punya baris. Penjualan, pecah satuan, opname, daftar/detail item memakai HPP cabang
- [x] 6.2 **(selesai 2026-10-09)** Pembelian langsung tunai/kredit (`purchases`, `purchase_lines`, biaya lain dinamis `purchase_costs`; stok masuk Display/Gudang per baris; HPP rata-rata tertimbang per cabang dalam transaksi yang sama)
- [ ] 6.3 Hutang + pembayaran (meniru `receivable`) + saldo awal hutang (FR-ONB-05) + aging — **pembayaran + daftar + aging + tolak edit/batal nota terbayar selesai 2026-10-09** (`00041`, `internal/payable`, `/supplier-payables`); pelunasan kolektif per pemasok/member selesai 2026-10-09 (`00042`); sisa: saldo awal hutang, pembatalan pembayaran
- [ ] 6.4 PO → penerimaan bertahap (PO opsional; pembelian tanpa PO tetap ada; PO tidak menggerakkan stok)
- [x] 6.5 Mutasi antar bucket — **selesai 2026-10-09** bersama mutasi antar cabang (dokumen `stock_transfers` yang sama); prasyarat retur beli (6.6) terpenuhi
- [x] 6.6 Retur beli: **hanya dari bucket Retur** (tanpa bypass ke Display/Gudang; barang dimutasi dulu ke Retur), merujuk nota asal, qty ≤ dibeli − diretur; potong hutang, kelebihan = dana dikembalikan pemasok — **selesai 2026-10-09** (`00044`, `/purchase-returns`); kredit pemasok (saldo) belum ada
- [x] 6.7 Edit/batal pembelian (pola revisi seperti penjualan) — selesai 2026-10-09 (`00040`); sisa: tolak bila hutang sudah dibayar → setelah 6.3

**Keputusan Fase 6 (pengguna, 2026-10-09):** HPP **per cabang**, metode **rata-rata tertimbang** = `(stok_cabang_sebelum × HPP lama + qty × HPP baris) ÷ (stok_sebelum + qty)`; "stok sebelum" = semua bucket cabang itu, dihitung SEBELUM movement masuk (bug legacy: dihitung sesudah); stok sebelum ≤ 0 → HPP baru = HPP baris; HPP baris = harga setelah diskon bertingkat + alokasi biaya lain nota (proporsional nilai baris), **PPN masukan dipisah dari HPP**. Satuan pembelian = **satuan dasar** saja. Diskon baris **4 tingkat persen bertingkat** (opsional). Biaya beban per barang & EXP ditiadakan; cukup **biaya lain di level nota** (dinamis). PO opsional. Edit/batal setelah barang terjual: HPP dihitung mundur `(stok × HPP − qty × HPP baris) ÷ (stok − qty)` (dibiarkan bila stok sisa ≤ 0), dibatasi batas hari edit tenant.

**Fase 7 — Laporan**: penjualan, pembelian, stok, piutang/hutang (UI `sales-report.html`, `stock-summary-report.html`, dll.) — query langsung/materialized view, bukan SP generik
- [x] 7.1 Laporan penjualan ringkas per tanggal (`GET /reports/sales/by-date`, rentang ≤366 hari, filter outlet/kasir/kategori/metode bayar, `hide_empty`, zona waktu outlet) + **detail pernota** (`GET /reports/sales/detail`, keyset `(created_at,id)`, filter + status, isi nota sekali query per halaman); ekspor **XLSX + PDF LEGAL landscape** di kedua laporan; halaman web `/reports/sales/{by-date,detail}` (Combobox server-side, presets); izin modul `sales_reports.view` — selesai 2026-10-15. **Per Kasir / rekonsiliasi laci** (`GET /reports/sales/cashiers`, halaman `/reports/sales/cashiers`, XLSX+PDF) selesai 2026-10-15; **Per Faktur Detail, Omset Pelanggan, Pelanggan Per Faktur (akordion sampai barang)** (`/reports/sales/{invoice-detail,customers,customer-invoices}`, XLSX+PDF) selesai 2026-10-15; **Laporan Retur Penjualan/Pembelian Per Faktur & Per Faktur Detail** (`/reports/{sales-returns,purchase-returns}/*`, XLSX+PDF, rasio retur) selesai 2026-10-15
- [x] 7.2 Laporan persedian barang (`GET /reports/stock/valuation`, keyset per nama, saldo `stock_balances` (tanpa filter tanggal) atau `balance_after` movement terakhir per bucket (dengan `to`), total seluruh hasil filter di luar paginasi, indeks `00078`) + halaman `/reports/stock/valuation`; izin modul baru `stock_reports.view` — selesai 2026-10-15
- [ ] 7.3 Sisa Fase 7: mutasi stok (sesuai PRD §6.3); laporan pembelian dan **laporan hutang/piutang** (beredar+aging, pembayaran, saldo per pihak, buku bantu, saldo di pemasok; `/reports/{payables,receivables}/*`, `/reports/supplier-credits`) sudah selesai 2026-10-15; ringkasan harian `sales_daily_summary` (migration `00077`) belum diaktifkan — hook tulis dibebas-pintaskan sampai volume data membutuhkan (keputusan 2026-10-15)

**Fase 8 — Modul opsional (sesuai scope 1.1)**: Resto/KDS → **Fase 11**, Acipay, payment gateway

**Fase 8a — Akuntansi SIAK: DIHAPUS 2026-12-14** (akuntansi dibangun sebagai modul mandiri terpisah; ARUS tidak lagi memiliki jurnal/COA).
- [x] 8a.1 Jurnal ringkasan harian ke IAS (`/ias`, izin `ias`): draf per outlet/hari/sumber, pembaruan draf, jurnal selisih setelah diposting (2026-12-16).
- [x] 8a.2 Jurnal IAS ke beberapa perusahaan (dipilih per outlet, pemetaan akun per perusahaan) + jurnal opname dan mutasi stok (2026-12-16).

**Fase 8b — HalloArus: asisten AI hanya-baca (permintaan pengguna 2026-10-11)**
- [x] 8b.1 Menu Utama → HalloArus (`/halloarus`, izin `ai_assistant`): chat dengan Claude, API key milik tenant (BYOK, dienkripsi), 16 tool baca di semua domain (penjualan, stok, piutang/hutang, pembelian, kas/shift, akuntansi), transaksi READ ONLY, pelanggan dianonimkan
- [x] 8b.3 Akun gratis (kuota harian, key platform) dan connector MCP untuk langganan Claude pengguna
- [x] 8b.4 (2026-11-06) Aksi tulis HalloArus lewat USULAN + persetujuan pengguna di kartu: izin `ai_assistant.create`; MCP tetap hanya-baca
- [x] 8b.6 (2026-11-06) Penyedia AI kustom per tenant (OpenAI-compatible: base URL + model + key terenkripsi, anti-SSRF, maks 5)
- [x] 8b.7 (2026-11-06) Riwayat percakapan terenkripsi (pemilik saja, 90 hari, saklar tenant, percakapan sementara, hapus semua) + redesain tampilan HalloArus bertema AI
- [x] 8b.8 (2026-11-06) Kebijakan HalloArus oleh Platform Admin: aturan global + pengecualian per tenant (domain data, aksi tulis, HPP/laba, BYOK/kustom, foto nota, riwayat, MCP, akun gratis, batas pemakaian); aturan platform menang atas izin role (`/platform/halloarus`)
- [x] 8b.9 (2026-11-06) Aturan operator HalloArus dalam Markdown (global + per tenant, hanya Platform Admin, berversi) disisipkan ke prompt sebagai aturan wajib; batas keras tetap di kode
- [x] 8b.10 (2026-11-06) Uji tanya aturan operator (draf tanpa data tenant), domain `members`, masking pelanggan dengan ID member, aturan global bawaan, modal pengecualian bergaya matriks
- [ ] 8b.5 Lanjutan aksi tulis: update, pembelian dari foto nota, setujui-otomatis berbatas nominal, toggle per tenant, panduan tenant (Markdown)
- [ ] 8b.2 Belum: streaming jawaban, kuota token per tenant, tool laporan tambahan (transfer stok, voucher, harga beli)

**Fase 10 — Kasir Mobile Android [PRD §7.11, §6.2, §15.4]**
- **Keputusan pengguna 2026-10-10: aplikasi kasir mobile dibuat dengan Flutter di `source/mobile/` (menggantikan usulan Capacitor di 10.1), dikerjakan LEBIH CEPAT dari rencana karena dibutuhkan segera; import barang (3.4) menyusul. Konsekuensi: template struk (`receipt.ts`/`escpos.ts`) harus ditulis ulang di Dart, UI kasir dibuat dari nol memakai API Go yang sama. PRD §7.11/§15.4 belum diselaraskan.**
- [ ] 10.0 Validasi (M0): klien peminta, perangkat & printer nyata (PRD Q11–Q17); jangan mulai 10.1 sebelum go-live pilot web kecuali pengguna menyetujui
- [ ] 10.1 (M1) Flutter (bukan Capacitor) — **sebagian 2026-10-10: proyek `source/mobile/` + login (jalur auth native tanpa cookie, sesi pulih dari Keystore) selesai**; **kasir mobile 2026-10-11: member/poin, diskon/biaya, kredit+DP, nota pending, pintasan, salesman selesai**; **QRIS EraPay force-save 2026-10-15: paritas web — panel "Simpan paksa" + persetujuan PIN `qris_force`, peringatan & tanda struk `erapay_pending`**; sisa: tabel perangkat + cabut per perangkat; kanal/perangkat di nota; filter kategori, kupon; cetak Bluetooth ESC/POS dari model struk server (kode selesai 2026-10-11, uji printer fisik menunggu); tahan sinyal buruk
- [ ] 10.2 (M2) printer bawaan perangkat POS, tablet lanskap, scanner HID
- [ ] 10.3 (M3) offline — hanya bila PRD Q13 = ya dan aturan konflik disetujui

**Fase 9 — Onboarding & go-live (tanpa migrasi data, PRD §12)**
- [ ] 9.1 Wizard setup tenant: profil → outlet (pajak, zona waktu, format nota) → user & role → import barang → saldo awal (FR-ONB-06)
- [ ] 9.2 Checklist & panduan go-live toko pilot (opname malam H-1, ekspor laporan legacy untuk histori, pelatihan, rencana mundur)
- [ ] 9.3 Toko pilot go-live; perbaikan minggu pertama; lalu onboarding toko lain bertahap

**Fase 11 — F&B: restoran & kedai kopi [PRD §7.8, FR-RES-*, FR-MD-05]** (arah dari pengguna 2026-12-25; rincian masih **[USULAN]** sampai 11.0 disetujui, kecuali bagian "Keputusan pengguna")

Sasaran: satu alur utuh **pesan → dapur/bar → bayar**. Dua pola layanan: **makan dulu bayar nanti** (resto: meja, pesanan terbuka, split bill) dan **bayar dulu** (kedai kopi: nomor antrean, varian, layar bar). Acuan visual: `restaurant-pos.html`, `table-floor-map.html`, `kds-queue.html`, `order-board.html`, `menu-builder.html`.

*11A — Persiapan*
- [ ] 11.0 Validasi & keputusan: nama restoran pilot (jumlah meja, pembagian dapur/bar); persetujuan "Perlu diputuskan" di bawah (PRD Q20, Q21). PRD §7.8/§7.4 sudah diselaraskan (v0.5, 2026-12-25)
- [x] 11.1 Spec test hitungan F&B: `source/tests/spec/restaurant_bill.yaml` (R01–R10) — **disetujui pengguna 2026-12-25**. Belum tercakup: kupon, poin, biaya metode bayar, dan diskon setelah sebagian orang membayar; lengkapi sebelum 11.9

*11B — MVP: pesan → dapur → bayar*
- [x] 11.2 Mode F&B per outlet (mati secara bawaan; kasir ritel tidak berubah) dengan pilihan pola layanan (2026-12-25; aturan di PRD §7.8)
- [x] 11.3 Varian & tambahan menu: ukuran, level gula/es/pedas, topping; wajib/opsional, batas pilihan, selisih harga dihitung server (FR-MD-05) (2026-12-25; halaman `/option-groups`, hanya berlaku di outlet ber-Mode Restoran). ARUS Mobile menyusul di 11.10. Belum: stok bahan per pilihan (11.13–11.14)
- [x] 11.4 Pesanan terbuka di server: makan di tempat/bawa pulang, tambah item bertahap, catatan item, nomor antrean, idempoten (nota pending sekarang hanya tersimpan di browser). Saat dibayar menjadi nota lewat service penjualan yang ada (FR-RES-02, FR-RES-06). Mode Restoran tidak bisa dimatikan selama ada pesanan terbuka (2026-12-25; `/orders`, migrasi `00168`, kasir modern dan klasik). ARUS Mobile: lewat mode pelayan (11.10)
- [x] 11.5 Meja: daftar per area, status kosong/terisi, pindah dan gabung meja; tanpa denah geser-geser (FR-RES-01, FR-RES-02) (2026-12-25; halaman `/tables`, tombol **Meja & Pesanan** di kasir, migrasi `00169`). ARUS Mobile: lewat mode pelayan (11.10). Status "dipesan" selesai di 11.11
- [x] 11.6 Layar dapur/bar realtime (KDS): baru → diproses → siap → tersaji, dipisah per stasiun, notifikasi ke kasir/pelayan (FR-RES-03, FR-RES-04) (2026-12-25; layar `/kitchen`, stasiun `/stations`, migrasi `00170`, termasuk paket PRO sejak `00177`, tombol **Status pesanan** di kasir). Penjualan langsung di outlet Mode Restoran ikut masuk dapur. Belum: item yang ditambah lewat edit nota tidak masuk dapur. ARUS Mobile: siap antar dan tandai tersaji di mode pelayan (11.10), tanpa layar dapur
- [x] 11.7 Menu habis sekali ketuk; batal item yang sudah masuk dapur wajib alasan + PIN dan tercatat di audit (FR-RES-07, FR-RES-08) (2026-12-25; tombol **Menu habis** di kasir dan layar dapur, **Batalkan** per item di pesanan, migrasi `00171`). Batal seluruh pesanan kini juga butuh PIN. ARUS Mobile: batal seluruh jumlah satu item (11.10). Belum di mobile: menandai menu habis, batal sebagian jumlah
- [x] 11.8 Biaya layanan (%) per outlet, dengan pengaturan per outlet apakah ikut dikenai pajak, dan cetak tagihan sementara (FR-RES-09) (2026-12-25; untuk **makan di tempat**, dan bawa pulang bila diatur per outlet; migrasi `00172`–`00173`, `00175`, tombol **Cetak tagihan** di pesanan kasir web). ARUS Mobile: layanan di layar bayar dan struk (11.10). Belum di mobile: cetak tagihan
- [x] 11.9 Split bill dengan **nama bebas (bukan member)**: per item (termasuk item dimakan bersama) dan bagi rata; **gabung beberapa nama jadi satu nota dan pisah lagi** selama belum dibayar; nota lunas cukup dicetak struk per nama; satu nota boleh beberapa pembayar dengan metode yang sama; meja menampilkan sudah dibayar/sisa dan baru selesai saat sisa nol; item terbayar terkunci; pembayaran sebagian langsung masuk hitungan shift (FR-RES-10) (2026-12-25; tombol **Split bill** di pesanan kasir web, **Struk per nama** di layar sukses dan Penjualan Hari Ini, migrasi `00174`). Member, poin, kupon, biaya lain, dan kredit tidak bisa dipakai di split bill. Belum: ARUS Mobile, nama pembayar di laci detail nota
- [x] 11.10 Mode pelayan **web (HP/tablet) dan ARUS Mobile**: pilih meja, ambil/tambah pesanan, kirim ke dapur, tanpa pembayaran; memakai API pesanan yang sama, aturan hanya di server (FR-RES-05) (2026-12-25; izin **Mode Pelayan** di jabatan, halaman `/pelayan` di web dan aplikasi, migrasi `00176`). Kasir ARUS Mobile kini memilih varian dan jenis pesanan. Belum: aplikasi belum dicoba di perangkat Android; di mobile belum ada split bill, bayar pesanan terbuka, dan cetak tagihan; pemberitahuan siap antar di mobile hanya saat layar meja terbuka
- [x] 11.11 Reservasi meja dengan DP: nama bebas + telepon, jam, jumlah tamu; status meja "dipesan"; DP masuk hitungan shift dan memotong tagihan (FR-RES-02). **Terapkan juga:** Mode Restoran tidak bisa dimatikan selama ada DP belum selesai (2026-12-25; tab **Reservasi** di **Meja & Pesanan**, migrasi `00178`–`00179`). ARUS Mobile hanya mengurangi sisa tagihan dengan DP; layar reservasi dan tanda "dipesan" belum ada di sana

*11C — Resep & bahan baku* (setelah MVP restoran; didahulukan saat menggarap kedai kopi)
- [ ] 11.12 Bahan baku: penanda barang yang tidak tampil di kasir; satuan beli (kg/karung/dus) dikonversi ke satuan dasar (gram/ml), karena pembelian kini hanya satuan dasar; ketelitian HPP bahan murah per gram/ml (kini 2 desimal)
- [ ] 11.13 Resep per menu, varian, dan tambahan (mis. kopi 18 gram, less sugar = gula 10 gram); opsional per menu; tampil modal dan laba kotor
- [ ] 11.14 Spec test pemotongan bahan disetujui pengguna, lalu pemotongan bahan otomatis lewat `stock_movements` dalam transaksi nota yang sama; resep dan HPP di-snapshot di nota; batal nota mengembalikan bahan, yang telanjur dimasak dicatat sebagai bahan terbuang
- [ ] 11.15 Laporan F&B: menu terlaris, laba per menu, pemakaian bahan, selisih opname, bahan terbuang

*11D — Lanjutan*
- [ ] 11.16 Split bill nominal bebas
- [ ] 11.17 Printer dapur/bar (print-agent kini satu printer dan hanya melayani PC yang sama)
- [ ] 11.18 Bahan setengah jadi (sirup, sambal, cold brew): pencatatan produksi
- [ ] 11.19 Pesan sendiri lewat QR meja
- [ ] 11.20 Denah meja visual

**Keputusan pengguna (2026-12-25):**
- Pilot pertama = **restoran** (makan dulu, bayar nanti); kedai kopi menyusul.
- Biaya layanan kena pajak atau tidak **diatur per outlet**. Bila kena pajak, biaya layanan masuk dasar pajak; ini tambahan terhadap urutan nota PRD §7.4, yang menambah biaya lain setelah pajak. Aturan pajak daerah tetap perlu dicek.
- Pelayan memakai **web dan ARUS Mobile**, keduanya masuk MVP.
- Reservasi dengan DP **masuk MVP**. DP saat tamu batal atau tidak datang **diatur per outlet**: dikembalikan atau hangus.
- Split bill: pajak, biaya layanan, dan diskon nota dibagi **sesuai porsi belanja**; bagian dibulatkan ke rupiah penuh, sisa pembulatan ke pembayar terakhir.
- Biaya layanan dihitung setelah diskon. Tagihan yang sudah dibayar tidak dihitung ulang saat meja menambah pesanan. Kelebihan DP dikembalikan; DP hangus = pendapatan lain, bukan penjualan.
- Tagihan per nama dapat digabung dan dipisah selama belum dibayar; satu tagihan yang dibayar = satu nota. Setelah lunas, pemisahan cukup lewat **cetak struk per nama** tanpa mengubah nota. Nota kredit tetap wajib member.

**Perlu diputuskan (11.0):**
- Untuk 11C: bahan dipotong saat nota dibayar (usulan) atau saat pesanan masuk dapur; stok bahan kurang tetap boleh dijual dengan peringatan (usulan) atau ditolak?
