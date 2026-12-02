-- +goose Up

-- Token push (FCM) perangkat ARUS Mobile per pengguna + cabang. Didaftarkan otomatis oleh aplikasi setelah login / pindah cabang /
-- token berganti, dan dihapus saat logout. Tenant, pengguna, dan cabang diambil dari token sesi (bukan dari body).
CREATE TABLE push_tokens (
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    token      text        NOT NULL CHECK (char_length(token) BETWEEN 20 AND 4096),
    user_id    uuid        NOT NULL,
    outlet_id  uuid        NOT NULL,
    platform   text        NOT NULL DEFAULT 'android',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, token),
    CONSTRAINT push_tokens_user_fk FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX push_tokens_user_idx ON push_tokens (tenant_id, user_id, outlet_id);

ALTER TABLE push_tokens ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON push_tokens USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());

-- +goose Down
DROP TABLE push_tokens;
