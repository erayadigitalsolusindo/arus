-- +goose Up

-- Peta UMKM terdaftar di landing page ARUS (publik, tanpa login). Hanya titik kasar: koordinat dibulatkan 2 desimal
-- (±1 km), tanpa nama tenant/outlet/alamat, dan titik kembar digabung, jadi lokasi toko tidak bisa ditelusuri.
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

-- +goose Down
DROP FUNCTION public_outlet_map();
