-- +goose Up

-- Varian & tambahan menu (ROADMAP 11.3, FR-MD-05). Satu kelompok pilihan ("Level Pedas", "Topping") dipakai banyak
-- menu; hanya berlaku di outlet ber-Mode Restoran. Nota menyimpan SALINAN pilihan, jadi mengubah kelompok tidak
-- mengubah nota lama.
CREATE TABLE option_groups (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    name       text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    min_select int         NOT NULL DEFAULT 0,          -- 0 = opsional
    max_select int         NOT NULL DEFAULT 1,
    active     boolean     NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT option_groups_tenant_uq UNIQUE (tenant_id, id),
    CONSTRAINT option_groups_select_chk CHECK (min_select >= 0 AND max_select BETWEEN 1 AND 50 AND min_select <= max_select)
);
CREATE UNIQUE INDEX option_groups_tenant_name_key ON option_groups (tenant_id, lower(name));

CREATE TABLE option_choices (
    id        uuid          PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid          NOT NULL,
    group_id  uuid          NOT NULL,
    name      text          NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    price     numeric(18,2) NOT NULL DEFAULT 0 CHECK (price >= 0), -- ditambahkan ke harga satuan menu
    position  int           NOT NULL,
    active    boolean       NOT NULL DEFAULT true,                 -- false = sedang habis
    CONSTRAINT option_choices_tenant_uq UNIQUE (tenant_id, id),
    CONSTRAINT option_choices_group_fk FOREIGN KEY (tenant_id, group_id) REFERENCES option_groups (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX option_choices_list_idx ON option_choices (tenant_id, group_id, position);

CREATE TABLE item_option_groups (
    tenant_id uuid NOT NULL,
    item_id   uuid NOT NULL,
    group_id  uuid NOT NULL,
    PRIMARY KEY (tenant_id, item_id, group_id),
    CONSTRAINT item_option_groups_item_fk  FOREIGN KEY (tenant_id, item_id)  REFERENCES items (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT item_option_groups_group_fk FOREIGN KEY (tenant_id, group_id) REFERENCES option_groups (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX item_option_groups_group_idx ON item_option_groups (tenant_id, group_id);

ALTER TABLE option_groups      ENABLE ROW LEVEL SECURITY;
ALTER TABLE option_choices     ENABLE ROW LEVEL SECURITY;
ALTER TABLE item_option_groups ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON option_groups      USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON option_choices     USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON item_option_groups USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
GRANT SELECT, INSERT, UPDATE, DELETE ON option_groups, option_choices, item_option_groups TO aciraba_app;
CREATE TRIGGER option_groups_set_updated_at BEFORE UPDATE ON option_groups FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Salinan pilihan per baris nota: [{"group_id","group","id","name","price"}]; harganya sudah termasuk di unit_price.
ALTER TABLE sale_lines
    ADD COLUMN options jsonb NOT NULL DEFAULT '[]',
    ADD CONSTRAINT sale_lines_options_chk CHECK (jsonb_typeof(options) = 'array');

-- +goose Down

-- Data hilang permanen: kelompok pilihan dan rincian pilihan di nota (harga nota tetap benar).
ALTER TABLE sale_lines
    DROP CONSTRAINT sale_lines_options_chk,
    DROP COLUMN options;
DROP TABLE item_option_groups;
DROP TABLE option_choices;
DROP TABLE option_groups;
