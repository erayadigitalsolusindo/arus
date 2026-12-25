-- +goose Up
-- Terpisah dari 00178: VALIDATE memindai tabel dengan kunci ringan, jadi kasir tetap bisa menyimpan nota.
ALTER TABLE sale_payments VALIDATE CONSTRAINT sale_payments_method_check;

-- +goose Down
-- Constraint-nya diganti di Down 00178; "belum divalidasi" tidak perlu dikembalikan.
SELECT 1;
