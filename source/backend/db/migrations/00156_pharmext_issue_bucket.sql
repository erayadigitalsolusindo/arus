-- +goose Up
-- Pengeluaran resmi (simrs_issues) sampai sekarang selalu mengambil dari bucket display (hardcode di
-- internal/pharmext). Supaya dispensing bisa menyasar bucket departemen RS (migrasi 00155), dokumennya harus
-- menyimpan bucket mana yang dipakai, supaya pembatalan (void) mengembalikan ke bucket yang sama persis.
ALTER TABLE simrs_issues ADD COLUMN bucket text NOT NULL DEFAULT 'display' CHECK (bucket IN
    ('display', 'warehouse', 'returns', 'farmasi', 'depo_rawat_jalan', 'depo_rawat_inap', 'igd'));

-- +goose Down
ALTER TABLE simrs_issues DROP COLUMN bucket;
