-- +goose Up

-- Mode Restoran (F&B) per outlet, bawaan mati: outlet ritel tidak berubah. Pola layanan disimpan terpisah supaya
-- pilihan terakhir tidak hilang saat mode dimatikan.
ALTER TABLE outlets
    ADD COLUMN fnb_enabled boolean NOT NULL DEFAULT false,
    ADD COLUMN fnb_service text    NOT NULL DEFAULT 'pay_later',
    ADD CONSTRAINT outlets_fnb_service_chk CHECK (fnb_service IN ('pay_later', 'pay_first'));

-- +goose Down

ALTER TABLE outlets
    DROP CONSTRAINT outlets_fnb_service_chk,
    DROP COLUMN fnb_service,
    DROP COLUMN fnb_enabled;
