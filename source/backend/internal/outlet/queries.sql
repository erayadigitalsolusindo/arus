-- name: OutletList :many
SELECT id, code, name, tax_store_pct, tax_gov_pct, timezone, active, created_at, address, phone, receipt_header, receipt_footer, latitude, longitude, fnb_enabled, fnb_service, service_pct, service_taxable, service_takeaway, fnb_dp_policy
FROM outlets WHERE tenant_id = $1 ORDER BY created_at, code;

-- name: OutletGet :one
SELECT id, code, name, tax_store_pct, tax_gov_pct, timezone, active, created_at, address, phone, receipt_header, receipt_footer, latitude, longitude, fnb_enabled, fnb_service, service_pct, service_taxable, service_takeaway, fnb_dp_policy
FROM outlets WHERE tenant_id = $1 AND id = $2;

-- name: OutletCreate :one
INSERT INTO outlets (tenant_id, code, name, tax_store_pct, tax_gov_pct, timezone, address, phone, receipt_header, receipt_footer, latitude, longitude, fnb_enabled, fnb_service, service_pct, service_taxable, service_takeaway, fnb_dp_policy)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
RETURNING id, code, name, tax_store_pct, tax_gov_pct, timezone, active, created_at, address, phone, receipt_header, receipt_footer, latitude, longitude, fnb_enabled, fnb_service, service_pct, service_taxable, service_takeaway, fnb_dp_policy;

-- name: OutletUpdate :one
UPDATE outlets SET name = $3, tax_store_pct = $4, tax_gov_pct = $5, timezone = $6, active = $7,
    address = $8, phone = $9, receipt_header = $10, receipt_footer = $11, latitude = $12, longitude = $13,
    fnb_enabled = $14, fnb_service = $15, service_pct = $16, service_taxable = $17, service_takeaway = $18, fnb_dp_policy = $19
WHERE tenant_id = $1 AND id = $2
RETURNING id, code, name, tax_store_pct, tax_gov_pct, timezone, active, created_at, address, phone, receipt_header, receipt_footer, latitude, longitude, fnb_enabled, fnb_service, service_pct, service_taxable, service_takeaway, fnb_dp_policy;

-- name: OutletLockActive :many
-- Mengunci baris outlet aktif selama transaksi: dua penonaktifan bersamaan tidak bisa sama-sama menyisakan nol outlet.
SELECT id FROM outlets WHERE tenant_id = $1 AND active FOR UPDATE;

-- name: OutletAssignUser :exec
INSERT INTO user_outlets (tenant_id, user_id, outlet_id) VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: FnbTableList :many
SELECT id, name, area, active FROM fnb_tables WHERE tenant_id = $1 AND outlet_id = $2 ORDER BY area, name;

-- name: FnbTableInsert :one
INSERT INTO fnb_tables (tenant_id, outlet_id, name, area) VALUES ($1, $2, $3, $4) RETURNING id, name, area, active;

-- name: FnbTableForUpdate :one
SELECT id, name, area, active FROM fnb_tables WHERE tenant_id = $1 AND outlet_id = $2 AND id = $3 FOR UPDATE;

-- name: FnbTableUpdate :one
UPDATE fnb_tables SET name = $3, area = $4, active = $5 WHERE tenant_id = $1 AND id = $2 RETURNING id, name, area, active;

-- name: OutletHasOpenOrders :one
SELECT EXISTS (SELECT 1 FROM fnb_orders WHERE tenant_id = $1 AND outlet_id = $2 AND status = 'open');

-- name: OutletHasOpenDeposits :one
-- shortcut: menjumlah seluruh riwayat DP outlet; simpan saldo per reservasi bila riwayatnya sudah ratusan ribu baris.
SELECT EXISTS (SELECT 1 FROM fnb_deposit_movements WHERE tenant_id = $1 AND outlet_id = $2 GROUP BY reservation_id HAVING sum(amount) > 0);
