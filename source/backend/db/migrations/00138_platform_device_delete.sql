-- +goose Up

-- Hapus baris perangkat yang tidak aktif lebih dari p_days hari. Perangkat dicabut tidak boleh dihapus (barisnya
-- menyimpan status cabut). Kosong bila tidak cocok / di luar cakupan admin.
-- +goose StatementBegin
CREATE FUNCTION platform_device_delete(p_admin uuid, p_id uuid, p_days int)
RETURNS TABLE (tenant_id uuid, tenant_name text, device_id text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE v_scope uuid[];
BEGIN
    PERFORM platform_assert_admin(p_admin);
    SELECT a.tenant_scope INTO v_scope FROM platform_admins a WHERE a.id = p_admin;
    RETURN QUERY
    WITH x AS (
        DELETE FROM app_devices d
         WHERE d.id = p_id AND d.revoked_at IS NULL
           AND d.last_seen < now() - make_interval(days => p_days)
           AND (v_scope IS NULL OR d.tenant_id = ANY (v_scope))
        RETURNING d.tenant_id, d.device_id)
    SELECT x.tenant_id, t.name, x.device_id FROM x JOIN tenants t ON t.id = x.tenant_id;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION platform_device_delete(uuid, uuid, int) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION platform_device_delete(uuid, uuid, int) TO aciraba_app;

-- +goose Down
DROP FUNCTION platform_device_delete(uuid, uuid, int);
