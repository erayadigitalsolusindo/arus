# Deploy ACIRABA di aaPanel (VPS sendiri)

Jalur ini **sudah dijalankan di server nyata (2026-10-08)**: aaPanel dengan **Apache**, POS lama di server yang sama.
Domain: **web** `arus.erayadigital.co.id` · **API** `arus-api.erayadigital.co.id` (dua nama di bawah satu domain induk = *same-site*, jadi cookie refresh `SameSite=Lax` berfungsi).

```
Browser ──► Cloudflare (proxy, SSL Full strict) ──► Apache aaPanel (80/443)
                                                      ├─ arus.…     → berkas statis /www/wwwroot/arus/web
                                                      └─ arus-api.… → reverse proxy → 127.0.0.1:8080 (program Go, systemd)
                                                                        ├─ 127.0.0.1:5433 PostgreSQL 16 (Docker)
                                                                        ├─ 127.0.0.1:6380 Redis 7 (Docker)
                                                                        └─ /www/wwwroot/arus/data/uploads
```

Prinsip: **tidak mengubah apa pun milik situs lain** di server (web server, Node bawaan, PHP). Go dan Node untuk build dipasang di folder sendiri; build dilakukan di server (bukan di laptop).
Bila aaPanel Anda memakai **Nginx**, langkah 7 punya varian Nginx (berkas `nginx-*.conf`).

## 0. Prasyarat
- DNS: record `arus` dan `arus-api` mengarah ke server (boleh lewat Cloudflare). Di Cloudflare, SSL/TLS mode **Full (strict)**, bukan Flexible (Flexible membuat cookie `Secure` dan login berputar).
- aaPanel: sudah ada **Docker**. Situs `arus.…` dan `arus-api.…` sudah dibuat di Website (SSL Let's Encrypt aktif, Force HTTPS). **Jangan** memasang Nginx/Supervisor tambahan hanya untuk ini.
- Di server: `git`, `rsync`, `goose` (`goose --version`). Pasang goose bila belum:
  ```bash
  sudo curl -fsSL https://github.com/pressly/goose/releases/latest/download/goose_linux_x86_64 -o /usr/local/bin/goose
  sudo chmod +x /usr/local/bin/goose
  ```
- Siapkan akun SMTP (API menolak start di mode production tanpa `SMTP_HOST`).
- Firewall: buka hanya 80, 443, SSH, dan port panel. **Jangan buka 5433/6380/8080.**

## 1. Folder dan file deploy
```bash
sudo mkdir -p /www/wwwroot/arus/{api,web,deploy,data/uploads,backups}
sudo chown -R www:www /www/wwwroot/arus/{api,web,data}

git clone --depth 1 -b main https://github.com/erayadigitalsolusindo/arus.git ~/arus-src
sudo cp -r ~/arus-src/source/deploy/. /www/wwwroot/arus/deploy/
ls /www/wwwroot/arus/deploy        # harus ada: docker-compose.yml  initdb  aapanel
```
- Repo privat: *Username* = akun GitHub, *Password* = **Personal Access Token** fine-grained (repo ini saja, **Contents: Read-only**).
- Folder `/www/wwwroot/arus/deploy` hanya menyimpan compose, skrip, dan `.env` rahasia. Kode sumber hidup di `~/arus-src`.

## 2. PostgreSQL + Redis (Docker)
```bash
cd /www/wwwroot/arus/deploy
sudo cp .env.example .env && sudo nano .env      # semua password: openssl rand -hex 24 ; POSTGRES_PORT=5433 REDIS_PORT=6380
sudo chmod 600 .env
sudo docker compose --env-file .env up -d
sudo docker ps                                    # aciraba_postgres & aciraba_redis (healthy)
sudo ss -tlnp | grep -E '5433|6380'               # harus 127.0.0.1, bukan 0.0.0.0
```
Gunakan password **hex** (huruf-angka) agar aman di URL koneksi. `POSTGRES_APP_PASSWORD` hanya terbaca saat volume pertama dibuat; mengubahnya kemudian butuh `ALTER ROLE aciraba_app PASSWORD '…'`.

## 3. Konfigurasi API (`api/.env`)
Perintah ini membuat file dan mengisi password dari `deploy/.env` serta `JWT_SECRET` dan token setup secara otomatis. Tidak ada rahasia yang dicetak, dan berhenti bila `api/.env` sudah ada:
```bash
sudo bash <<'EOF'
set -euo pipefail
D=/www/wwwroot/arus
get() { grep -E "^$1=" "$D/deploy/.env" | head -1 | cut -d= -f2-; }
grep -q ganti "$D/deploy/.env" && { echo "STOP: deploy/.env masih berisi password contoh"; exit 1; }
[ -e "$D/api/.env" ] && { echo "STOP: api/.env sudah ada, tidak ditimpa"; exit 1; }
cp "$D/deploy/aapanel/env.production.example" "$D/api/.env"
sed -i \
  -e "s|GANTI_APP_PASSWORD|$(get POSTGRES_APP_PASSWORD)|" \
  -e "s|GANTI_OWNER_PASSWORD|$(get POSTGRES_PASSWORD)|" \
  -e "s|GANTI_REDIS_PASSWORD|$(get REDIS_PASSWORD)|" \
  -e "s|^JWT_SECRET=.*|JWT_SECRET=$(openssl rand -base64 48 | tr -d '\n')|" \
  -e "s|^PLATFORM_SETUP_TOKEN=.*|PLATFORM_SETUP_TOKEN=$(openssl rand -hex 24)|" \
  "$D/api/.env"
chmod 600 "$D/api/.env"; chown www:www "$D/api/.env"
echo "api/.env dibuat"
EOF
sudo nano /www/wwwroot/arus/api/.env      # isi SMTP_HOST/PORT/USER/PASS/FROM
```
- **Simpan `JWT_SECRET` di password manager** (`sudo grep ^JWT_SECRET /www/wwwroot/arus/api/.env`). Jangan diganti setelah live: PIN penyetuju dan 2FA admin jadi tak terbaca.
- Cek tanpa mencetak rahasia: `sudo grep -c GANTI /www/wwwroot/arus/api/.env` harus `0`.
- **Ukuran pool DB:** `DATABASE_URL` memuat `&pool_max_conns=20` (tanpa itu bawaan pgx: 4 atau jumlah CPU). **Server lama: tambahkan sendiri** di `api/.env`, lalu `sudo systemctl restart arus-api`. Jumlah pool semua proses harus di bawah `max_connections` Postgres (bawaan 100; cek dengan `SHOW max_connections`), dengan sisa untuk goose, backup, dan admin.
- Password Redis di `api/.env` **harus sama** dengan `deploy/.env`:
  ```bash
  a=$(sudo grep -E '^REDIS_PASSWORD=' /www/wwwroot/arus/deploy/.env | cut -d= -f2-)
  b=$(sudo grep -E '^REDIS_URL=' /www/wwwroot/arus/api/.env | sed -E 's#^REDIS_URL=redis://[^:]*:([^@]*)@.*#\1#')
  [ "$a" = "$b" ] && echo SAMA || echo BEDA
  ```

## 4. Alat build di server (sekali, terisolasi)
Go ke `/usr/local/go`, Node ke `/opt/node26`. Node sistem **tidak diganti** (aplikasi lama mungkin memakainya).
```bash
# Go 1.27.1 — cocokkan hash dengan https://go.dev/dl/
cd /tmp
curl -fLO https://go.dev/dl/go1.27.1.linux-amd64.tar.gz
echo "63d339f0da5ab53635a56f2490a7984dfe12dfcff22ad749f63edaf590168445  go1.27.1.linux-amd64.tar.gz" | sha256sum -c -
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.27.1.linux-amd64.tar.gz
/usr/local/go/bin/go version && rm go1.27.1.linux-amd64.tar.gz

# Node 26 — dicek lewat SHASUMS256.txt
BASE=https://nodejs.org/dist/latest-v26.x
curl -fsSO $BASE/SHASUMS256.txt
F=$(grep -o 'node-v26[0-9.]*-linux-x64\.tar\.xz' SHASUMS256.txt | head -1)
curl -fsSO $BASE/$F
grep " $F\$" SHASUMS256.txt | sha256sum -c -
sudo mkdir -p /opt/node26 && sudo tar -xJf $F -C /opt/node26 --strip-components=1
/opt/node26/bin/node -v && rm -f $F SHASUMS256.txt
```
Kedua pemeriksaan hash harus `OK`; bila tidak, jangan dipasang. Build web memakai Bun (`bun.lock`); pasang Bun di mesin build (`curl -fsSL https://bun.sh/install | bash`) selain Node.

## 5. Skrip build, update, dan cek
Salin ke home user admin (bukan dijalankan dari repo, supaya `git pull` tidak mengubah skrip yang sedang berjalan):
```bash
cp ~/arus-src/source/deploy/aapanel/{update-arus,cek-arus}.sh ~/
chmod +x ~/update-arus.sh ~/cek-arus.sh
```
Bila skrip di repo berubah, salin ulang dengan perintah yang sama. `build-release.sh` **tidak** disalin: IAS di server yang sama memakai nama `~/build-release.sh`, jadi `update-arus.sh` memanggilnya langsung dari repo.

Env web (`VITE_*`, lihat `source/web/.env.example`) diisi di `~/arus-src/source/web/.env` dan baru berlaku setelah build ulang. `VITE_IAS_URL=https://ias.erayadigital.co.id` menampilkan kartu IAS; isi hanya bila SSO Eraya di IAS sudah dikonfigurasi (`/auth/eraya/start` tidak 404).

## 6. Rilis pertama dan service API
Restart sengaja dilewati pada rilis pertama karena service belum ada:
```bash
bash ~/arus-src/source/deploy/aapanel/build-release.sh   # menghasilkan ~/release.tar.gz (beberapa menit)
sudo env RESTART_CMD=true bash /www/wwwroot/arus/deploy/aapanel/update.sh ~/release.tar.gz
```
Di akhir muncul `PERINGATAN: /healthz tidak menjawab`; itu wajar. Lalu daftarkan API sebagai service **systemd** (bukan Supervisor):
```bash
sudo cp ~/arus-src/source/deploy/aapanel/arus-api.service /etc/systemd/system/arus-api.service
sudo systemctl daemon-reload
sudo systemctl enable --now arus-api
sleep 3; curl -s http://127.0.0.1:8080/healthz; echo
```
Harus: `{"checks":{"postgres":"ok","redis":"ok"},"status":"ok"}`. Log: `sudo journalctl -u arus-api -n 50 --no-pager`.
Service hidup lagi sendiri saat mati (`Restart=always`) dan saat boot. Unit ini juga membatasi proses: tanpa hak istimewa baru, sistem berkas hanya-baca kecuali `/www/wwwroot/arus/data`.

## 7. Situs di aaPanel (Apache)

**Situs API `arus-api.erayadigital.co.id`** — Website → situs itu → **Reverse proxy** → Add:

| Kolom | Isi |
|---|---|
| Proxy name | `arus-api` |
| Target URL | `http://127.0.0.1:8080` |
| Send domain | `$host` |
| Cache | mati |

**IP asli pengunjung (wajib, situs API).** Batas percobaan per IP, allowlist IP API eksternal, dan IP di audit memakai alamat yang diteruskan Apache. Reverse proxy aaPanel saja meneruskan header kiriman klien apa adanya, sehingga IP bisa dipalsukan.
1. Pastikan modul aktif (harus muncul `headers_module` dan `remoteip_module`):
   ```bash
   sudo /www/server/apache/bin/httpd -M | grep -E 'headers|remoteip'
   ```
   Bila `remoteip_module` tidak muncul: aaPanel → Apache → Config, aktifkan baris `LoadModule remoteip_module modules/mod_remoteip.so`.
2. Website → situs API → Settings → **Config**: tempel isi `apache-api-realip.conf` di dalam **setiap** `<VirtualHost>` (port 80 dan 443). Bila memakai domain kustom, aktifkan baris `RemoteIPTrustedProxy GANTI_IP_EDGE` dengan IP publik server edge.
3. Uji lalu muat ulang (batalkan perubahan bila bukan `Syntax OK`):
   ```bash
   sudo /www/server/apache/bin/httpd -t && sudo /www/server/apache/bin/apachectl graceful
   ```
4. Verifikasi dari komputer Anda (bukan dari server), dengan header palsu:
   ```bash
   curl -4 -s https://api.ipify.org; echo      # IP publik Anda
   curl -4 -s -o /dev/null -w '%{http_code}\n' -H 'X-Forwarded-For: 203.0.113.66' -H 'X-Real-IP: 203.0.113.66' \
     'https://arus-api.erayadigital.co.id/public/domain-check?domain=uji-ip.example.test'      # 404 = normal
   ```
   Lalu di server, lihat IP yang dipakai API (kunci pembatas per IP di Redis, bertahan 1 jam):
   ```bash
   P=$(sudo grep -E '^REDIS_PASSWORD=' /www/wwwroot/arus/deploy/.env | cut -d= -f2-)
   sudo docker exec -e REDISCLI_AUTH="$P" aciraba_redis redis-cli --scan --pattern 'rl:public-domain-check:*'
   ```
   IP publik Anda harus ada di daftar dan `203.0.113.66` tidak boleh ada. Ulangi `curl` yang sama ke domain kustom (bila ada): hasilnya harus tetap IP publik Anda, bukan IP server edge.

Rentang Cloudflare di berkas itu perlu dicocokkan sesekali dengan `https://www.cloudflare.com/ips-v4` dan `/ips-v6`. Rentang itu dipakai bersama semua pelanggan Cloudflare; untuk memastikan permintaan benar-benar lewat zona Anda, aktifkan juga **Authenticated Origin Pulls** dengan sertifikat milik zona sendiri.

**Situs web `arus.erayadigital.co.id`:**
1. Settings → **Site directory** → `/www/wwwroot/arus/web`.
2. **Matikan "Anti-cross-site attack" (`open_basedir`).** Bila menyala, aaPanel menaruh `.user.ini` terkunci (`chattr +i`) di folder itu dan `rsync --delete` di `update.sh` gagal.
3. **URL rewrite** (Apache), tempel isi `apache-web-rewrite.conf` (fallback SPA agar refresh `/items` tidak 404):
   ```apache
   RewriteEngine On
   RewriteCond %{DOCUMENT_ROOT}%{REQUEST_URI} !-f
   RewriteCond %{DOCUMENT_ROOT}%{REQUEST_URI} !-d
   RewriteCond %{REQUEST_URI} !^/_app/
   RewriteRule . /index.html [L]
   ```
   Pakai `%{DOCUMENT_ROOT}%{REQUEST_URI}` persis seperti itu, **bukan** `%{REQUEST_FILENAME}`: di konteks vhost, `REQUEST_FILENAME` membuat semua berkas (termasuk `/_app/…`) dianggap tidak ada, sehingga CSS/JS diganti `index.html` dan halaman putih.

4. **Header keamanan:** Settings → **Config**, tempel isi `apache-web-headers.conf` di dalam **setiap** `<VirtualHost>` (port 80 dan 443), lalu `httpd -t` dan `graceful` seperti langkah 3 di atas. Periksa:
   ```bash
   curl -sI https://arus.erayadigital.co.id/items | grep -iE 'x-frame|nosniff|referrer|content-security|strict-transport'      # 5 baris
   ```
   CSP lengkap ikut di `index.html` hasil build (`source/web/vite.config.ts`), jadi `VITE_API_URL` saat build harus alamat API yang benar. Di Cloudflare, **Rocket Loader harus mati** untuk situs ini (menyisipkan skrip yang ditolak CSP).

**Unggah APK Kasir (Platform Admin, hingga 150 MB)** — batas bawaan Apache/Cloudflare memutus unggahan besar dan browser hanya menampilkan "tidak dapat terhubung ke server". Website → situs API → Settings → **Config** (vhost), tambahkan di dalam `<VirtualHost>`:
```apache
# Unggah APK: jangan putus di tengah jalan (API Go sendiri membatasi 10 menit & 150 MB).
Timeout 600
ProxyTimeout 600
<Location "/platform/mobile/apk">
    LimitRequestBody 167772160
</Location>
```
Lalu `Timeout` global Apache (aaPanel → Apache → Config) minimal 300. **Cloudflare (proxy oranye) membatasi body request 100 MB di paket Free/Pro** (413 tanpa header CORS = terlihat sebagai gagal terhubung). Bila APK > 100 MB: bangun dengan `flutter build apk --split-per-abi` (±20–30 MB per ABI; pakai `arm64-v8a`) atau unggah lewat subdomain DNS-only (awan abu-abu).

*Varian Nginx:* tempel `nginx-api.conf` / `nginx-web.conf` di Config situs masing-masing (jangan dipakai bersama fitur Reverse proxy aaPanel). Keduanya memuat `deploy/nginx-realip.conf` (IP asli di belakang Cloudflare) dan `nginx-web.conf` juga memuat `deploy/nginx-security-headers.conf`, jadi kedua berkas itu harus ada di server dan `nginx -V` harus memuat `http_realip_module`.

Uji:
```bash
curl -s https://arus-api.erayadigital.co.id/healthz; echo
curl -sI https://arus.erayadigital.co.id/items | head -3      # 200, bukan 404
```
Lalu buka `https://arus.erayadigital.co.id/login`.

## 8. Admin platform pertama
```bash
sudo grep ^PLATFORM_SETUP_TOKEN /www/wwwroot/arus/api/.env
```
Buka `https://arus.erayadigital.co.id/platform/setup`, isi token, buat admin, daftarkan 2FA (wajib). Lalu **hapus baris `PLATFORM_SETUP_TOKEN` dari `api/.env`** dan `sudo systemctl restart arus-api`.

## 9a. Backup ke Google Drive dari panel (disarankan)
Platform Admin → Sistem → **Backup**. Dump database (+ gambar) dienkripsi lalu diunggah ke Google Drive tiap hari, tanpa berkas sementara.
1. Server: `sudo apt install postgresql-client-16` (versi ≥ server DB; `pg_dump`/`pg_restore` harus ada di PATH proses API) dan isi `MIGRATE_DATABASE_URL` (role pemilik skema, **bukan** `aciraba_app`: RLS membuat dump role app kosong) di `api/.env`, lalu `sudo systemctl restart arus-api`.
2. Google Cloud Console: buat project → aktifkan **Google Drive API** → OAuth consent screen (External, lalu **Publish app / In production** supaya refresh token tidak kedaluwarsa tiap 7 hari; cakupan `drive.file` tidak perlu verifikasi) → Credentials → OAuth client ID jenis **Web** dengan Authorized redirect URI `https://<host-panel>/platform/backup/callback` (persis seperti yang tampil di halaman Backup).
3. Di halaman Backup: isi client ID + secret → **Hubungkan Google Drive** → buat **passphrase** (tampil sekali, simpan di luar server) → aktifkan jadwal → **Backup sekarang** → **Uji restore**.
Berkas di Drive berakhiran `.enc`. Memulihkan: unduh, lalu `BACKUP_PASSPHRASE=... go run ./cmd/backupdec arus-db-....dump.enc > arus.dump` dan `pg_restore --no-owner -d <db_kosong> arus.dump`; gambar: `.tar.gz.enc` dibuka dengan alat yang sama lalu `tar xzf`. Kehilangan passphrase = salinan tidak bisa dibuka. Backup di panel TIDAK menggantikan WAL archiving (RPO tetap ±24 jam).

## 9. Backup terjadwal (cron lokal, cadangan)
```bash
sudo bash -c 'echo "30 2 * * * root bash /www/wwwroot/arus/deploy/aapanel/backup.sh >> /var/log/arus-backup.log 2>&1" > /etc/cron.d/arus-backup'
sudo bash /www/wwwroot/arus/deploy/aapanel/backup.sh && ls -lh /www/wwwroot/arus/backups
```
Database + unggahan, disimpan 14 hari. **Wajib** disalin ke luar server (rclone/Cloud Storage aaPanel) dan **uji restore sekali** sebelum toko pertama go-live:
`sudo docker exec -i aciraba_postgres pg_restore -U aciraba -d <db_uji> --no-owner < db-YYYY-MM-DD.dump`.

## 10. Update rilis berikutnya
> **Sekali, SEBELUM memasang rilis setelah 2026-12-25:** ambil berkasnya dengan `git -C ~/arus-src pull` (tanpa `update-arus.sh`), lalu pasang `~/arus-src/source/deploy/aapanel/apache-api-realip.conf` sesuai langkah 7. Rilis itu tidak lagi mempercayai `X-Forwarded-For` paling kiri; tanpa konfigurasi tersebut semua pengguna terlihat memakai IP Cloudflare, sehingga batas percobaan mengenai banyak orang sekaligus dan allowlist IP API eksternal menolak mitra.

Satu perintah, sebagai user biasa:
```bash
~/update-arus.sh
```
Urutan: `git pull` → build → backup → migrasi → ganti program → ganti web → restart → cek `/healthz`. Berhenti di langkah pertama yang gagal.
Mundur: migrasi hanya maju. Kembalikan program lama hanya bila migrasi rilis itu kompatibel:
```bash
cd /www/wwwroot/arus/api
sudo install -m 755 -o www -g www aciraba-api.prev aciraba-api
sudo systemctl restart arus-api
```
Bila tidak kompatibel, restore dump `pre-update-*.dump` (semua transaksi sesudah backup itu hilang; hentikan API dulu).

## 11. Cek kesehatan
```bash
~/cek-arus.sh
```
Memeriksa API, akses dari internet, Docker, versi migrasi, umur backup, disk, dan error 1 jam terakhir. `[MASALAH]` pada baris Backup wajar sampai langkah 9 dijalankan.

## Pemecahan masalah
| Gejala | Penyebab umum |
|---|---|
| API menolak start: `JWT_SECRET wajib diisi, minimal 32 karakter` | `JWT_SECRET` kosong atau masih placeholder |
| `healthz` → `redis: down` | Password di `REDIS_URL` beda dengan `REDIS_PASSWORD` di `deploy/.env` (langkah 3) |
| `bun install --frozen-lockfile` gagal | `bun.lock` tidak sinkron dengan `package.json`; jalankan `bun install` lalu commit `bun.lock` |
| `bun install` gagal `EPERM … lightningcss` (Windows) | Dev server/editor memegang `node_modules`; build di server menghindarinya |
| Halaman kosong, console browser: `violates the following Content Security Policy` | Layanan luar baru belum terdaftar di `source/web/vite.config.ts`, `VITE_API_URL` salah saat build, atau Rocket Loader Cloudflare menyala |
| Halaman putih, CSS/JS tak termuat | Rewrite memakai `%{REQUEST_FILENAME}` (lihat langkah 7) |
| `update.sh` gagal di `rsync` | `.user.ini` terkunci di `/www/wwwroot/arus/web`: matikan anti-cross-site di aaPanel, `sudo chattr -i` lalu hapus berkasnya |
| Login berhasil lalu langsung keluar / refresh 401 | `CORS_ORIGINS`/`APP_BASE_URL` tak persis `https://arus.erayadigital.co.id` (tanpa slash akhir), atau Cloudflare mode Flexible |
| Unggah APK "tidak dapat terhubung ke server" | Timeout Apache/`ProxyTimeout` terlalu pendek, `LimitRequestBody`, atau Cloudflare > 100 MB (lihat langkah 7); lihat tab Network browser |
| Unggah gambar gagal 413 | Batas ukuran unggahan di situs API (Apache `LimitRequestBody`, Nginx `client_max_body_size 12m`) |
| Semua pengguna terlihat dari satu IP (rate limit salah sasaran) | `TRUST_PROXY=true` belum diset, atau konfigurasi IP asli belum dipasang (langkah 7) |
| PIN penyetuju/2FA mendadak tak valid | `JWT_SECRET` berubah |
| `git pull` menolak (riwayat dangkal) | Bila tak ada perubahan lokal: `git fetch --depth 1 origin main && git reset --hard origin/main` |
| Gambar hilang setelah update | `UPLOAD_DIR` harus `/www/wwwroot/arus/data/uploads` (di luar folder yang ditimpa) |
