-- +goose Up

-- Filter lanjutan daftar perangkat (q = model/OS/IP/ID perangkat/nama tenant/nama pengguna; status; versi persis; terakhir aktif)
-- dan sebaran versi per tenant. Fungsi lama diganti (tanda tangan berubah).
DROP FUNCTION platform_devices(uuid, uuid, timestamptz, uuid, int);
DROP FUNCTION platform_device_versions(uuid);

-- +goose StatementBegin
CREATE FUNCTION platform_devices(p_admin uuid, p_tenant uuid, p_before_at timestamptz, p_before_id uuid, p_limit int,
                                 p_q text, p_status text, p_version text, p_seen text)
RETURNS TABLE (id uuid, tenant_id uuid, tenant_name text, user_id uuid, user_name text, device_id text, model text,
               os text, app_version text, app_build int, last_ip text, first_seen timestamptz, last_seen timestamptz,
               revoked_at timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE
    v_scope uuid[];
    v_q text := nullif(btrim(coalesce(p_q, '')), '');
BEGIN
    PERFORM platform_assert_admin(p_admin);
    SELECT a.tenant_scope INTO v_scope FROM platform_admins a WHERE a.id = p_admin;
    RETURN QUERY
    SELECT d.id, d.tenant_id, t.name, d.user_id, coalesce(u.name, '')::text, d.device_id, d.model, d.os,
           d.app_version, d.app_build, d.last_ip, d.first_seen, d.last_seen, d.revoked_at
      FROM (SELECT x.* FROM app_devices x
              JOIN tenants xt ON xt.id = x.tenant_id
              LEFT JOIN users xu ON xu.tenant_id = x.tenant_id AND xu.id = x.user_id
             WHERE (p_tenant IS NULL OR x.tenant_id = p_tenant)
               AND (v_scope IS NULL OR x.tenant_id = ANY (v_scope))
               AND (p_before_at IS NULL OR (x.last_seen, x.id) < (p_before_at, p_before_id))
               AND (coalesce(p_status, '') = '' OR (p_status = 'revoked') = (x.revoked_at IS NOT NULL))
               AND (p_version IS NULL OR x.app_version = p_version)
               AND (coalesce(p_seen, '') = ''
                    OR (p_seen = '7d' AND x.last_seen > now() - interval '7 days')
                    OR (p_seen = '30d' AND x.last_seen > now() - interval '30 days')
                    OR (p_seen = 'stale' AND x.last_seen <= now() - interval '30 days'))
               AND (v_q IS NULL OR x.model ILIKE '%' || v_q || '%' OR x.os ILIKE '%' || v_q || '%'
                    OR x.last_ip ILIKE v_q || '%' OR x.device_id ILIKE v_q || '%'
                    OR xt.name ILIKE '%' || v_q || '%' OR xu.name ILIKE '%' || v_q || '%')
             ORDER BY x.last_seen DESC, x.id DESC
             LIMIT LEAST(GREATEST(p_limit, 1), 100)) d
      JOIN tenants t ON t.id = d.tenant_id
      LEFT JOIN users u ON u.tenant_id = d.tenant_id AND u.id = d.user_id
     ORDER BY d.last_seen DESC, d.id DESC;
END
$$;

CREATE FUNCTION platform_device_versions(p_admin uuid, p_tenant uuid)
RETURNS TABLE (app_version text, devices bigint, tenants bigint, last_seen timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE v_scope uuid[];
BEGIN
    PERFORM platform_assert_admin(p_admin);
    SELECT a.tenant_scope INTO v_scope FROM platform_admins a WHERE a.id = p_admin;
    RETURN QUERY
    SELECT x.app_version, count(*), count(DISTINCT x.tenant_id), max(x.last_seen)
      FROM app_devices x
     WHERE x.last_seen > now() - interval '30 days' AND x.revoked_at IS NULL
       AND (p_tenant IS NULL OR x.tenant_id = p_tenant)
       AND (v_scope IS NULL OR x.tenant_id = ANY (v_scope))
     GROUP BY x.app_version
     ORDER BY max(x.last_seen) DESC;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION platform_devices(uuid, uuid, timestamptz, uuid, int, text, text, text, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION platform_device_versions(uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION platform_devices(uuid, uuid, timestamptz, uuid, int, text, text, text, text) TO aciraba_app;
GRANT EXECUTE ON FUNCTION platform_device_versions(uuid, uuid) TO aciraba_app;

-- +goose Down
DROP FUNCTION platform_device_versions(uuid, uuid);
DROP FUNCTION platform_devices(uuid, uuid, timestamptz, uuid, int, text, text, text, text);
-- Versi 00133 dipulihkan dengan menjalankan Down lalu Up 00133 (fungsi lama tidak disalin ulang di sini).
