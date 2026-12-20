#!/usr/bin/env bash
# Build rilis DI SERVER: kode dari ~/arus-src -> ~/release.tar.gz (aciraba-api, migrations, web).
# Jalankan langsung dari repo (jangan disalin ke ~, namanya sama dengan skrip IAS); lihat DEPLOY-AAPANEL.md langkah 4-5.
set -euo pipefail
export PATH=/opt/node26/bin:/usr/local/go/bin:$PATH
SRC=$HOME/arus-src/source
API_URL=https://arus-api.erayadigital.co.id
# Host utama web: di host lain (domain kustom tenant) web memanggil API lewat origin yang sama, bukan API_URL (tanpa ini = CORS).
PRIMARY_HOSTS=arus.erayadigital.co.id
OUT=$(mktemp -d)

[ "$(uname -m)" = x86_64 ] || { echo "GAGAL: server bukan x86_64"; exit 1; }
echo "==> alat"; go version; node -v

echo "==> 1/3 build API (Go)"
( cd "$SRC/backend" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o "$OUT/aciraba-api" ./cmd/api )
cp -r "$SRC/backend/db/migrations" "$OUT/migrations"

echo "==> 2/3 build web (SvelteKit)"
( cd "$SRC/web" && bun install --frozen-lockfile && VITE_API_URL="$API_URL" VITE_PRIMARY_HOSTS="$PRIMARY_HOSTS" bun run build )
mkdir -p "$OUT/web"
cp -r "$SRC/web/build/." "$OUT/web/"
# Fallback SPA (Apache): ikut dibawa ke setiap rilis, supaya `update.sh` (rsync --delete) tidak pernah menghapusnya lagi.
cp "$SRC/deploy/aapanel/apache-web-rewrite.conf" "$OUT/web/.htaccess"

echo "==> 3/3 cek isi dan kemas"
for f in aciraba-api migrations/00001_init_tenancy.sql web/index.html web/.htaccess; do
  [ -e "$OUT/$f" ] || { echo "GAGAL: $f tidak ada, rilis tidak dibuat"; exit 1; }
done
tar -czf "$HOME/release.tar.gz" -C "$OUT" .
rm -rf "$OUT"
ls -lh "$HOME/release.tar.gz"
echo "SELESAI"
