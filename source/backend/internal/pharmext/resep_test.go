package pharmext

import (
	"testing"

	"github.com/google/uuid"
)

func TestRapikanResepMasuk(t *testing.T) {
	DaftarBucket()
	valid := resepMasukInput{
		SimrsResepID: "RJ-001", Kelas: "rawat_jalan", Bucket: "depo_rawat_jalan", PasienNama: "Budi",
		Items: []resepItemMasuk{{ItemID: uuid.New(), NamaObat: "Paracetamol", Qty: "2"}},
	}
	if _, err := rapikanResepMasuk(valid); err != nil {
		t.Fatalf("input sah ditolak: %v", err)
	}

	kasus := []resepMasukInput{
		{SimrsResepID: "", Kelas: "rawat_jalan", Bucket: "depo_rawat_jalan", PasienNama: "Budi", Items: valid.Items},
		{SimrsResepID: "RJ-002", Kelas: "igd-salah", Bucket: "depo_rawat_jalan", PasienNama: "Budi", Items: valid.Items},
		{SimrsResepID: "RJ-003", Kelas: "rawat_jalan", Bucket: "", PasienNama: "Budi", Items: valid.Items},
		{SimrsResepID: "RJ-004", Kelas: "rawat_jalan", Bucket: "display", PasienNama: "Budi", Items: valid.Items}, // bucket toko tidak boleh dipakai resep
		{SimrsResepID: "RJ-005", Kelas: "rawat_jalan", Bucket: "depo_rawat_jalan", PasienNama: "", Items: valid.Items},
		{SimrsResepID: "RJ-006", Kelas: "rawat_jalan", Bucket: "depo_rawat_jalan", PasienNama: "Budi", Items: nil},
		{SimrsResepID: "RJ-007", Kelas: "rawat_jalan", Bucket: "depo_rawat_jalan", PasienNama: "Budi",
			Items: []resepItemMasuk{{NamaObat: "Tanpa item_id", Qty: "1"}}},
		{SimrsResepID: "RJ-008", Kelas: "rawat_jalan", Bucket: "depo_rawat_jalan", PasienNama: "Budi",
			Items: []resepItemMasuk{{ItemID: uuid.New(), NamaObat: "Qty nol", Qty: "0"}}},
	}
	for i, k := range kasus {
		if _, err := rapikanResepMasuk(k); err == nil {
			t.Errorf("kasus %d: harusnya ditolak", i)
		}
	}
}
