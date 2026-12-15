// Command pharmextaktif mengaktifkan modul farmasi ARUS (pharmext) untuk satu tenant: baris simrs_tenant
// diset aktif dan empat depo bawaan (farmasi, depo_rawat_jalan, depo_rawat_inap, igd) ditulis ke stock_depo,
// dalam SATU transaksi. Menggantikan INSERT manual lewat psql (lihat migrasi 00157, internal/pharmext.SeedDepoDefault)
// supaya aktivasi modul bisa diuji & ditelusuri seperti kode Go lain, bukan logika tersembunyi di trigger DB.
// Aman dijalankan ulang: ON CONFLICT DO NOTHING pada depo, aktif=true pada simrs_tenant tidak menimpa apa pun selain itu.
//
//	cd source/backend && go run ./cmd/pharmextaktif -tenant <uuid>         # dry-run: tampilkan rencana
//	cd source/backend && go run ./cmd/pharmextaktif -tenant <uuid> -yes    # eksekusi
//
// Env: MIGRATE_DATABASE_URL (pemilik skema; simrs_tenant & stock_depo dilindungi RLS per tenant).
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"aciraba/internal/pharmext"
)

func main() {
	tenantFlag := flag.String("tenant", "", "tenant_id (uuid) yang diaktifkan modul pharmext-nya")
	yes := flag.Bool("yes", false, "eksekusi (tanpa ini hanya cek data)")
	flag.Parse()
	_ = godotenv.Load()
	if err := run(*tenantFlag, *yes); err != nil {
		log.Fatal(err)
	}
}

func run(tenantStr string, yes bool) error {
	tenantID, err := uuid.Parse(tenantStr)
	if err != nil {
		return fmt.Errorf("-tenant wajib uuid valid: %w", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("MIGRATE_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	var nama string
	if err := pool.QueryRow(ctx, `SELECT name FROM tenants WHERE id = $1`, tenantID).Scan(&nama); err != nil {
		return fmt.Errorf("tenant %s tidak ditemukan: %w", tenantID, err)
	}
	var sudahAktif bool
	_ = pool.QueryRow(ctx, `SELECT aktif FROM simrs_tenant WHERE tenant_id = $1 AND kode = 'pharmext'`, tenantID).Scan(&sudahAktif)

	if !yes {
		fmt.Printf("DRY-RUN: tenant %q (%s), modul pharmext saat ini aktif=%v.\n", nama, tenantID, sudahAktif)
		fmt.Println("Jalankan lagi dengan -yes untuk mengaktifkan modul + menulis 4 depo bawaan ke stock_depo.")
		return nil
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO simrs_tenant (tenant_id, kode, aktif) VALUES ($1, 'pharmext', true)
		ON CONFLICT (tenant_id, kode) DO UPDATE SET aktif = true, diubah_pada = now()`, tenantID); err != nil {
		return fmt.Errorf("aktifkan simrs_tenant: %w", err)
	}
	if err := pharmext.SeedDepoDefault(ctx, tx, tenantID); err != nil {
		return fmt.Errorf("seed stock_depo: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("Selesai. Modul pharmext aktif untuk tenant %q (%s), 4 depo bawaan tersedia.\n", nama, tenantID)
	return nil
}
