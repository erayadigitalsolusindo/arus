-- +goose Up

-- Jam kirim otomatis jurnal IAS dipilih tenant (waktu lokal tiap outlet).
ALTER TABLE ias_settings ADD COLUMN run_time time NOT NULL DEFAULT '01:00';

DROP FUNCTION ias_sync_targets();
-- +goose StatementBegin
CREATE FUNCTION ias_sync_targets()
RETURNS TABLE (tenant_id uuid, outlet_id uuid, timezone text, run_time text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
    SELECT o.tenant_id, o.id, o.timezone, to_char(s.run_time, 'HH24:MI')
    FROM ias_settings s JOIN tenants t ON t.id = s.tenant_id JOIN outlets o ON o.tenant_id = s.tenant_id
    WHERE s.active AND t.active AND o.active
    ORDER BY o.tenant_id, o.code
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION ias_sync_targets() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ias_sync_targets() TO aciraba_app;

-- +goose Down
DROP FUNCTION ias_sync_targets();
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
ALTER TABLE ias_settings DROP COLUMN run_time;
