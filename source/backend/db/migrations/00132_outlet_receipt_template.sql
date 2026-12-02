-- +goose Up

-- Template struk bertag per outlet (diedit lewat kode di Desain struk). Kosong = pakai desain blok bawaan.
-- Penafsirnya ada di klien (web/mobile); server hanya menyimpan dan membatasi ukuran.
ALTER TABLE outlets
    ADD COLUMN receipt_template text NOT NULL DEFAULT '',
    ADD CONSTRAINT outlets_receipt_template_len CHECK (char_length(receipt_template) <= 4000);

-- +goose Down

ALTER TABLE outlets
    DROP CONSTRAINT outlets_receipt_template_len,
    DROP COLUMN receipt_template;
