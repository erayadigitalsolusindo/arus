-- +goose Up

-- Satu kunci API IAS = satu perusahaan IAS. Tenant boleh punya beberapa perusahaan; tiap outlet diarahkan ke salah satunya,
-- dan pemetaan akun berlaku per perusahaan (bagan akunnya berbeda).
CREATE TABLE ias_companies (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    ias_company_id uuid,
    name           text        NOT NULL DEFAULT '',
    key_id         text CHECK (char_length(key_id) BETWEEN 1 AND 100),
    secret_enc     text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ias_companies_tenant_id_id_key UNIQUE (tenant_id, id),
    CONSTRAINT ias_companies_remote_key UNIQUE (tenant_id, ias_company_id),
    CONSTRAINT ias_companies_key_chk CHECK ((key_id IS NULL) = (secret_enc IS NULL))
);
COMMENT ON COLUMN ias_companies.ias_company_id IS 'Id perusahaan di IAS; NULL = koneksi lama yang identitasnya belum dibaca.';
COMMENT ON COLUMN ias_companies.key_id IS 'NULL = diputus; baris tetap ada karena jurnal lama dan pemetaannya merujuk ke sini.';

INSERT INTO ias_companies (tenant_id, key_id, secret_enc)
SELECT t.tenant_id, s.key_id, s.secret_enc
FROM (SELECT tenant_id FROM ias_settings UNION SELECT tenant_id FROM ias_account_map UNION SELECT tenant_id FROM ias_journals) t
LEFT JOIN ias_settings s ON s.tenant_id = t.tenant_id;

ALTER TABLE ias_settings DROP COLUMN key_id, DROP COLUMN secret_enc;

ALTER TABLE ias_account_map ADD COLUMN company_id uuid;
UPDATE ias_account_map m SET company_id = c.id FROM ias_companies c WHERE c.tenant_id = m.tenant_id;
ALTER TABLE ias_account_map ALTER COLUMN company_id SET NOT NULL, DROP CONSTRAINT ias_account_map_pkey,
    ADD PRIMARY KEY (tenant_id, company_id, key),
    ADD CONSTRAINT ias_account_map_company_fk FOREIGN KEY (tenant_id, company_id) REFERENCES ias_companies (tenant_id, id) ON DELETE CASCADE;

-- Riwayat arah outlet: hari yang sudah dijurnal tetap di perusahaan asalnya setelah outlet dipindah.
CREATE TABLE ias_outlet_companies (
    tenant_id  uuid NOT NULL,
    outlet_id  uuid NOT NULL,
    from_date  date NOT NULL,
    company_id uuid NOT NULL,
    PRIMARY KEY (tenant_id, outlet_id, from_date),
    CONSTRAINT ias_outlet_companies_outlet_fk FOREIGN KEY (tenant_id, outlet_id) REFERENCES outlets (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT ias_outlet_companies_company_fk FOREIGN KEY (tenant_id, company_id) REFERENCES ias_companies (tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE ias_companies ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ias_companies USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
ALTER TABLE ias_outlet_companies ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ias_outlet_companies USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
GRANT SELECT, INSERT, UPDATE, DELETE ON ias_companies, ias_outlet_companies TO aciraba_app;

-- Perusahaan tujuan satu outlet pada satu hari; outlet yang belum pernah diarahkan ikut perusahaan pertama.
-- +goose StatementBegin
CREATE FUNCTION ias_outlet_company(p_tenant uuid, p_outlet uuid, p_day date) RETURNS uuid
LANGUAGE sql STABLE SET search_path = public, pg_temp AS
$$
    SELECT coalesce(
        (SELECT o.company_id FROM ias_outlet_companies o WHERE o.tenant_id = p_tenant AND o.outlet_id = p_outlet AND o.from_date <= p_day
         ORDER BY o.from_date DESC LIMIT 1),
        (SELECT c.id FROM ias_companies c WHERE c.tenant_id = p_tenant ORDER BY c.created_at, c.id LIMIT 1))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION ias_outlet_company(uuid, uuid, date) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ias_outlet_company(uuid, uuid, date) TO aciraba_app;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ias_sync_targets()
RETURNS TABLE (tenant_id uuid, outlet_id uuid, timezone text, run_time text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
    SELECT o.tenant_id, o.id, o.timezone, to_char(s.run_time, 'HH24:MI')
    FROM ias_settings s JOIN tenants t ON t.id = s.tenant_id JOIN outlets o ON o.tenant_id = s.tenant_id
    WHERE s.active AND t.active AND o.active
      AND EXISTS (SELECT 1 FROM ias_companies c WHERE c.tenant_id = s.tenant_id AND c.key_id IS NOT NULL)
    ORDER BY o.tenant_id, o.code
$$;
-- +goose StatementEnd

-- Jurnal mutasi membaca penerimaan per hari dari kedua sisi.
CREATE INDEX stock_transfers_from_received_idx ON stock_transfers (tenant_id, from_outlet_id, received_at) WHERE status = 'received';
CREATE INDEX stock_transfers_to_received_idx ON stock_transfers (tenant_id, to_outlet_id, received_at) WHERE status = 'received';

-- +goose Down
DROP INDEX stock_transfers_to_received_idx, stock_transfers_from_received_idx;
-- Hanya perusahaan pertama yang dipertahankan: skema lama mengenal satu koneksi per tenant.
ALTER TABLE ias_settings ADD COLUMN key_id text CHECK (char_length(key_id) BETWEEN 1 AND 100), ADD COLUMN secret_enc text;
DELETE FROM ias_companies c WHERE c.id <> (SELECT f.id FROM ias_companies f WHERE f.tenant_id = c.tenant_id ORDER BY f.created_at, f.id LIMIT 1);
UPDATE ias_settings s SET key_id = c.key_id, secret_enc = c.secret_enc FROM ias_companies c WHERE c.tenant_id = s.tenant_id;
DELETE FROM ias_settings WHERE key_id IS NULL;
ALTER TABLE ias_settings ALTER COLUMN key_id SET NOT NULL, ALTER COLUMN secret_enc SET NOT NULL;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ias_sync_targets()
RETURNS TABLE (tenant_id uuid, outlet_id uuid, timezone text, run_time text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
    SELECT o.tenant_id, o.id, o.timezone, to_char(s.run_time, 'HH24:MI')
    FROM ias_settings s JOIN tenants t ON t.id = s.tenant_id JOIN outlets o ON o.tenant_id = s.tenant_id
    WHERE s.active AND t.active AND o.active
    ORDER BY o.tenant_id, o.code
$$;
-- +goose StatementEnd
DROP FUNCTION ias_outlet_company(uuid, uuid, date);
DROP TABLE ias_outlet_companies;
ALTER TABLE ias_account_map DROP CONSTRAINT ias_account_map_pkey, DROP COLUMN company_id, ADD PRIMARY KEY (tenant_id, key);
DROP TABLE ias_companies;
