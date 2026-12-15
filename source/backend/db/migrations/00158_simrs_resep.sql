-- +goose Up
-- Kotak masuk resep (modul pharmext, paket SIMRS): SIMRS mendorong (push) resep yang statusnya "terkirim" ke
-- ARUS; staf farmasi ARUS menyerahkan (memotong stok, reuse jalur ISSUE pharmext) atau menolak dari sini.
-- ARUS satu-satunya titik dispensing; SIMRS tidak lagi memotong stok sendiri untuk resep yang sudah terdorong.

CREATE TABLE simrs_resep (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id      uuid NOT NULL,
  outlet_id      uuid NOT NULL,
  simrs_resep_id text NOT NULL CHECK (char_length(simrs_resep_id) BETWEEN 1 AND 64),
  kelas          text NOT NULL CHECK (kelas IN ('rawat_inap', 'igd', 'rawat_jalan')),
  bucket         text NOT NULL CHECK (char_length(bucket) BETWEEN 1 AND 40),
  pasien_nama    text NOT NULL CHECK (char_length(pasien_nama) <= 200),
  dokter_nama    text NOT NULL DEFAULT '' CHECK (char_length(dokter_nama) <= 200),
  catatan        text NOT NULL DEFAULT '' CHECK (char_length(catatan) <= 500),
  status         text NOT NULL DEFAULT 'menunggu' CHECK (status IN ('menunggu', 'diserahkan', 'ditolak')),
  issue_id       uuid,
  diproses_oleh  uuid,
  diproses_pada  timestamptz,
  dibuat_pada    timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT simrs_resep_tenant_uq  UNIQUE (tenant_id, id),
  CONSTRAINT simrs_resep_source_uq UNIQUE (tenant_id, simrs_resep_id),
  CONSTRAINT simrs_resep_outlet_fk FOREIGN KEY (tenant_id, outlet_id) REFERENCES outlets (tenant_id, id) ON DELETE RESTRICT,
  CONSTRAINT simrs_resep_issue_fk  FOREIGN KEY (tenant_id, issue_id)  REFERENCES simrs_issues (tenant_id, id)
);
CREATE INDEX simrs_resep_queue_idx ON simrs_resep (tenant_id, outlet_id, status, dibuat_pada);

CREATE TABLE simrs_resep_item (
  tenant_id uuid NOT NULL,
  resep_id  uuid NOT NULL,
  item_id   uuid NOT NULL,
  nama_obat text NOT NULL CHECK (char_length(nama_obat) BETWEEN 1 AND 200),
  qty       numeric(18,3) NOT NULL CHECK (qty > 0),
  dosis     text NOT NULL DEFAULT '' CHECK (char_length(dosis) <= 200),
  PRIMARY KEY (tenant_id, resep_id, item_id),
  CONSTRAINT simrs_resep_item_resep_fk FOREIGN KEY (tenant_id, resep_id) REFERENCES simrs_resep (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT simrs_resep_item_item_fk  FOREIGN KEY (tenant_id, item_id)  REFERENCES items (tenant_id, id) ON DELETE RESTRICT
);

-- Isolasi tenant untuk tabel baru.
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['simrs_resep','simrs_resep_item'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('CREATE POLICY tenant_isolation ON %I USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id())', t);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO aciraba_app', t);
  END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE simrs_resep_item;
DROP TABLE simrs_resep;
