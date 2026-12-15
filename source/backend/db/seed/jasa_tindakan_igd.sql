-- Data awal JASA tindakan medis untuk SIMRS (IGD).
-- Barang berjenis 'service' tidak memakai stok; harga jual dipakai popup pilih barang di SIMRS.
-- Aman dijalankan berulang: SKU unik per tenant mencegah duplikat.
-- Pemakaian: psql -U aciraba -d aciraba -f db/seed/jasa_tindakan_igd.sql

\set tenant '226b8ee5-7df8-4d68-916f-3756b6563150'

-- Kategori JASA dan satuan Kali untuk tindakan medis.
INSERT INTO categories (tenant_id, id, name)
SELECT :'tenant'::uuid, gen_random_uuid(), 'JASA'
WHERE NOT EXISTS (SELECT 1 FROM categories WHERE tenant_id = :'tenant'::uuid AND lower(name) = 'jasa');

INSERT INTO units (tenant_id, id, name)
SELECT :'tenant'::uuid, gen_random_uuid(), 'Kali'
WHERE NOT EXISTS (SELECT 1 FROM units WHERE tenant_id = :'tenant'::uuid AND lower(name) = 'kali');

WITH t AS (SELECT :'tenant'::uuid AS tenant_id),
k AS (SELECT id FROM categories WHERE tenant_id = :'tenant'::uuid AND lower(name) = 'jasa'),
u AS (SELECT id FROM units WHERE tenant_id = :'tenant'::uuid AND lower(name) = 'kali')
INSERT INTO items (tenant_id, sku, name, unit_id, category_id, kind, sell_price, last_cost, avg_cost, allow_negative_stock, description)
SELECT t.tenant_id, d.sku, d.nama, u.id, k.id, 'service', d.harga, 0, 0, true, 'Jasa tindakan medis IGD'
FROM t, k, u,
(VALUES
  ('JASA-IGD-01', 'Pemasangan Infus',              75000),
  ('JASA-IGD-02', 'Injeksi Intravena',             35000),
  ('JASA-IGD-03', 'Nebulizer',                     60000),
  ('JASA-IGD-04', 'Elektrokardiografi (EKG)',      90000),
  ('JASA-IGD-05', 'Heacting (Jahit Luka)',        150000),
  ('JASA-IGD-06', 'Kateterisasi Urine',            85000),
  ('JASA-IGD-07', 'Bilas Lambung',                120000),
  ('JASA-IGD-08', 'Terapi Oksigen',                50000),
  ('JASA-IGD-09', 'Resusitasi Jantung Paru (RJP)',250000),
  ('JASA-IGD-10', 'Pemasangan NGT',                65000),
  ('JASA-IGD-11', 'Perawatan Luka / Balut',        30000),
  ('JASA-IGD-12', 'Gula Darah Sewaktu',            25000)
) AS d(sku, nama, harga)
WHERE NOT EXISTS (SELECT 1 FROM items i WHERE i.tenant_id = t.tenant_id AND lower(i.sku) = lower(d.sku));

-- Harga juga dipasang pada outlet utama agar terbaca dari semua cabang.
INSERT INTO item_outlet_prices (tenant_id, item_id, outlet_id, sell_price)
SELECT i.tenant_id, i.id, o.id, i.sell_price
FROM items i
JOIN outlets o ON o.tenant_id = i.tenant_id AND o.code = 'main'
WHERE i.tenant_id = :'tenant'::uuid AND i.sku LIKE 'JASA-IGD-%'
ON CONFLICT (item_id, outlet_id) DO NOTHING;
