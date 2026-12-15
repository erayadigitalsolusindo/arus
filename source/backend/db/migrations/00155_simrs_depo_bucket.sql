-- +goose Up
-- Modul pharmext (paket SIMRS), lanjutan Fase "outlet jadi outlet lagi": bucket stok ditambah 4 nilai
-- departemen RS (farmasi, depo_rawat_jalan, depo_rawat_inap, igd) di samping display/warehouse/returns yang
-- sudah ada. Tenant retail tidak terpengaruh: nilai baru hanya boleh dipakai lewat rute pharmext, yang sudah
-- menolak tenant tanpa baris simrs_tenant aktif (lihat internal/pharmext). Constraint CHECK ini sendiri bersifat
-- global per tabel (bukan per tenant) karena Postgres tidak punya CHECK per baris tenant; aman karena nilai
-- yang ditambah tidak pernah ditulis kecuali lewat kode pharmext.

ALTER TABLE stock_balances DROP CONSTRAINT IF EXISTS stock_balances_bucket_check;
ALTER TABLE stock_balances ADD CONSTRAINT stock_balances_bucket_check CHECK (bucket IN
    ('display', 'warehouse', 'returns', 'farmasi', 'depo_rawat_jalan', 'depo_rawat_inap', 'igd'));

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_bucket_check;
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_bucket_check CHECK (bucket IN
    ('display', 'warehouse', 'returns', 'farmasi', 'depo_rawat_jalan', 'depo_rawat_inap', 'igd'));

ALTER TABLE stock_transfers DROP CONSTRAINT IF EXISTS stock_transfers_from_bucket_check;
ALTER TABLE stock_transfers ADD CONSTRAINT stock_transfers_from_bucket_check CHECK (from_bucket IN
    ('display', 'warehouse', 'returns', 'farmasi', 'depo_rawat_jalan', 'depo_rawat_inap', 'igd'));

ALTER TABLE stock_transfers DROP CONSTRAINT IF EXISTS stock_transfers_to_bucket_check;
ALTER TABLE stock_transfers ADD CONSTRAINT stock_transfers_to_bucket_check CHECK (to_bucket IN
    ('display', 'warehouse', 'returns', 'farmasi', 'depo_rawat_jalan', 'depo_rawat_inap', 'igd'));

ALTER TABLE stock_counts DROP CONSTRAINT IF EXISTS stock_counts_bucket_check;
ALTER TABLE stock_counts ADD CONSTRAINT stock_counts_bucket_check CHECK (bucket IN
    ('display', 'warehouse', 'returns', 'farmasi', 'depo_rawat_jalan', 'depo_rawat_inap', 'igd'));

-- +goose Down
-- Hanya bisa turun bila tidak ada baris yang masih memakai 4 bucket departemen (uninstall runbook fase 5:
-- pindahkan saldo ke warehouse lebih dulu via stock_transfers). Goose akan gagal dengan error constraint
-- violation bila masih ada sisa, itu sengaja: mencegah data senyap hilang validasinya.

ALTER TABLE stock_counts DROP CONSTRAINT IF EXISTS stock_counts_bucket_check;
ALTER TABLE stock_counts ADD CONSTRAINT stock_counts_bucket_check CHECK (bucket IN ('display', 'warehouse', 'returns'));

ALTER TABLE stock_transfers DROP CONSTRAINT IF EXISTS stock_transfers_to_bucket_check;
ALTER TABLE stock_transfers ADD CONSTRAINT stock_transfers_to_bucket_check CHECK (to_bucket IN ('display', 'warehouse', 'returns'));

ALTER TABLE stock_transfers DROP CONSTRAINT IF EXISTS stock_transfers_from_bucket_check;
ALTER TABLE stock_transfers ADD CONSTRAINT stock_transfers_from_bucket_check CHECK (from_bucket IN ('display', 'warehouse', 'returns'));

ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_bucket_check;
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_bucket_check CHECK (bucket IN ('display', 'warehouse', 'returns'));

ALTER TABLE stock_balances DROP CONSTRAINT IF EXISTS stock_balances_bucket_check;
ALTER TABLE stock_balances ADD CONSTRAINT stock_balances_bucket_check CHECK (bucket IN ('display', 'warehouse', 'returns'));
