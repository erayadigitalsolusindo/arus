-- +goose Up

-- Kotak masuk notifikasi dari Platform Admin per pengguna (ikon lonceng di ARUS Mobile): yang terlewat tetap bisa dibaca.
-- Satu baris per pengguna penerima; tenant & pengguna dari sesi saat dibaca.
CREATE TABLE push_inbox (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id    uuid        NOT NULL,
    severity   text        NOT NULL CHECK (severity IN ('alert', 'warning', 'info')),
    title      text        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 80),
    body       text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 500),
    created_at timestamptz NOT NULL DEFAULT now(),
    read_at    timestamptz,
    CONSTRAINT push_inbox_user_fk FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX push_inbox_user_idx ON push_inbox (tenant_id, user_id, created_at DESC);
CREATE INDEX push_inbox_unread_idx ON push_inbox (tenant_id, user_id) WHERE read_at IS NULL;

ALTER TABLE push_inbox ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON push_inbox USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());

-- Mengisi kotak masuk untuk pengguna yang punya token push, dengan penyaring & cakupan yang sama seperti platform_push_targets.
-- +goose StatementBegin
CREATE FUNCTION platform_push_inbox_add(p_admin uuid, p_tenants uuid[], p_users uuid[], p_severity text, p_title text, p_body text)
RETURNS int
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE v_scope uuid[]; v_n int;
BEGIN
    PERFORM platform_assert_admin(p_admin);
    SELECT a.tenant_scope INTO v_scope FROM platform_admins a WHERE a.id = p_admin;
    INSERT INTO push_inbox (tenant_id, user_id, severity, title, body)
    SELECT DISTINCT p.tenant_id, p.user_id, p_severity, p_title, p_body FROM push_tokens p
     WHERE (v_scope IS NULL OR p.tenant_id = ANY (v_scope))
       AND (coalesce(cardinality(p_tenants), 0) = 0 OR p.tenant_id = ANY (p_tenants))
       AND (coalesce(cardinality(p_users), 0) = 0 OR p.user_id = ANY (p_users));
    GET DIAGNOSTICS v_n = ROW_COUNT;
    RETURN v_n;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION platform_push_inbox_add(uuid, uuid[], uuid[], text, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION platform_push_inbox_add(uuid, uuid[], uuid[], text, text, text) TO aciraba_app;

-- +goose Down
DROP FUNCTION platform_push_inbox_add(uuid, uuid[], uuid[], text, text, text);
DROP TABLE push_inbox;
