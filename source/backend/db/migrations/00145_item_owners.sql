-- +goose Up

-- Pemilik barang titipan / konsinyasi. items.owner_id NULL = milik toko sendiri (perilaku lama, tanpa backfill).
-- Pemilik hanya master data (bukan akun login). commission_pct = bagian toko dari harga jual barang titipan.
CREATE TABLE item_owners (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      uuid         NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    name           text         NOT NULL CHECK (char_length(name) BETWEEN 1 AND 200),
    phone          text         NOT NULL DEFAULT '' CHECK (char_length(phone) <= 30),
    note           text         NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    commission_pct numeric(5,2) NOT NULL DEFAULT 0 CHECK (commission_pct BETWEEN 0 AND 100),
    active         boolean      NOT NULL DEFAULT true,
    created_at     timestamptz  NOT NULL DEFAULT now(),
    updated_at     timestamptz  NOT NULL DEFAULT now(),
    CONSTRAINT item_owners_tenant_id_id_key UNIQUE (tenant_id, id)
);
CREATE UNIQUE INDEX item_owners_tenant_name_key ON item_owners (tenant_id, lower(name));

ALTER TABLE item_owners ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON item_owners USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE TRIGGER item_owners_set_updated_at BEFORE UPDATE ON item_owners FOR EACH ROW EXECUTE FUNCTION set_updated_at();
REVOKE TRUNCATE ON item_owners FROM aciraba_app;

ALTER TABLE items ADD COLUMN owner_id uuid;
ALTER TABLE items ADD CONSTRAINT items_owner_fk FOREIGN KEY (tenant_id, owner_id) REFERENCES item_owners (tenant_id, id) ON DELETE RESTRICT NOT VALID;
CREATE INDEX items_owner_idx ON items (tenant_id, owner_id) WHERE owner_id IS NOT NULL;

-- Snapshot per baris nota: pemilik, komisi toko, bagian pemilik (hutang konsinyasi). Baris milik toko: owner_id NULL, keduanya 0.
-- Kolom baru default konstan + constraint NOT VALID lalu VALIDATE, agar tabel besar tidak terkunci lama.
ALTER TABLE sale_lines
    ADD COLUMN owner_id    uuid,
    ADD COLUMN commission  numeric(18,2) NOT NULL DEFAULT 0 CHECK (commission >= 0),
    ADD COLUMN owner_share numeric(18,2) NOT NULL DEFAULT 0 CHECK (owner_share >= 0);
ALTER TABLE sale_lines ADD CONSTRAINT sale_lines_owner_fk FOREIGN KEY (tenant_id, owner_id) REFERENCES item_owners (tenant_id, id) ON DELETE RESTRICT NOT VALID;
ALTER TABLE sale_lines ADD CONSTRAINT sale_lines_owner_chk CHECK (
    (owner_id IS NULL AND commission = 0 AND owner_share = 0) OR (owner_id IS NOT NULL AND commission + owner_share = line_total)) NOT VALID;
ALTER TABLE items VALIDATE CONSTRAINT items_owner_fk;
ALTER TABLE sale_lines VALIDATE CONSTRAINT sale_lines_owner_fk;
ALTER TABLE sale_lines VALIDATE CONSTRAINT sale_lines_owner_chk;

-- +goose Down
ALTER TABLE sale_lines DROP CONSTRAINT sale_lines_owner_chk, DROP CONSTRAINT sale_lines_owner_fk,
    DROP COLUMN owner_share, DROP COLUMN commission, DROP COLUMN owner_id;
DROP INDEX items_owner_idx;
ALTER TABLE items DROP CONSTRAINT items_owner_fk, DROP COLUMN owner_id;
DROP TABLE item_owners;
