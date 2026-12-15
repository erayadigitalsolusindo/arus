-- +goose Up
-- Modul pharmext (paket SIMRS): lot/batch, pengeluaran stok ber-referensi (ISSUE), dan kunci idempotensi.
-- Semua tabel/kolom tambahan memakai awalan simrs_ dan hanya melayani tenant yang menyalakan modul (simrs_tenant).
-- Tenant retail tidak terpengaruh: rute modul menjawab 404 dan kolom baru boleh kosong.

-- Penanda modul aktif per tenant. Tanpa baris = 404, sama seperti perilaku ARUS hari ini.
CREATE TABLE simrs_tenant (
  tenant_id   uuid        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  kode        text        NOT NULL,
  aktif       boolean     NOT NULL DEFAULT true,
  diubah_pada timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, kode)
);

-- Lot stok per outlet. Satu item bisa punya banyak lot; FEFO memilih kedaluwarsa terdekat.
CREATE TABLE simrs_lots (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id   uuid NOT NULL,
  outlet_id   uuid NOT NULL,
  item_id     uuid NOT NULL,
  batch_no    text NOT NULL DEFAULT '' CHECK (char_length(batch_no) <= 60),
  expiry_date date,
  qty         numeric(18,3) NOT NULL DEFAULT 0 CHECK (qty >= 0),
  aktif       boolean NOT NULL DEFAULT true,
  created_at  timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT simrs_lots_outlet_fk FOREIGN KEY (tenant_id, outlet_id) REFERENCES outlets (tenant_id, id) ON DELETE RESTRICT,
  CONSTRAINT simrs_lots_item_fk   FOREIGN KEY (tenant_id, item_id)   REFERENCES items   (tenant_id, id) ON DELETE RESTRICT,
  UNIQUE (tenant_id, outlet_id, item_id, batch_no, expiry_date)
);
CREATE INDEX simrs_lots_fefo_idx ON simrs_lots (tenant_id, outlet_id, item_id, expiry_date NULLS LAST, created_at);

ALTER TABLE stock_movements ADD COLUMN simrs_lot_id uuid REFERENCES simrs_lots(id);

-- Pengeluaran resmi (F4): resep dan kebutuhan lain yang bukan penjualan kasir.
CREATE TABLE simrs_issues (
  id          uuid PRIMARY KEY,
  tenant_id   uuid NOT NULL,
  outlet_id   uuid NOT NULL,
  doc_no      text NOT NULL CHECK (char_length(doc_no) BETWEEN 1 AND 64),
  ref_type    text NOT NULL DEFAULT 'PRESCRIPTION' CHECK (char_length(ref_type) BETWEEN 1 AND 40),
  ref_no      text NOT NULL DEFAULT '' CHECK (char_length(ref_no) <= 100),
  note        text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
  status      text NOT NULL DEFAULT 'posted' CHECK (status IN ('posted', 'void')),
  created_by  uuid,
  created_at  timestamptz NOT NULL DEFAULT now(),
  voided_by   uuid,
  voided_at   timestamptz,
  CONSTRAINT simrs_issues_doc_uq    UNIQUE (tenant_id, doc_no),
  CONSTRAINT simrs_issues_id_uq     UNIQUE (tenant_id, id),
  CONSTRAINT simrs_issues_outlet_fk FOREIGN KEY (tenant_id, outlet_id) REFERENCES outlets (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX simrs_issues_ref_idx ON simrs_issues (tenant_id, ref_type, ref_no);

CREATE TABLE simrs_issue_lines (
  tenant_id   uuid NOT NULL,
  issue_id    uuid NOT NULL,
  item_id     uuid NOT NULL,
  qty         numeric(18,3) NOT NULL CHECK (qty > 0),
  lot_id      uuid NOT NULL REFERENCES simrs_lots(id),
  batch_no    text NOT NULL DEFAULT '',
  expiry_date date,
  PRIMARY KEY (tenant_id, issue_id, item_id, lot_id),
  CONSTRAINT simrs_issue_lines_issue_fk FOREIGN KEY (tenant_id, issue_id) REFERENCES simrs_issues (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT simrs_issue_lines_item_fk  FOREIGN KEY (tenant_id, item_id)  REFERENCES items (tenant_id, id) ON DELETE RESTRICT
);

-- Penomoran dokumen pengeluaran per outlet per hari.
CREATE TABLE simrs_issue_counters (
  tenant_id uuid NOT NULL,
  outlet_id uuid NOT NULL,
  day       date NOT NULL,
  last_no   integer NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, outlet_id, day),
  CONSTRAINT simrs_issue_counters_outlet_fk FOREIGN KEY (tenant_id, outlet_id) REFERENCES outlets (tenant_id, id) ON DELETE CASCADE
);

-- Kunci idempotensi: kunci + movement ditulis dalam satu transaksi, jadi kiriman ulang tidak memotong stok dua kali.
CREATE TABLE simrs_idempotency (
  tenant_id    uuid        NOT NULL,
  endpoint     text        NOT NULL,
  key          text        NOT NULL CHECK (char_length(key) BETWEEN 8 AND 100),
  request_hash text        NOT NULL,
  status_http  integer     NOT NULL,
  respons      jsonb,
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, endpoint, key)
);
CREATE INDEX simrs_idempotency_umur_idx ON simrs_idempotency (created_at);

-- Pengeluaran resmi menambah jenis referensi movement.
ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_ref_type_check;
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_ref_type_check CHECK (ref_type IN (
  'OPENING', 'SALE', 'SALE_VOID', 'SALE_RETURN', 'PURCHASE', 'PURCHASE_RETURN', 'PURCHASE_VOID', 'OPNAME',
  'TRANSFER_OUT', 'TRANSFER_IN', 'UNIT_CONVERSION', 'ADJUSTMENT', 'ISSUE', 'ISSUE_VOID'));

-- Isolasi tenant untuk tabel baru.
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['simrs_tenant','simrs_lots','simrs_issues','simrs_issue_lines','simrs_issue_counters','simrs_idempotency'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant_isolation ON %I USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id())', t);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO aciraba_app', t);
  END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE stock_movements DROP COLUMN IF EXISTS simrs_lot_id;
ALTER TABLE stock_movements DROP CONSTRAINT IF EXISTS stock_movements_ref_type_check;
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_ref_type_check CHECK (ref_type IN (
  'OPENING', 'SALE', 'SALE_VOID', 'SALE_RETURN', 'PURCHASE', 'PURCHASE_RETURN', 'PURCHASE_VOID', 'OPNAME',
  'TRANSFER_OUT', 'TRANSFER_IN', 'UNIT_CONVERSION', 'ADJUSTMENT'));
DROP TABLE simrs_idempotency;
DROP TABLE simrs_issue_counters;
DROP TABLE simrs_issue_lines;
DROP TABLE simrs_issues;
DROP TABLE simrs_lots;
DROP TABLE simrs_tenant;
