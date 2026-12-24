-- +goose Up
-- Persen perubahan di Penjualan Tenant hanya membandingkan hari penuh: hari ini belum selesai, jadi dulu tampak turun.
-- cmp_revenue = omzet periode ini tanpa hari ini; prev_count/prev_revenue dipotong ke jumlah hari yang sama (cmp_days)
-- dari awal periode sebelumnya. sales_count/revenue tetap mencakup hari ini. Periode yang sudah lewat tidak berubah.
DROP FUNCTION platform_report_sales(uuid, timestamptz, timestamptz);
-- +goose StatementBegin
CREATE FUNCTION platform_report_sales(p_admin uuid, p_from timestamptz, p_to timestamptz)
RETURNS TABLE (tenant_id uuid, code text, name text, active boolean, plan_name text, outlet_count bigint,
               sales_count bigint, revenue numeric, prev_count bigint, prev_revenue numeric,
               active_days bigint, last_sale_at timestamptz,
               tenant_type text, location text,
               cmp_revenue numeric, cmp_days int)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE
    v_from date := (p_from AT TIME ZONE 'Asia/Jakarta')::date;
    v_to   date := (p_to   AT TIME ZONE 'Asia/Jakarta')::date;
    v_prev date := v_from - (v_to - v_from);
    -- Jumlah hari penuh (sudah lewat, WIB) di periode ini; hari ini dan hari mendatang tidak dibandingkan.
    v_days int  := GREATEST(LEAST(v_to, (now() AT TIME ZONE 'Asia/Jakarta')::date) - v_from, 0);
BEGIN
    PERFORM platform_assert_admin(p_admin);
    RETURN QUERY
    WITH d AS (
        SELECT x.tenant_id, x.day, sum(x.sale_count) AS c, sum(x.total) AS r
          FROM sales_daily_summary x
         WHERE x.day >= v_prev AND x.day < v_to
         GROUP BY x.tenant_id, x.day),
    agg AS (
        SELECT d.tenant_id,
               coalesce(sum(d.c) FILTER (WHERE d.day >= v_from), 0) AS c,
               coalesce(sum(d.r) FILTER (WHERE d.day >= v_from), 0) AS r,
               coalesce(sum(d.c) FILTER (WHERE d.day < v_prev + v_days), 0) AS pc,
               coalesce(sum(d.r) FILTER (WHERE d.day < v_prev + v_days), 0) AS pr,
               coalesce(sum(d.r) FILTER (WHERE d.day >= v_from AND d.day < v_from + v_days), 0) AS cr,
               count(*) FILTER (WHERE d.day >= v_from AND d.c > 0) AS dd
          FROM d GROUP BY d.tenant_id)
    SELECT t.id, t.code, t.name, t.active, p.name,
           (SELECT count(*) FROM outlets o WHERE o.tenant_id = t.id),
           a.c::bigint, a.r, a.pc::bigint, a.pr, a.dd,
           (SELECT max(l.created_at) FROM outlets o,
                   LATERAL (SELECT s.created_at FROM sales s
                             WHERE s.tenant_id = o.tenant_id AND s.outlet_id = o.id AND s.status = 'completed'
                             ORDER BY s.created_at DESC LIMIT 1) l
             WHERE o.tenant_id = t.id),
           coalesce(t.tenant_type, ''), coalesce(t.location, ''),
           a.cr, v_days
      FROM tenants t
      LEFT JOIN agg a0 ON a0.tenant_id = t.id
      CROSS JOIN LATERAL (SELECT coalesce(a0.c, 0) AS c, coalesce(a0.r, 0) AS r, coalesce(a0.pc, 0) AS pc,
                                 coalesce(a0.pr, 0) AS pr, coalesce(a0.dd, 0) AS dd, coalesce(a0.cr, 0) AS cr) a
      LEFT JOIN tenant_subscriptions ts ON ts.tenant_id = t.id AND (ts.expires_at IS NULL OR ts.expires_at > now())
      JOIN plans p ON p.id = coalesce(ts.plan_id, (SELECT dp.id FROM plans dp WHERE dp.is_default))
     ORDER BY a.r DESC, t.name;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION platform_report_sales(uuid, timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION platform_report_sales(uuid, timestamptz, timestamptz) TO aciraba_app;

-- +goose Down
DROP FUNCTION platform_report_sales(uuid, timestamptz, timestamptz);
-- +goose StatementBegin
CREATE FUNCTION platform_report_sales(p_admin uuid, p_from timestamptz, p_to timestamptz)
RETURNS TABLE (tenant_id uuid, code text, name text, active boolean, plan_name text, outlet_count bigint,
               sales_count bigint, revenue numeric, prev_count bigint, prev_revenue numeric,
               active_days bigint, last_sale_at timestamptz,
               tenant_type text, location text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE
    v_from date := (p_from AT TIME ZONE 'Asia/Jakarta')::date;
    v_to   date := (p_to   AT TIME ZONE 'Asia/Jakarta')::date;
    v_prev date := v_from - (v_to - v_from);
BEGIN
    PERFORM platform_assert_admin(p_admin);
    RETURN QUERY
    WITH d AS (
        SELECT x.tenant_id, x.day, sum(x.sale_count) AS c, sum(x.total) AS r
          FROM sales_daily_summary x
         WHERE x.day >= v_prev AND x.day < v_to
         GROUP BY x.tenant_id, x.day),
    agg AS (
        SELECT d.tenant_id,
               coalesce(sum(d.c) FILTER (WHERE d.day >= v_from), 0) AS c,
               coalesce(sum(d.r) FILTER (WHERE d.day >= v_from), 0) AS r,
               coalesce(sum(d.c) FILTER (WHERE d.day < v_from), 0) AS pc,
               coalesce(sum(d.r) FILTER (WHERE d.day < v_from), 0) AS pr,
               count(*) FILTER (WHERE d.day >= v_from AND d.c > 0) AS dd
          FROM d GROUP BY d.tenant_id)
    SELECT t.id, t.code, t.name, t.active, p.name,
           (SELECT count(*) FROM outlets o WHERE o.tenant_id = t.id),
           a.c::bigint, a.r, a.pc::bigint, a.pr, a.dd,
           (SELECT max(l.created_at) FROM outlets o,
                   LATERAL (SELECT s.created_at FROM sales s
                             WHERE s.tenant_id = o.tenant_id AND s.outlet_id = o.id AND s.status = 'completed'
                             ORDER BY s.created_at DESC LIMIT 1) l
             WHERE o.tenant_id = t.id),
           coalesce(t.tenant_type, ''), coalesce(t.location, '')
      FROM tenants t
      LEFT JOIN agg a0 ON a0.tenant_id = t.id
      CROSS JOIN LATERAL (SELECT coalesce(a0.c, 0) AS c, coalesce(a0.r, 0) AS r, coalesce(a0.pc, 0) AS pc,
                                 coalesce(a0.pr, 0) AS pr, coalesce(a0.dd, 0) AS dd) a
      LEFT JOIN tenant_subscriptions ts ON ts.tenant_id = t.id AND (ts.expires_at IS NULL OR ts.expires_at > now())
      JOIN plans p ON p.id = coalesce(ts.plan_id, (SELECT dp.id FROM plans dp WHERE dp.is_default))
     ORDER BY a.r DESC, t.name;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION platform_report_sales(uuid, timestamptz, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION platform_report_sales(uuid, timestamptz, timestamptz) TO aciraba_app;
