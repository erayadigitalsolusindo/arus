-- +goose Up
-- Header X-Outlet-Id untuk /ext/v1: satu kredensial layanan boleh memilih outlet lain milik tenant yang sama.
-- Tanpa header, perilaku lama: outlet milik kredensial yang dipakai.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ext_outlet_allowed(p_tenant uuid, p_outlet uuid) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path TO 'public', 'pg_temp' AS $$
  SELECT EXISTS (SELECT 1 FROM outlets WHERE tenant_id = p_tenant AND id = p_outlet AND active)
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION ext_outlet_allowed(uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION ext_outlet_allowed(uuid, uuid) TO aciraba_app;

-- +goose Down
DROP FUNCTION IF EXISTS ext_outlet_allowed(uuid, uuid);
