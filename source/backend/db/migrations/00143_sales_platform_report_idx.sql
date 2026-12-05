-- +goose NO TRANSACTION
-- +goose Up
-- Indeks covering untuk laporan penjualan platform (lintas tenant per rentang waktu): index-only scan, tanpa baca heap.
-- CONCURRENTLY agar tabel sales (jutaan baris) tidak terkunci saat dibuat.
CREATE INDEX CONCURRENTLY IF NOT EXISTS sales_platform_report_idx ON sales (created_at) INCLUDE (tenant_id, total) WHERE status = 'completed';

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS sales_platform_report_idx;
