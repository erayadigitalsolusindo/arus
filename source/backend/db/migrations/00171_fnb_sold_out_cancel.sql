-- +goose Up

-- Menu habis per outlet (ROADMAP 11.7, FR-RES-07). Ada baris = habis; dibuka lagi = barisnya dihapus. Tidak menyentuh stok.
CREATE TABLE fnb_sold_out (
    tenant_id  uuid        NOT NULL,
    outlet_id  uuid        NOT NULL,
    item_id    uuid        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, outlet_id, item_id),
    CONSTRAINT fnb_sold_out_outlet_fk FOREIGN KEY (tenant_id, outlet_id) REFERENCES outlets (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT fnb_sold_out_item_fk   FOREIGN KEY (tenant_id, item_id)   REFERENCES items (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX fnb_sold_out_item_idx ON fnb_sold_out (tenant_id, item_id);

-- Batal item (FR-RES-08). fnb_order_lines hanya-tambah, jadi pembatalan dicatat terpisah; satu baris pesanan boleh dibatalkan
-- sebagian beberapa kali. Yang berlaku = fnb_order_lines.qty - jumlah qty di sini (dijaga service saat pesanan terkunci).
CREATE TABLE fnb_order_line_cancels (
    id              uuid          PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       uuid          NOT NULL,
    line_id         uuid          NOT NULL,
    qty             numeric(18,3) NOT NULL CHECK (qty > 0),
    reason          text          NOT NULL,
    idempotency_key text          NOT NULL,
    request_hash    text          NOT NULL,
    cancelled_by    uuid,
    approved_by     uuid          NOT NULL,
    created_at      timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT fnb_order_line_cancels_tenant_uq UNIQUE (tenant_id, id),
    CONSTRAINT fnb_order_line_cancels_idem_uq   UNIQUE (tenant_id, idempotency_key),
    CONSTRAINT fnb_order_line_cancels_line_fk     FOREIGN KEY (tenant_id, line_id)      REFERENCES fnb_order_lines (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT fnb_order_line_cancels_user_fk     FOREIGN KEY (tenant_id, cancelled_by) REFERENCES users (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT fnb_order_line_cancels_approver_fk FOREIGN KEY (tenant_id, approved_by)  REFERENCES users (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX fnb_order_line_cancels_line_idx ON fnb_order_line_cancels (tenant_id, line_id);

ALTER TABLE fnb_sold_out           ENABLE ROW LEVEL SECURITY;
ALTER TABLE fnb_order_line_cancels ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON fnb_sold_out           USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON fnb_order_line_cancels USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
GRANT SELECT, INSERT, DELETE ON fnb_sold_out TO aciraba_app;
GRANT SELECT, INSERT ON fnb_order_line_cancels TO aciraba_app;
REVOKE UPDATE, TRUNCATE ON fnb_sold_out FROM aciraba_app;
REVOKE UPDATE, DELETE, TRUNCATE ON fnb_order_line_cancels FROM aciraba_app; -- pembatalan tidak bisa diubah atau dihapus

-- +goose Down

-- Data hilang permanen: penanda menu habis dan catatan batal item. Item yang sudah dibatalkan di pesanan yang masih terbuka
-- ikut tertagih lagi, jadi selesaikan pesanan terbuka sebelum menjalankan Down.
DROP TABLE fnb_order_line_cancels;
DROP TABLE fnb_sold_out;
