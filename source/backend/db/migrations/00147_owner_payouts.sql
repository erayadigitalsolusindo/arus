-- +goose Up

-- Setoran ke pemilik barang titipan: uang keluar dari toko (lewat metode bayar biasa) yang melunasi hutang konsinyasi.
-- Saldo hutang pemilik = Σ bagian pemilik nota completed − bagian pemilik retur − Σ setoran (dihitung, bukan disimpan).
CREATE TABLE owner_payout_counters (
    tenant_id uuid   PRIMARY KEY REFERENCES tenants (id) ON DELETE RESTRICT,
    last_no   bigint NOT NULL DEFAULT 0
);

CREATE TABLE owner_payouts (
    seq             bigint GENERATED ALWAYS AS IDENTITY,
    id              uuid          PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       uuid          NOT NULL,
    outlet_id       uuid          NOT NULL,
    owner_id        uuid          NOT NULL,
    doc_no          text          NOT NULL CHECK (char_length(doc_no) BETWEEN 1 AND 64),
    idempotency_key text          NOT NULL CHECK (char_length(idempotency_key) BETWEEN 8 AND 100),
    request_hash    text          NOT NULL,
    pay_date        date          NOT NULL,
    amount          numeric(18,2) NOT NULL CHECK (amount > 0),
    method_id       uuid          NOT NULL,
    method_name     text          NOT NULL,
    ref_no          text          NOT NULL DEFAULT '' CHECK (char_length(ref_no) <= 100),
    note            text          NOT NULL DEFAULT '' CHECK (char_length(note) <= 200),
    created_by      uuid,
    created_at      timestamptz   NOT NULL DEFAULT now(),
    CONSTRAINT owner_payouts_doc_no_key UNIQUE (tenant_id, doc_no),
    CONSTRAINT owner_payouts_idem_key UNIQUE (tenant_id, idempotency_key),
    CONSTRAINT owner_payouts_outlet_fk FOREIGN KEY (tenant_id, outlet_id) REFERENCES outlets (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT owner_payouts_owner_fk  FOREIGN KEY (tenant_id, owner_id)  REFERENCES item_owners (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT owner_payouts_method_fk FOREIGN KEY (tenant_id, method_id) REFERENCES payment_methods (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT owner_payouts_creator_fk FOREIGN KEY (tenant_id, created_by) REFERENCES users (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX owner_payouts_owner_idx ON owner_payouts (tenant_id, owner_id, seq DESC);
CREATE INDEX owner_payouts_outlet_time_idx ON owner_payouts (tenant_id, outlet_id, created_at);

-- Laporan/saldo per pemilik membaca baris nota titipan lewat owner_id (kebanyakan baris nota milik toko: indeks parsial kecil).
CREATE INDEX sale_lines_owner_idx ON sale_lines (tenant_id, owner_id) WHERE owner_id IS NOT NULL;

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['owner_payout_counters', 'owner_payouts'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id())', t);
        EXECUTE format('REVOKE TRUNCATE ON %I FROM aciraba_app', t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP INDEX sale_lines_owner_idx;
DROP TABLE owner_payouts;
DROP TABLE owner_payout_counters;
