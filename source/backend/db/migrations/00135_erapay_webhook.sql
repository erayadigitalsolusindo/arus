-- +goose Up

-- Webhook EraPay -> ARUS (status charge QRISGate berubah tanpa menunggu polling). Rahasia penandatanganan (`whsec_...`, dibuat
-- EraPay saat endpoint webhook dibuat dan hanya tampil sekali) disimpan terenkripsi per tenant di samping API key.
ALTER TABLE erapay_settings
    ADD COLUMN webhook_secret_enc text,
    ADD COLUMN webhook_hint       text;

-- Satu baris per event yang sudah diproses: pengiriman EraPay at-least-once, jadi event ganda harus tanpa efek.
CREATE TABLE erapay_webhook_events (
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    event_id    uuid        NOT NULL,
    received_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, event_id)
);
ALTER TABLE erapay_webhook_events ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON erapay_webhook_events USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());

-- +goose Down
DROP TABLE erapay_webhook_events;
ALTER TABLE erapay_settings DROP COLUMN webhook_hint, DROP COLUMN webhook_secret_enc;
