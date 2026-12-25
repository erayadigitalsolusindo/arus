-- +goose Up

-- Meja Mode Restoran (ROADMAP 11.5, FR-RES-01/02). Kosong/terisi TIDAK disimpan: diturunkan dari pesanan terbuka.
CREATE TABLE fnb_tables (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid        NOT NULL,
    outlet_id  uuid        NOT NULL,
    name       text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 30),
    area       text        NOT NULL DEFAULT '' CHECK (char_length(area) <= 40), -- teks bebas, boleh kosong
    active     boolean     NOT NULL DEFAULT true, -- false = diarsipkan
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT fnb_tables_tenant_uq UNIQUE (tenant_id, id),
    CONSTRAINT fnb_tables_outlet_uq UNIQUE (tenant_id, outlet_id, id), -- sasaran FK pesanan: meja pasti milik outlet yang sama
    CONSTRAINT fnb_tables_outlet_fk FOREIGN KEY (tenant_id, outlet_id) REFERENCES outlets (tenant_id, id) ON DELETE RESTRICT
);
CREATE UNIQUE INDEX fnb_tables_name_key ON fnb_tables (tenant_id, outlet_id, lower(name));
CREATE TRIGGER fnb_tables_set_updated_at BEFORE UPDATE ON fnb_tables FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE fnb_tables ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON fnb_tables USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
GRANT SELECT, INSERT, UPDATE ON fnb_tables TO aciraba_app;
REVOKE DELETE, TRUNCATE ON fnb_tables FROM aciraba_app; -- meja diarsipkan, tidak dihapus

-- Gabung meja: pesanan asal menjadi 'merged' dan menunjuk pesanan tujuan; kiriman dan barisnya TIDAK dipindah, jadi tetap
-- hanya-tambah dan id barisnya tetap. Isi pesanan = barisnya sendiri + baris semua pesanan yang digabung ke dalamnya.
ALTER TABLE fnb_orders
    ADD COLUMN table_id    uuid,
    ADD COLUMN merged_into uuid,
    ADD CONSTRAINT fnb_orders_table_fk  FOREIGN KEY (tenant_id, outlet_id, table_id) REFERENCES fnb_tables (tenant_id, outlet_id, id) ON DELETE RESTRICT,
    -- Pesanan lunas terhapus bersama notanya (alat pembersihan); bagian yang digabung ke dalamnya ikut.
    ADD CONSTRAINT fnb_orders_merged_fk FOREIGN KEY (tenant_id, merged_into) REFERENCES fnb_orders (tenant_id, id) ON DELETE CASCADE,
    ADD CONSTRAINT fnb_orders_table_chk  CHECK (table_id IS NULL OR service_type = 'dine_in'),
    ADD CONSTRAINT fnb_orders_merged_chk CHECK ((status = 'merged') = (merged_into IS NOT NULL) AND merged_into <> id),
    DROP CONSTRAINT fnb_orders_status_chk,
    ADD CONSTRAINT fnb_orders_status_chk CHECK (status IN ('open', 'paid', 'cancelled', 'merged'));
-- Satu meja = paling banyak satu pesanan terbuka.
CREATE UNIQUE INDEX fnb_orders_open_table_uq ON fnb_orders (tenant_id, table_id) WHERE status = 'open';
CREATE INDEX fnb_orders_table_idx  ON fnb_orders (tenant_id, outlet_id, table_id) WHERE table_id IS NOT NULL;
CREATE INDEX fnb_orders_merged_idx ON fnb_orders (tenant_id, merged_into) WHERE merged_into IS NOT NULL;

-- +goose Down

-- Data hilang permanen: daftar meja, meja tiap pesanan, dan tautan gabungan. Supaya tidak ada item yang luput atau ditagih
-- dua kali: bagian dari pesanan yang masih terbuka dibuka lagi, bagian dari pesanan yang sudah tertutup dicatat batal.
ALTER TABLE fnb_orders DROP CONSTRAINT fnb_orders_merged_chk;
WITH RECURSIVE parts AS (
    SELECT tenant_id, id, status AS root_status FROM fnb_orders WHERE merged_into IS NULL
    UNION ALL
    SELECT c.tenant_id, c.id, p.root_status FROM parts p JOIN fnb_orders c ON c.tenant_id = p.tenant_id AND c.merged_into = p.id
)
UPDATE fnb_orders o SET
    status        = CASE p.root_status WHEN 'open' THEN 'open' ELSE 'cancelled' END,
    closed_at     = CASE p.root_status WHEN 'open' THEN NULL ELSE o.closed_at END,
    cancel_reason = CASE p.root_status WHEN 'open' THEN NULL ELSE 'digabung ke pesanan lain' END,
    table_id      = NULL
FROM parts p WHERE p.tenant_id = o.tenant_id AND p.id = o.id AND o.status = 'merged';
ALTER TABLE fnb_orders
    DROP CONSTRAINT fnb_orders_status_chk,
    ADD CONSTRAINT fnb_orders_status_chk CHECK (status IN ('open', 'paid', 'cancelled')),
    DROP COLUMN merged_into,
    DROP COLUMN table_id;
DROP TABLE fnb_tables;
