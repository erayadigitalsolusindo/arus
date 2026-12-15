package pharmext

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aciraba/internal/stock"
)

// Bucket departemen RS (migrasi 00155). Nilai tambahan di samping bucket toko biasa (stock.BucketDisplay/
// Warehouse/Returns) dari paket stock. Hanya dipakai lewat rute pharmext (tenant simrs_tenant aktif);
// tenant retail tidak pernah menulis nilai ini (validasi: BucketDepo).
const (
	BucketFarmasi        = "farmasi"
	BucketDepoRawatJalan = "depo_rawat_jalan"
	BucketDepoRawatInap  = "depo_rawat_inap"
	BucketIGD            = "igd"
)

var bucketDepoValid = map[string]bool{
	BucketFarmasi:        true,
	BucketDepoRawatJalan: true,
	BucketDepoRawatInap:  true,
	BucketIGD:            true,
}

// BucketDepo melaporkan apakah s adalah salah satu bucket departemen RS (bukan bucket toko biasa).
func BucketDepo(s string) bool { return bucketDepoValid[s] }

// DaftarBucket mendaftarkan bucket departemen RS ke validator stock. Panggil sekali dari cmd/api/modules.go
// di blok pendaftaran pharmext; menghapus blok itu (uninstall modul) membuat bucket ini tidak sah lagi.
func DaftarBucket() {
	for b := range bucketDepoValid {
		stock.IzinkanBucket(b)
	}
}

// depoDefault = depo bawaan yang disiapkan saat modul pharmext diaktifkan untuk sebuah tenant (kode -> nama tampil).
var depoDefault = map[string]string{
	BucketFarmasi:        "Gudang Farmasi",
	BucketDepoRawatJalan: "Depo Rawat Jalan",
	BucketDepoRawatInap:  "Depo Rawat Inap",
	BucketIGD:            "Depo IGD",
}

// SeedDepoDefault menulis baris stock_depo bawaan untuk tenant (lihat migrasi 00157 & stock.BucketValidForTenant).
// Idempoten (ON CONFLICT DO NOTHING): aman dipanggil ulang, tidak menimpa nama/status yang sudah diubah admin.
// Dipanggil dalam transaksi yang sama dengan pengaktifan simrs_tenant (lihat cmd/pharmextaktif), bukan lewat
// trigger DB, supaya alur aktivasi modul bisa diuji dan ditelusuri seperti kode Go lainnya.
func SeedDepoDefault(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) error {
	for code, name := range depoDefault {
		if _, err := tx.Exec(ctx, `INSERT INTO stock_depo (tenant_id, code, name) VALUES ($1, $2, $3)
			ON CONFLICT (tenant_id, code) DO NOTHING`, tenantID, code, name); err != nil {
			return err
		}
	}
	return nil
}
