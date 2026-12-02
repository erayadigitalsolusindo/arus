-- +goose Up

-- Inventaris perangkat ARUS Mobile per pengguna (keamanan + versi terpasang). Diisi saat login/refresh klien native
-- lewat fungsi app_device_touch; Platform Admin membaca/mencabut lewat fungsi platform_device_*.
-- ID perangkat = UUID acak buatan aplikasi (berubah bila dipasang ulang); bukan bukti identitas, hanya inventaris.
CREATE TABLE app_devices (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id     uuid        NOT NULL,
    device_id   text        NOT NULL,
    model       text        NOT NULL DEFAULT '',
    os          text        NOT NULL DEFAULT '',
    app_version text        NOT NULL DEFAULT '',
    app_build   int         NOT NULL DEFAULT 0,
    last_ip     text        NOT NULL DEFAULT '',
    first_seen  timestamptz NOT NULL DEFAULT now(),
    last_seen   timestamptz NOT NULL DEFAULT now(),
    revoked_at  timestamptz,
    CONSTRAINT app_devices_user_fk FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT app_devices_unique UNIQUE (tenant_id, user_id, device_id)
);
CREATE INDEX app_devices_seen_idx ON app_devices (last_seen DESC, id DESC);
CREATE INDEX app_devices_tenant_seen_idx ON app_devices (tenant_id, last_seen DESC, id DESC);

ALTER TABLE app_devices ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON app_devices USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
REVOKE ALL ON app_devices FROM PUBLIC;
REVOKE ALL ON app_devices FROM aciraba_app;

-- Dipanggil sebelum sesi terbit (belum ada konteks tenant), jadi definer. Mengembalikan true bila perangkat dicabut.
-- +goose StatementBegin
CREATE FUNCTION app_device_touch(p_tenant uuid, p_user uuid, p_device text, p_model text, p_os text,
                                 p_version text, p_build int, p_ip text)
RETURNS boolean
LANGUAGE sql SECURITY DEFINER SET search_path = public, pg_temp AS
$$
    INSERT INTO app_devices AS d (tenant_id, user_id, device_id, model, os, app_version, app_build, last_ip)
    VALUES (p_tenant, p_user, p_device, p_model, p_os, p_version, p_build, p_ip)
    ON CONFLICT (tenant_id, user_id, device_id) DO UPDATE
       SET model = EXCLUDED.model, os = EXCLUDED.os, app_version = EXCLUDED.app_version,
           app_build = EXCLUDED.app_build, last_ip = EXCLUDED.last_ip, last_seen = now()
    RETURNING d.revoked_at IS NOT NULL;
$$;

CREATE FUNCTION platform_devices(p_admin uuid, p_tenant uuid, p_before_at timestamptz, p_before_id uuid, p_limit int)
RETURNS TABLE (id uuid, tenant_id uuid, tenant_name text, user_id uuid, user_name text, device_id text, model text,
               os text, app_version text, app_build int, last_ip text, first_seen timestamptz, last_seen timestamptz,
               revoked_at timestamptz)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE v_scope uuid[];
BEGIN
    PERFORM platform_assert_admin(p_admin);
    SELECT a.tenant_scope INTO v_scope FROM platform_admins a WHERE a.id = p_admin;
    RETURN QUERY
    SELECT d.id, d.tenant_id, t.name, d.user_id, coalesce(u.name, '')::text, d.device_id, d.model, d.os,
           d.app_version, d.app_build, d.last_ip, d.first_seen, d.last_seen, d.revoked_at
      FROM (SELECT x.* FROM app_devices x
             WHERE (p_tenant IS NULL OR x.tenant_id = p_tenant)
               AND (v_scope IS NULL OR x.tenant_id = ANY (v_scope))
               AND (p_before_at IS NULL OR (x.last_seen, x.id) < (p_before_at, p_before_id))
             ORDER BY x.last_seen DESC, x.id DESC
             LIMIT LEAST(GREATEST(p_limit, 1), 100)) d
      JOIN tenants t ON t.id = d.tenant_id
      LEFT JOIN users u ON u.tenant_id = d.tenant_id AND u.id = d.user_id
     ORDER BY d.last_seen DESC, d.id DESC;
END
$$;

-- Sebaran versi: perangkat aktif 30 hari terakhir yang belum dicabut.
CREATE FUNCTION platform_device_versions(p_admin uuid)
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
       AND (v_scope IS NULL OR x.tenant_id = ANY (v_scope))
     GROUP BY x.app_version
     ORDER BY max(x.last_seen) DESC;
END
$$;

-- Mencabut/memulihkan perangkat; mengembalikan tenant_id untuk audit. Gagal bila di luar cakupan admin.
CREATE FUNCTION platform_device_revoke(p_admin uuid, p_id uuid, p_revoke boolean)
RETURNS TABLE (tenant_id uuid, tenant_name text, device_id text)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE v_scope uuid[];
BEGIN
    PERFORM platform_assert_admin(p_admin);
    SELECT a.tenant_scope INTO v_scope FROM platform_admins a WHERE a.id = p_admin;
    RETURN QUERY
    WITH u AS (
        UPDATE app_devices d SET revoked_at = CASE WHEN p_revoke THEN now() END
         WHERE d.id = p_id AND (v_scope IS NULL OR d.tenant_id = ANY (v_scope))
        RETURNING d.tenant_id, d.device_id)
    SELECT u.tenant_id, t.name, u.device_id FROM u JOIN tenants t ON t.id = u.tenant_id;
END
$$;

-- Versi minimum yang boleh masuk (app_settings `mobile.min_version`); kosong = tanpa batas.
CREATE FUNCTION platform_set_mobile_min(p_admin uuid, p_version text)
RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS
$$
BEGIN
    PERFORM platform_assert_admin(p_admin);
    IF p_version = '' THEN
        DELETE FROM app_settings WHERE key = 'mobile.min_version';
    ELSE
        INSERT INTO app_settings (key, value, description)
        VALUES ('mobile.min_version', to_jsonb(p_version), 'Versi minimum ARUS Mobile yang boleh login/refresh (a.b.c[+build]).')
        ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value;
    END IF;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION app_device_touch(uuid, uuid, text, text, text, text, int, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION platform_devices(uuid, uuid, timestamptz, uuid, int) FROM PUBLIC;
REVOKE ALL ON FUNCTION platform_device_versions(uuid) FROM PUBLIC;
REVOKE ALL ON FUNCTION platform_device_revoke(uuid, uuid, boolean) FROM PUBLIC;
REVOKE ALL ON FUNCTION platform_set_mobile_min(uuid, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app_device_touch(uuid, uuid, text, text, text, text, int, text) TO aciraba_app;
GRANT EXECUTE ON FUNCTION platform_devices(uuid, uuid, timestamptz, uuid, int) TO aciraba_app;
GRANT EXECUTE ON FUNCTION platform_device_versions(uuid) TO aciraba_app;
GRANT EXECUTE ON FUNCTION platform_device_revoke(uuid, uuid, boolean) TO aciraba_app;
GRANT EXECUTE ON FUNCTION platform_set_mobile_min(uuid, text) TO aciraba_app;

-- +goose Down
DROP FUNCTION platform_set_mobile_min(uuid, text);
DROP FUNCTION platform_device_revoke(uuid, uuid, boolean);
DROP FUNCTION platform_device_versions(uuid);
DROP FUNCTION platform_devices(uuid, uuid, timestamptz, uuid, int);
DROP FUNCTION app_device_touch(uuid, uuid, text, text, text, text, int, text);
DROP TABLE app_devices;
