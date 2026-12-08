-- +goose Up

-- Rincian tarif EraPay (bps) untuk ditampilkan terpisah di UI ("MDR 0.7% + EraPay 0.3%"), supaya tidak rancu
-- dengan fee_pct gabungan di payment_methods (yang tetap dipakai untuk perhitungan biaya transaksi).
ALTER TABLE erapay_methods
    ADD COLUMN mdr_bps      int NOT NULL DEFAULT 0 CHECK (mdr_bps >= 0),
    ADD COLUMN platform_bps int NOT NULL DEFAULT 0 CHECK (platform_bps >= 0);

-- +goose Down
ALTER TABLE erapay_methods
    DROP COLUMN mdr_bps,
    DROP COLUMN platform_bps;
