-- name: OutletList :many
SELECT id, code, name, tax_store_pct, tax_gov_pct, timezone, active, created_at, address, phone, receipt_header, receipt_footer, latitude, longitude, fnb_enabled, fnb_service
FROM outlets WHERE tenant_id = $1 ORDER BY created_at, code;

-- name: OutletGet :one
SELECT id, code, name, tax_store_pct, tax_gov_pct, timezone, active, created_at, address, phone, receipt_header, receipt_footer, latitude, longitude, fnb_enabled, fnb_service
FROM outlets WHERE tenant_id = $1 AND id = $2;

-- name: OutletCreate :one
INSERT INTO outlets (tenant_id, code, name, tax_store_pct, tax_gov_pct, timezone, address, phone, receipt_header, receipt_footer, latitude, longitude, fnb_enabled, fnb_service)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING id, code, name, tax_store_pct, tax_gov_pct, timezone, active, created_at, address, phone, receipt_header, receipt_footer, latitude, longitude, fnb_enabled, fnb_service;

-- name: OutletUpdate :one
UPDATE outlets SET name = $3, tax_store_pct = $4, tax_gov_pct = $5, timezone = $6, active = $7,
    address = $8, phone = $9, receipt_header = $10, receipt_footer = $11, latitude = $12, longitude = $13,
    fnb_enabled = $14, fnb_service = $15
WHERE tenant_id = $1 AND id = $2
RETURNING id, code, name, tax_store_pct, tax_gov_pct, timezone, active, created_at, address, phone, receipt_header, receipt_footer, latitude, longitude, fnb_enabled, fnb_service;

-- name: OutletLockActive :many
-- Mengunci baris outlet aktif selama transaksi: dua penonaktifan bersamaan tidak bisa sama-sama menyisakan nol outlet.
SELECT id FROM outlets WHERE tenant_id = $1 AND active FOR UPDATE;

-- name: OutletAssignUser :exec
INSERT INTO user_outlets (tenant_id, user_id, outlet_id) VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: OutletHasOpenOrders :one
SELECT EXISTS (SELECT 1 FROM fnb_orders WHERE tenant_id = $1 AND outlet_id = $2 AND status = 'open');
