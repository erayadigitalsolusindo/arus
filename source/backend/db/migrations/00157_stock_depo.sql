-- +goose Up
-- Katalog depo per tenant (Fase 2 "outlet jadi outlet lagi"). Migrasi 00155 menambah 4 nilai bucket departemen
-- RS di CHECK constraint stock_balances/stock_movements/stock_transfers/stock_counts, tapi validitasnya cuma
-- dijaga oleh stock.validBuckets: variabel GLOBAL satu proses. Begitu pharmext.DaftarBucket() dipanggil, keempat
-- bucket itu sah untuk SEMUA tenant lewat rute stock/transfer, stock/opname, stock/opening — bukan cuma tenant
-- SIMRS. Tabel ini jadi sumber kebenaran per tenant: stock.BucketValidForTenant mengecek ke sini untuk bucket
-- selain display/warehouse/returns, jadi tenant retail (tanpa baris di sini) tidak pernah lolos.
CREATE TABLE stock_depo (
  tenant_id  uuid        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  code       text        NOT NULL CHECK (code IN ('farmasi', 'depo_rawat_jalan', 'depo_rawat_inap', 'igd')),
  name       text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
  aktif      boolean     NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, code)
);

ALTER TABLE stock_depo ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON stock_depo USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
GRANT SELECT, INSERT, UPDATE, DELETE ON stock_depo TO aciraba_app;

-- Seed depo bawaan tidak dilakukan di sini lewat trigger: diputuskan dipindah ke application layer
-- (internal/pharmext.SeedDepoDefault, dipanggil dalam satu transaksi bersama pengaktifan simrs_tenant lewat
-- cmd/pharmextaktif), supaya alurnya bisa di-go test dan direview seperti kode lain, bukan logika tersembunyi
-- di database. Backfill satu kali ini hanya untuk tenant yang modulnya sudah aktif sebelum migrasi ini ada.
INSERT INTO stock_depo (tenant_id, code, name)
SELECT st.tenant_id, c.code, c.name
FROM simrs_tenant st
CROSS JOIN (VALUES
  ('farmasi', 'Gudang Farmasi'),
  ('depo_rawat_jalan', 'Depo Rawat Jalan'),
  ('depo_rawat_inap', 'Depo Rawat Inap'),
  ('igd', 'Depo IGD')
) AS c(code, name)
WHERE st.kode = 'pharmext' AND st.aktif
ON CONFLICT (tenant_id, code) DO NOTHING;

-- +goose Down
DROP TABLE stock_depo;
