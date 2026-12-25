-- +goose Up

-- Split bill (ROADMAP 11.9, FR-RES-10). Satu tagihan yang dibayar = satu nota, jadi satu pesanan bisa punya beberapa nota.
-- split = pembagian bagian pesanan yang BELUM dibayar: nama, tagihan gabungan, pembayar tiap baris, diskon, pajak (bentuknya di
-- internal/sales/split.go). NULL = belum pernah dibagi. fnb_orders.sale_id tetap ada: nota yang menutup pesanan.
ALTER TABLE fnb_orders ADD COLUMN split jsonb CONSTRAINT fnb_orders_split_chk CHECK (jsonb_typeof(split) = 'object');

-- Nama pembayar bebas, bukan member; boleh sama di beberapa pembayaran satu nota.
ALTER TABLE sale_payments ADD COLUMN payer text NOT NULL DEFAULT '' CONSTRAINT sale_payments_payer_chk CHECK (char_length(payer) <= 40);

-- Bagian baris pesanan yang sudah dibayar, per nama. Hanya berlaku selama notanya 'completed': nota yang dibatalkan otomatis
-- mengembalikan bagiannya ke sisa tagihan (selama pesanannya masih terbuka). Pesanan yang lunas dengan satu nota biasa tidak punya baris.
CREATE TABLE fnb_order_line_payments (
    id         uuid          PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid          NOT NULL,
    order_id   uuid          NOT NULL, -- pesanan yang dibayar (tujuan, bila barisnya dari pesanan yang digabung)
    line_id    uuid          NOT NULL,
    sale_id    uuid          NOT NULL,
    sale_position int        NOT NULL, -- sale_lines.position di nota itu
    payer      text          NOT NULL DEFAULT '' CHECK (char_length(payer) <= 40),
    payer_no   int           NOT NULL, -- urutan nama saat dibayar; sisa pembulatan ada di nama terakhir
    qty        numeric(18,3) NOT NULL CHECK (qty > 0),
    unit_price numeric(18,2) NOT NULL CHECK (unit_price >= 0), -- harga baris terkunci sejak sebagian dibayar
    amount     numeric(18,2) NOT NULL CHECK (amount >= 0),
    exact      numeric(24,8) NOT NULL CHECK (exact >= 0),      -- bagian sebelum dibulatkan, supaya bagian orang lain tidak bergeser
    CONSTRAINT fnb_order_line_payments_tenant_uq UNIQUE (tenant_id, id),
    CONSTRAINT fnb_order_line_payments_payer_uq  UNIQUE (tenant_id, sale_id, line_id, payer),
    CONSTRAINT fnb_order_line_payments_order_fk  FOREIGN KEY (tenant_id, order_id) REFERENCES fnb_orders (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT fnb_order_line_payments_line_fk   FOREIGN KEY (tenant_id, line_id)  REFERENCES fnb_order_lines (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT fnb_order_line_payments_sale_fk   FOREIGN KEY (tenant_id, sale_id)  REFERENCES sales (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX fnb_order_line_payments_order_idx ON fnb_order_line_payments (tenant_id, order_id);
CREATE INDEX fnb_order_line_payments_line_idx  ON fnb_order_line_payments (tenant_id, line_id);

ALTER TABLE fnb_order_line_payments ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON fnb_order_line_payments USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
GRANT SELECT, INSERT ON fnb_order_line_payments TO aciraba_app;
REVOKE UPDATE, DELETE, TRUNCATE ON fnb_order_line_payments FROM aciraba_app; -- bagian yang sudah dibayar tidak bisa diubah

-- +goose Down

-- Data hilang permanen: pembagian pesanan terbuka, nama pembayar, dan tautan bagian ke notanya (nota-notanya tetap ada).
-- Ditolak selama ada pesanan terbuka yang sudah dibayar sebagian: tanpa tabel ini bagian itu akan ditagih dua kali.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM fnb_order_line_payments p
                 JOIN fnb_orders o ON o.tenant_id = p.tenant_id AND o.id = p.order_id AND o.status = 'open'
                 JOIN sales s ON s.tenant_id = p.tenant_id AND s.id = p.sale_id AND s.status = 'completed') THEN
        RAISE EXCEPTION 'masih ada pesanan terbuka yang dibayar sebagian; selesaikan dulu sebelum Down 00174';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE fnb_order_line_payments;
ALTER TABLE sale_payments DROP COLUMN payer;
ALTER TABLE fnb_orders DROP COLUMN split;
