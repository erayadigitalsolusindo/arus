// Command webhook mengelola tujuan webhook stok satu tenant secara permanen (bukan skrip sementara).
//
//	cd source/backend
//	go run ./cmd/webhook -tenant <kode|uuid> -aksi lihat
//	go run ./cmd/webhook -tenant <kode|uuid> -aksi daftar -url https://simrs.example/api/v1/farmasi/webhook
//	go run ./cmd/webhook -tenant <kode|uuid> -aksi hapus
//	go run ./cmd/webhook -tenant <kode|uuid> -aksi ulang      # kirim ulang antrean yang gagal
//
// Env: MIGRATE_DATABASE_URL (pemilik skema), JWT_SECRET (kunci segel secret, sama dengan API).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"aciraba/internal/webhook"
)

func main() {
	tenantKode := flag.String("tenant", "", "kode atau uuid tenant")
	aksi := flag.String("aksi", "lihat", "lihat | daftar | hapus | ulang")
	url := flag.String("url", "", "URL penerima (wajib untuk aksi daftar)")
	sebelum := flag.String("kedaluwarsa-sebelum", "", "opsional: hanya ulang antrean sebelum tanggal ini (YYYY-MM-DD)")
	flag.Parse()
	if *tenantKode == "" {
		log.Fatal("flag -tenant wajib diisi")
	}
	if err := jalan(*tenantKode, *aksi, *url, *sebelum); err != nil {
		log.Fatal(err)
	}
}

func tenantID(ctx context.Context, pool *pgxpool.Pool, kode string) (uuid.UUID, error) {
	if id, err := uuid.Parse(kode); err == nil {
		return id, nil
	}
	var id uuid.UUID
	err := pool.QueryRow(ctx, `SELECT id FROM tenants WHERE code = $1`, strings.ToLower(kode)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("tenant %q tidak ditemukan", kode)
	}
	return id, err
}

func jalan(kode, aksi, url, sebelum string) error {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("MIGRATE_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	store, err := webhook.NewStore(pool, os.Getenv("JWT_SECRET"))
	if err != nil {
		return err
	}
	tenant, err := tenantID(ctx, pool, kode)
	if err != nil {
		return err
	}
	switch aksi {
	case "daftar":
		if url == "" {
			return errors.New("aksi daftar butuh -url")
		}
		secret, dibuat, err := store.Simpan(ctx, tenant, url)
		if err != nil {
			return err
		}
		if dibuat {
			fmt.Printf("webhook terdaftar untuk tenant %s\nsecret (tampil sekali, simpan di penerima):\n%s\n", tenant, secret)
		} else {
			fmt.Printf("URL webhook diperbarui; secret tidak berubah.\n")
		}
	case "rotasi":
		secret, err := store.Rotasi(ctx, tenant)
		if err != nil {
			return err
		}
		fmt.Printf("secret calon (belum dipakai). Simpan di penerima, lalu jalankan -aksi aktifkan:\n%s\n", secret)
	case "aktifkan":
		ok, err := store.Aktifkan(ctx, tenant)
		if err != nil {
			return err
		}
		fmt.Printf("secret calon diaktifkan: %v\n", ok)
	case "lihat":
		p, err := store.Ambil(ctx, tenant)
		if errors.Is(err, webhook.ErrTidakAda) {
			fmt.Printf("tenant %s belum punya webhook\n", tenant)
			return nil
		}
		if err != nil {
			return err
		}
		b, _ := json.MarshalIndent(p, "", "  ")
		fmt.Println(string(b))
		cetakAntrean(ctx, pool, tenant)
	case "hapus":
		ok, err := store.Hapus(ctx, tenant)
		if err != nil {
			return err
		}
		fmt.Printf("dihapus: %v\n", ok)
	case "ulang":
		tag, err := pool.Exec(ctx, `UPDATE simrs_webhook_kirim k SET status = 'menunggu', percobaan = 0, berikut_pada = now(), galat = NULL
			FROM simrs_webhook w WHERE w.id = k.webhook_id AND w.tenant_id = $1 AND k.status = 'gagal'
			AND ($2 = '' OR k.dibuat_pada < $2::date)`, tenant, sebelum)
		if err != nil {
			return err
		}
		fmt.Printf("antrean gagal dikembalikan: %d\n", tag.RowsAffected())
	default:
		return fmt.Errorf("aksi %q tidak dikenal (lihat|daftar|hapus|ulang|rotasi|aktifkan)", aksi)
	}
	return nil
}

func cetakAntrean(ctx context.Context, pool *pgxpool.Pool, tenant uuid.UUID) {
	rows, err := pool.Query(ctx, `SELECT k.status, count(*) FROM simrs_webhook_kirim k
		JOIN simrs_webhook w ON w.id = k.webhook_id WHERE w.tenant_id = $1 GROUP BY k.status ORDER BY k.status`, tenant)
	if err != nil {
		return
	}
	defer rows.Close()
	fmt.Println("antrean:")
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err == nil {
			fmt.Printf("  %-10s %d\n", status, n)
		}
	}
}
