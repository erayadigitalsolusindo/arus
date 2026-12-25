-- +goose Up
-- Terpisah dari 00172: VALIDATE memindai tabel dengan kunci ringan, jadi kasir tetap bisa menyimpan nota.
ALTER TABLE sales VALIDATE CONSTRAINT sales_total_chk;
ALTER TABLE sales VALIDATE CONSTRAINT sales_service_chk;
ALTER TABLE sales_returns VALIDATE CONSTRAINT sales_returns_total_chk;
ALTER TABLE sales_returns VALIDATE CONSTRAINT sales_returns_service_chk;
ALTER TABLE sales_return_lines VALIDATE CONSTRAINT sales_return_lines_service_chk;

-- +goose Down
-- Constraint-nya dibuang di Down 00172; "belum divalidasi" tidak perlu dikembalikan.
SELECT 1;
