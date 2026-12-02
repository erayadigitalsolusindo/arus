-- +goose Up

-- Penerima notifikasi push dari Platform Admin: token FCM lintas tenant, dibatasi cakupan tenant admin. Kosong/NULL = semua
-- (dalam cakupan). p_users menyaring ke pengguna tertentu. Dibatasi 5000 token per pengiriman.
-- +goose StatementBegin
CREATE FUNCTION platform_push_targets(p_admin uuid, p_tenants uuid[], p_users uuid[])
RETURNS TABLE (tenant_id uuid, token text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE v_scope uuid[];
BEGIN
    PERFORM platform_assert_admin(p_admin);
    SELECT a.tenant_scope INTO v_scope FROM platform_admins a WHERE a.id = p_admin;
    RETURN QUERY
    SELECT p.tenant_id, p.token FROM push_tokens p
     WHERE (v_scope IS NULL OR p.tenant_id = ANY (v_scope))
       AND (coalesce(cardinality(p_tenants), 0) = 0 OR p.tenant_id = ANY (p_tenants))
       AND (coalesce(cardinality(p_users), 0) = 0 OR p.user_id = ANY (p_users))
     LIMIT 5000;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION platform_push_targets(uuid, uuid[], uuid[]) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION platform_push_targets(uuid, uuid[], uuid[]) TO aciraba_app;

-- +goose Down
DROP FUNCTION platform_push_targets(uuid, uuid[], uuid[]);
