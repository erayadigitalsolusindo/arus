-- +goose Up

-- Peta landing menampilkan info toko: nama outlet, tenant, pemilik, alamat, dan koordinat. Tanpa nomor telepon/email.
-- Satu baris per outlet (bukan lagi titik yang digabung), jadi hitungan gugus di peta = jumlah outlet.
DROP FUNCTION public_outlet_map();
-- +goose StatementBegin
CREATE FUNCTION public_outlet_map()
RETURNS TABLE (outlet_name text, tenant_name text, owner_name text, address text, latitude numeric, longitude numeric)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
    SELECT o.name, t.name,
           coalesce((SELECT u.name FROM users u JOIN roles r ON r.tenant_id = u.tenant_id AND r.id = u.role_id
                      WHERE u.tenant_id = t.id AND r.is_system AND u.active ORDER BY u.created_at LIMIT 1), '')::text,
           coalesce(o.address, '')::text, o.latitude, o.longitude
      FROM outlets o JOIN tenants t ON t.id = o.tenant_id
     WHERE o.active AND t.active AND o.latitude IS NOT NULL
     ORDER BY o.id
     LIMIT 5000;
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION public_outlet_map() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_outlet_map() TO aciraba_app;

-- +goose Down
DROP FUNCTION public_outlet_map();
-- +goose StatementBegin
CREATE FUNCTION public_outlet_map()
RETURNS TABLE (latitude numeric, longitude numeric, outlets bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
    SELECT round(o.latitude, 2), round(o.longitude, 2), count(*)
      FROM outlets o JOIN tenants t ON t.id = o.tenant_id
     WHERE o.active AND t.active AND o.latitude IS NOT NULL
     GROUP BY 1, 2
     LIMIT 5000;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public_outlet_map() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public_outlet_map() TO aciraba_app;
