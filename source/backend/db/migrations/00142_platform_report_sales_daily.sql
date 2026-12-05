-- +goose Up
-- Omzet & jumlah nota per tenant per hari (WIB) pada [p_from, p_to), untuk grafik garis laporan penjualan platform.
-- Hanya nota 'completed'. Admin diverifikasi di DB; cakupan tenant disaring di Go.
-- +goose StatementBegin
CREATE FUNCTION platform_report_sales_daily(p_admin uuid, p_from timestamptz, p_to timestamptz)
RETURNS TABLE (tenant_id uuid, day date, sales_count bigint, revenue numeric)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
BEGIN
    PERFORM platform_assert_admin(p_admin);
    RETURN QUERY
    SELECT s.tenant_id, (s.created_at AT TIME ZONE 'Asia/Jakarta')::date, count(*), sum(s.total)
      FROM sales s
     WHERE s.status = 'completed' AND s.created_at >= p_from AND s.created_at < p_to
     GROUP BY 1, 2;
END
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION platform_report_sales_daily(uuid, timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION platform_report_sales_daily(uuid, timestamptz, timestamptz) TO aciraba_app;

-- +goose Down
DROP FUNCTION platform_report_sales_daily(uuid, timestamptz, timestamptz);
