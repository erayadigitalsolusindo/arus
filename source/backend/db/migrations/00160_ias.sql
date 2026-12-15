-- +goose Up

-- Kirim jurnal harian ke IAS (aplikasi akuntansi terpisah): koneksi per tenant, pemetaan akun, dan catatan jurnal terkirim.
CREATE TABLE ias_settings (
    tenant_id         uuid PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    key_id            text        NOT NULL CHECK (char_length(key_id) BETWEEN 1 AND 100),
    secret_enc        text        NOT NULL,
    active            boolean     NOT NULL DEFAULT true,
    start_date        date        NOT NULL,
    running_since     timestamptz,
    last_run_at       timestamptz,
    last_error_code   text,
    last_error_detail text,
    updated_at        timestamptz NOT NULL DEFAULT now()
);
COMMENT ON COLUMN ias_settings.start_date IS 'Transaksi sebelum tanggal ini tidak pernah dijurnal.';

-- key = peran akuntansi (mis. sales_revenue) atau method:<id metode bayar>.
CREATE TABLE ias_account_map (
    tenant_id    uuid NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    key          text NOT NULL CHECK (char_length(key) BETWEEN 1 AND 60),
    account_code text NOT NULL CHECK (char_length(account_code) BETWEEN 1 AND 40),
    PRIMARY KEY (tenant_id, key)
);

-- Satu jurnal per sumber-outlet-hari (seq 0) + jurnal selisih setelah yang sebelumnya diposting (seq 1, 2, ...).
CREATE TABLE ias_journals (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       uuid          NOT NULL,
    outlet_id       uuid          NOT NULL,
    source          text          NOT NULL,
    day             date          NOT NULL,
    seq             integer       NOT NULL CHECK (seq >= 0),
    ref             text          NOT NULL,
    status          text          NOT NULL CHECK (status IN ('draft', 'posted', 'removed')),
    reversal_status text CHECK (reversal_status IN ('draft', 'posted')),
    closed          boolean       NOT NULL DEFAULT false,
    number          text,
    memo            text          NOT NULL,
    total           numeric(18,2) NOT NULL,
    doc_count       integer       NOT NULL,
    lines           jsonb         NOT NULL,
    target_hash     text          NOT NULL,
    created_at      timestamptz   NOT NULL DEFAULT now(),
    updated_at      timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT ias_journals_key UNIQUE (tenant_id, outlet_id, source, day, seq),
    CONSTRAINT ias_journals_outlet_fk FOREIGN KEY (tenant_id, outlet_id) REFERENCES outlets (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX ias_journals_list_idx ON ias_journals (tenant_id, day DESC, id DESC);
COMMENT ON COLUMN ias_journals.lines IS 'Baris yang dikirim ARUS; dasar hitung selisih, jadi suntingan akuntan di IAS tidak dibalikkan.';
COMMENT ON COLUMN ias_journals.closed IS 'Jurnal sudah dibalik di IAS dan hari itu dikirim ulang: tidak dihitung lagi.';

ALTER TABLE ias_settings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ias_settings USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
ALTER TABLE ias_account_map ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ias_account_map USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
ALTER TABLE ias_journals ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ias_journals USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
GRANT SELECT, INSERT, UPDATE, DELETE ON ias_settings, ias_account_map, ias_journals TO aciraba_app;

-- Sasaran penjadwal lintas tenant: RLS menyembunyikan tenant lain dari role aplikasi, jadi hanya kolom ini yang dibuka.
-- +goose StatementBegin
CREATE FUNCTION ias_sync_targets()
RETURNS TABLE (tenant_id uuid, outlet_id uuid, timezone text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
    SELECT o.tenant_id, o.id, o.timezone
    FROM ias_settings s JOIN tenants t ON t.id = s.tenant_id JOIN outlets o ON o.tenant_id = s.tenant_id
    WHERE s.active AND t.active AND o.active
    ORDER BY o.tenant_id, o.code
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION ias_sync_targets() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ias_sync_targets() TO aciraba_app;

-- +goose Down
DROP FUNCTION ias_sync_targets();
DROP TABLE ias_journals, ias_account_map, ias_settings;
