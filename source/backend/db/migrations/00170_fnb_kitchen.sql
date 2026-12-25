-- +goose Up

-- Layar dapur/bar (ROADMAP 11.6, FR-RES-03/04). Stasiun dibuat sendiri oleh pengguna per outlet.
CREATE TABLE fnb_stations (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid        NOT NULL,
    outlet_id  uuid        NOT NULL,
    name       text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 30),
    active     boolean     NOT NULL DEFAULT true, -- false = diarsipkan; kategorinya dianggap belum diarahkan
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT fnb_stations_tenant_uq UNIQUE (tenant_id, id),
    CONSTRAINT fnb_stations_outlet_uq UNIQUE (tenant_id, outlet_id, id), -- sasaran FK rute: stasiun pasti milik outlet yang sama
    CONSTRAINT fnb_stations_outlet_fk FOREIGN KEY (tenant_id, outlet_id) REFERENCES outlets (tenant_id, id) ON DELETE RESTRICT
);
CREATE UNIQUE INDEX fnb_stations_name_key ON fnb_stations (tenant_id, outlet_id, lower(name));
CREATE TRIGGER fnb_stations_set_updated_at BEFORE UPDATE ON fnb_stations FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Kategori barang → stasiun. Tanpa baris = belum diarahkan: menunya tampil di SEMUA stasiun supaya tidak ada yang luput.
CREATE TABLE fnb_station_categories (
    tenant_id   uuid NOT NULL,
    outlet_id   uuid NOT NULL,
    category_id uuid NOT NULL,
    station_id  uuid NOT NULL,
    PRIMARY KEY (tenant_id, outlet_id, category_id),
    CONSTRAINT fnb_station_categories_category_fk FOREIGN KEY (tenant_id, category_id) REFERENCES categories (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT fnb_station_categories_station_fk  FOREIGN KEY (tenant_id, outlet_id, station_id) REFERENCES fnb_stations (tenant_id, outlet_id, id) ON DELETE CASCADE
);
CREATE INDEX fnb_station_categories_category_idx ON fnb_station_categories (tenant_id, category_id);
CREATE INDEX fnb_station_categories_station_idx  ON fnb_station_categories (tenant_id, outlet_id, station_id);

-- Status dapur per baris pesanan, terpisah karena fnb_order_lines hanya-tambah. Tanpa baris = 'new'.
-- 'cancelled' = pesanannya dibatalkan DAN dapur sudah menyatakan tahu (pembatalannya sendiri dibaca dari pesanan/nota).
CREATE TABLE fnb_order_line_status (
    tenant_id  uuid        NOT NULL,
    line_id    uuid        NOT NULL,
    status     text        NOT NULL CONSTRAINT fnb_order_line_status_chk CHECK (status IN ('new', 'cooking', 'ready', 'served', 'cancelled')),
    started_at timestamptz,
    ready_at   timestamptz,
    served_at  timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now(),
    updated_by uuid,
    PRIMARY KEY (tenant_id, line_id),
    CONSTRAINT fnb_order_line_status_line_fk FOREIGN KEY (tenant_id, line_id)    REFERENCES fnb_order_lines (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT fnb_order_line_status_user_fk FOREIGN KEY (tenant_id, updated_by) REFERENCES users (tenant_id, id) ON DELETE RESTRICT
);

-- Layar dapur membaca pesanan yang baru ditutup (sudah dibayar pun tetap dimasak); yang terbuka memakai fnb_orders_open_idx.
CREATE INDEX fnb_orders_closed_idx ON fnb_orders (tenant_id, outlet_id, closed_at) WHERE closed_at IS NOT NULL;

ALTER TABLE fnb_stations           ENABLE ROW LEVEL SECURITY;
ALTER TABLE fnb_station_categories ENABLE ROW LEVEL SECURITY;
ALTER TABLE fnb_order_line_status  ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON fnb_stations           USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON fnb_station_categories USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON fnb_order_line_status  USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
GRANT SELECT, INSERT, UPDATE ON fnb_stations, fnb_order_line_status TO aciraba_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON fnb_station_categories TO aciraba_app;
REVOKE DELETE, TRUNCATE ON fnb_stations, fnb_order_line_status FROM aciraba_app; -- stasiun diarsipkan, status tidak dihapus

-- +goose Down

-- Data hilang permanen: stasiun, pembagian kategorinya, dan status dapur tiap item (pesanannya tetap ada).
DROP INDEX fnb_orders_closed_idx;
DROP TABLE fnb_order_line_status;
DROP TABLE fnb_station_categories;
DROP TABLE fnb_stations;
