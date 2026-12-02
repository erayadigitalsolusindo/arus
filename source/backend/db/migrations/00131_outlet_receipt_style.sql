-- +goose Up

-- Desain struk per outlet: tata letak/ukuran (JSON, divalidasi service) + logo 1-bit ("LEBARxTINGGI:base64 bit").
-- Kosong = struk bawaan tanpa logo, jadi outlet lama tidak berubah.
ALTER TABLE outlets
    ADD COLUMN receipt_style jsonb NOT NULL DEFAULT '{}',
    ADD COLUMN receipt_logo  text  NOT NULL DEFAULT '',
    ADD CONSTRAINT outlets_receipt_logo_len CHECK (char_length(receipt_logo) <= 60000);

-- +goose Down

ALTER TABLE outlets
    DROP CONSTRAINT outlets_receipt_logo_len,
    DROP COLUMN receipt_logo,
    DROP COLUMN receipt_style;
