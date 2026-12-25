-- +goose Up

-- Pesanan terbuka Mode Restoran (ROADMAP 11.4, FR-RES-02/06). Bukan nota: tidak menyentuh stok, shift, atau laporan.
-- Saat dibayar, nota dibuat dari baris pesanan dalam transaksi yang sama dan ditautkan lewat sale_id.
CREATE TABLE fnb_order_counters (
    tenant_id uuid NOT NULL,
    outlet_id uuid NOT NULL,
    day       date NOT NULL, -- hari lokal outlet
    last_no   int  NOT NULL,
    PRIMARY KEY (tenant_id, outlet_id, day),
    CONSTRAINT fnb_order_counters_outlet_fk FOREIGN KEY (tenant_id, outlet_id) REFERENCES outlets (tenant_id, id) ON DELETE RESTRICT
);

CREATE TABLE fnb_orders (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid        NOT NULL,
    outlet_id     uuid        NOT NULL,
    day           date        NOT NULL,
    queue_no      int         NOT NULL,
    service_type  text        NOT NULL CONSTRAINT fnb_orders_service_type_chk CHECK (service_type IN ('dine_in', 'takeaway')),
    label         text        NOT NULL DEFAULT '' CHECK (char_length(label) <= 60),
    status        text        NOT NULL DEFAULT 'open' CONSTRAINT fnb_orders_status_chk CHECK (status IN ('open', 'paid', 'cancelled')),
    sale_id       uuid,       -- nota yang berlaku; mengikuti revisi saat nota diedit
    cancel_reason text,
    created_at    timestamptz NOT NULL DEFAULT now(),
    closed_at     timestamptz,
    CONSTRAINT fnb_orders_tenant_uq UNIQUE (tenant_id, id),
    CONSTRAINT fnb_orders_queue_uq  UNIQUE (tenant_id, outlet_id, day, queue_no),
    CONSTRAINT fnb_orders_closed_chk CHECK ((status = 'open') = (closed_at IS NULL) AND (status = 'paid') = (sale_id IS NOT NULL)
        AND (status = 'cancelled') = (cancel_reason IS NOT NULL)),
    CONSTRAINT fnb_orders_outlet_fk FOREIGN KEY (tenant_id, outlet_id) REFERENCES outlets (tenant_id, id) ON DELETE RESTRICT,
    -- Nota hanya terhapus lewat alat pembersihan (Zona berbahaya, hapus outlet/tenant); pesanan lunasnya ikut terhapus.
    CONSTRAINT fnb_orders_sale_fk   FOREIGN KEY (tenant_id, sale_id)   REFERENCES sales   (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX fnb_orders_open_idx ON fnb_orders (tenant_id, outlet_id, created_at) WHERE status = 'open';
CREATE INDEX fnb_orders_sale_idx ON fnb_orders (tenant_id, sale_id) WHERE sale_id IS NOT NULL;

-- Satu kiriman item (kiriman ke-1 = saat pesanan dibuat). Menyimpan kunci idempotensi dan siapa yang menambah.
CREATE TABLE fnb_order_batches (
    tenant_id       uuid        NOT NULL,
    order_id        uuid        NOT NULL,
    batch_no        int         NOT NULL,
    idempotency_key text        NOT NULL,
    request_hash    text        NOT NULL,
    created_by      uuid,
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, order_id, batch_no),
    CONSTRAINT fnb_order_batches_idem_uq  UNIQUE (tenant_id, idempotency_key),
    CONSTRAINT fnb_order_batches_order_fk FOREIGN KEY (tenant_id, order_id)   REFERENCES fnb_orders (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT fnb_order_batches_user_fk  FOREIGN KEY (tenant_id, created_by) REFERENCES users (tenant_id, id) ON DELETE RESTRICT
);

CREATE TABLE fnb_order_lines (
    id        uuid          PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid          NOT NULL,
    order_id  uuid          NOT NULL,
    batch_no  int           NOT NULL,
    position  int           NOT NULL, -- urutan di dalam kiriman
    item_id   uuid          NOT NULL,
    unit_id   uuid          NOT NULL,
    qty       numeric(18,3) NOT NULL CHECK (qty > 0),
    note      text          NOT NULL DEFAULT '',
    -- Salinan pilihan menu (bentuk sama dengan sale_lines.options): pilihan yang habis sesudah dipesan tetap bisa dibayar.
    options   jsonb         NOT NULL DEFAULT '[]' CONSTRAINT fnb_order_lines_options_chk CHECK (jsonb_typeof(options) = 'array'),
    CONSTRAINT fnb_order_lines_tenant_uq   UNIQUE (tenant_id, id),
    CONSTRAINT fnb_order_lines_position_uq UNIQUE (tenant_id, order_id, batch_no, position),
    CONSTRAINT fnb_order_lines_batch_fk FOREIGN KEY (tenant_id, order_id, batch_no) REFERENCES fnb_order_batches (tenant_id, order_id, batch_no) ON DELETE CASCADE,
    CONSTRAINT fnb_order_lines_item_fk  FOREIGN KEY (tenant_id, item_id) REFERENCES items (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT fnb_order_lines_unit_fk  FOREIGN KEY (tenant_id, unit_id) REFERENCES units (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX fnb_order_lines_item_idx ON fnb_order_lines (tenant_id, item_id);

ALTER TABLE fnb_order_counters ENABLE ROW LEVEL SECURITY;
ALTER TABLE fnb_orders         ENABLE ROW LEVEL SECURITY;
ALTER TABLE fnb_order_batches  ENABLE ROW LEVEL SECURITY;
ALTER TABLE fnb_order_lines    ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON fnb_order_counters USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON fnb_orders         USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON fnb_order_batches  USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON fnb_order_lines    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
GRANT SELECT, INSERT, UPDATE ON fnb_order_counters, fnb_orders TO aciraba_app;
GRANT SELECT, INSERT ON fnb_order_batches, fnb_order_lines TO aciraba_app;
-- Pesanan tidak dihapus dan kirimannya hanya bertambah (default privileges memberi semua hak, jadi dicabut di sini).
REVOKE DELETE, TRUNCATE ON fnb_order_counters, fnb_orders, fnb_order_batches, fnb_order_lines FROM aciraba_app;
REVOKE UPDATE ON fnb_order_batches, fnb_order_lines FROM aciraba_app;

-- +goose Down

-- Data hilang permanen: semua pesanan (nota yang sudah dibuat darinya tetap ada).
DROP TABLE fnb_order_lines;
DROP TABLE fnb_order_batches;
DROP TABLE fnb_orders;
DROP TABLE fnb_order_counters;
