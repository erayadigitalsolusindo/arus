-- +goose Up

-- Biaya layanan boleh juga untuk pesanan bawa pulang, diatur per outlet (FR-RES-09, keputusan pengguna 2026-12-25).
-- Persen dan status kena pajaknya sama dengan makan di tempat. Bawaan false = makan di tempat saja, seperti sebelumnya.
ALTER TABLE outlets ADD COLUMN service_takeaway boolean NOT NULL DEFAULT false;

-- +goose Down

-- Data hilang permanen: pilihan tiap outlet. Nota lama tidak berubah karena menyimpan tarifnya sendiri.
ALTER TABLE outlets DROP COLUMN service_takeaway;
