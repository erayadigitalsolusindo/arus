-- +goose Up
-- Ringkasan harian (00077) kini DIJAGA di semua jalur tulis nota/retur (hook di internal/sales), jadi laporan platform
-- membaca ringkasan itu, bukan memindai sales (puluhan juta baris). Fungsi sales_summary_rebuild() menghitung ulang
-- seluruh ringkasan dari sales: dipakai migration ini (data lama belum pernah masuk ringkasan) dan aman diulang
-- sebagai perbaikan selisih. Tidak diberikan ke role aplikasi (hanya pemilik skema).
-- Urutan deploy: migrate → restart API; jalankan ulang SELECT sales_summary_rebuild() sesudah restart bila ada nota
-- masuk di antara keduanya (API lama belum mencatat ringkasan).
-- Jumlah nota per metode (nota yang memakai metode itu), untuk laporan pemakaian metode platform.
ALTER TABLE sales_daily_method_summary ADD COLUMN sale_count int NOT NULL DEFAULT 0 CHECK (sale_count >= 0);

-- +goose StatementBegin
CREATE FUNCTION sales_summary_rebuild() RETURNS void
LANGUAGE plpgsql AS
$$
BEGIN
    DELETE FROM sales_daily_method_summary;
    DELETE FROM sales_daily_summary;
INSERT INTO sales_daily_summary (tenant_id, outlet_id, day, cashier_id,
    sale_count, void_count, subtotal, discount, tax_store, tax_gov, total, paid_net, receivable, void_total)
SELECT s.tenant_id, s.outlet_id, (s.created_at AT TIME ZONE o.timezone)::date AS day,
    coalesce(s.cashier_id, '00000000-0000-0000-0000-000000000000'),
    count(*) FILTER (WHERE s.status = 'completed'),
    count(*) FILTER (WHERE s.status = 'void'),
    coalesce(sum(s.subtotal) FILTER (WHERE s.status = 'completed'), 0),
    coalesce(sum(s.discount) FILTER (WHERE s.status = 'completed'), 0),
    coalesce(sum(s.tax_store) FILTER (WHERE s.status = 'completed'), 0),
    coalesce(sum(s.tax_gov) FILTER (WHERE s.status = 'completed'), 0),
    coalesce(sum(s.total) FILTER (WHERE s.status = 'completed'), 0),
    coalesce(sum(s.paid - s.change) FILTER (WHERE s.status = 'completed'), 0),
    coalesce(sum(s.receivable) FILTER (WHERE s.status = 'completed'), 0),
    coalesce(sum(s.total) FILTER (WHERE s.status = 'void'), 0)
FROM sales s
JOIN outlets o ON o.tenant_id = s.tenant_id AND o.id = s.outlet_id
WHERE s.status IN ('completed', 'void')
GROUP BY s.tenant_id, s.outlet_id, (s.created_at AT TIME ZONE o.timezone)::date,
    coalesce(s.cashier_id, '00000000-0000-0000-0000-000000000000');

INSERT INTO sales_daily_method_summary (tenant_id, outlet_id, day, cashier_id, method_id, amount_net, fee, surcharge, sale_count)
SELECT tenant_id, outlet_id, day, cashier_id, method_id,
    sum(amt), sum(fee), sum(surcharge), count(*)
FROM (
    SELECT s.tenant_id, s.outlet_id, (s.created_at AT TIME ZONE o.timezone)::date AS day,
        coalesce(s.cashier_id, '00000000-0000-0000-0000-000000000000') AS cashier_id,
        p.method_id,
        sum(p.amount) - CASE WHEN pm.kind = 'cash' THEN s.change ELSE 0 END AS amt,
        coalesce(sum(p.fee_amount) FILTER (WHERE p.fee_bearer = 'store'), 0) AS fee,
        coalesce(sum(p.fee_amount) FILTER (WHERE p.fee_bearer = 'customer'), 0) AS surcharge
    FROM sales s
    JOIN outlets o ON o.tenant_id = s.tenant_id AND o.id = s.outlet_id
    JOIN sale_payments p ON p.tenant_id = s.tenant_id AND p.sale_id = s.id
    JOIN payment_methods pm ON pm.tenant_id = s.tenant_id AND pm.id = p.method_id
    WHERE s.status = 'completed'
    GROUP BY (s.created_at AT TIME ZONE o.timezone)::date, s.id, s.change, p.method_id, pm.kind
) per_sale_method
GROUP BY tenant_id, outlet_id, day, cashier_id, method_id;

-- Retur aktif per (outlet retur, tanggal lokal retur, kasir nota asal).
INSERT INTO sales_daily_summary (tenant_id, outlet_id, day, cashier_id, return_count, return_total)
SELECT r.tenant_id, r.outlet_id, (r.created_at AT TIME ZONE o.timezone)::date AS day,
    coalesce(s.cashier_id, '00000000-0000-0000-0000-000000000000'),
    count(*), coalesce(sum(r.total), 0)
FROM sales_returns r
JOIN outlets o ON o.tenant_id = r.tenant_id AND o.id = r.outlet_id
JOIN sales s ON s.tenant_id = r.tenant_id AND s.id = r.sale_id
WHERE r.status = 'completed'
GROUP BY r.tenant_id, r.outlet_id, (r.created_at AT TIME ZONE o.timezone)::date,
    coalesce(s.cashier_id, '00000000-0000-0000-0000-000000000000')
ON CONFLICT (tenant_id, outlet_id, day, cashier_id) DO UPDATE SET
    return_count = sales_daily_summary.return_count + EXCLUDED.return_count,
    return_total = sales_daily_summary.return_total + EXCLUDED.return_total;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION sales_summary_rebuild() FROM PUBLIC;
REVOKE ALL ON FUNCTION sales_summary_rebuild() FROM aciraba_app;

SELECT sales_summary_rebuild();

-- Laporan penjualan platform membaca sales_daily_summary (migration 00077; sudah dijaga di semua jalur tulis nota),
-- bukan memindai tabel sales (puluhan juta baris). Ukuran kerja = tenant × outlet × kasir × hari, bukan jumlah nota.
-- Hari = tanggal LOKAL outlet (sama seperti laporan tenant); batas periode diambil dari tanggal WIB p_from/p_to.
-- last_sale_at: satu probe indeks sales_outlet_time_idx per outlet (tanpa memindai semua nota tenant).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION platform_report_sales(p_admin uuid, p_from timestamptz, p_to timestamptz)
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

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION platform_report_sales_daily(p_admin uuid, p_from timestamptz, p_to timestamptz)
RETURNS TABLE (tenant_id uuid, day date, sales_count bigint, revenue numeric)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
BEGIN
    PERFORM platform_assert_admin(p_admin);
    RETURN QUERY
    SELECT x.tenant_id, x.day, sum(x.sale_count)::bigint, sum(x.total)
      FROM sales_daily_summary x
     WHERE x.day >= (p_from AT TIME ZONE 'Asia/Jakarta')::date AND x.day < (p_to AT TIME ZONE 'Asia/Jakarta')::date
     GROUP BY x.tenant_id, x.day
    HAVING sum(x.sale_count) > 0;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION platform_report_sales_payments(p_admin uuid, p_from timestamptz, p_to timestamptz)
RETURNS TABLE (tenant_id uuid, kind text, erapay boolean, sales_count bigint, amount numeric)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
BEGIN
    PERFORM platform_assert_admin(p_admin);
    RETURN QUERY
    SELECT m.tenant_id, pm.kind,
           EXISTS (SELECT 1 FROM erapay_methods em WHERE em.tenant_id = m.tenant_id AND em.method_id = m.method_id),
           sum(m.sale_count)::bigint, sum(m.amount_net)
      FROM sales_daily_method_summary m
      JOIN payment_methods pm ON pm.tenant_id = m.tenant_id AND pm.id = m.method_id
     WHERE m.day >= (p_from AT TIME ZONE 'Asia/Jakarta')::date AND m.day < (p_to AT TIME ZONE 'Asia/Jakarta')::date
     GROUP BY m.tenant_id, pm.kind, m.method_id
    HAVING sum(m.sale_count) > 0;
END
$$;
-- +goose StatementEnd

-- Omzet 30 hari terakhir (hari WIB, termasuk hari ini) dari ringkasan.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION platform_report_expiring(p_admin uuid, p_days int)
RETURNS TABLE (tenant_id uuid, code text, name text, active boolean, owner_email text, plan_name text, plan_price numeric,
               expires_at timestamptz, note text, outlet_count bigint, user_count bigint, last_login_at timestamptz,
               revenue_30d numeric)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
BEGIN
    PERFORM platform_assert_admin(p_admin);
    RETURN QUERY
    SELECT t.id, t.code, t.name, t.active,
           (SELECT u.email FROM users u JOIN roles r ON r.tenant_id = u.tenant_id AND r.id = u.role_id
             WHERE u.tenant_id = t.id AND r.is_system ORDER BY u.created_at LIMIT 1),
           p.name, p.price, s.expires_at, coalesce(s.note, '')::text,
           (SELECT count(*) FROM outlets o WHERE o.tenant_id = t.id),
           (SELECT count(*) FROM users u WHERE u.tenant_id = t.id),
           (SELECT max(u.last_login_at) FROM users u WHERE u.tenant_id = t.id),
           (SELECT coalesce(sum(x.total), 0) FROM sales_daily_summary x
             WHERE x.tenant_id = t.id AND x.day >= (now() AT TIME ZONE 'Asia/Jakarta')::date - 29)
      FROM tenant_subscriptions s
      JOIN tenants t ON t.id = s.tenant_id
      JOIN plans p ON p.id = s.plan_id
     WHERE s.expires_at IS NOT NULL
       AND s.expires_at < now() + make_interval(days => LEAST(GREATEST(p_days, 1), 365))
       AND s.expires_at >= now() - interval '30 days'
     ORDER BY s.expires_at, t.name;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION sales_summary_rebuild();
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION platform_report_sales_payments(p_admin uuid, p_from timestamptz, p_to timestamptz)
RETURNS TABLE (tenant_id uuid, kind text, erapay boolean, sales_count bigint, amount numeric)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
BEGIN
    PERFORM platform_assert_admin(p_admin);
    RETURN QUERY
    SELECT sp.tenant_id, sp.method,
           EXISTS (SELECT 1 FROM erapay_methods em WHERE em.tenant_id = sp.tenant_id AND em.method_id = sp.method_id),
           count(DISTINCT sp.sale_id),
           sum(sp.amount - CASE WHEN sp.method = 'cash'
                 AND sp.position = (SELECT min(c.position) FROM sale_payments c WHERE c.sale_id = sp.sale_id AND c.method = 'cash')
                 THEN s.change ELSE 0 END)
      FROM sale_payments sp JOIN sales s ON s.tenant_id = sp.tenant_id AND s.id = sp.sale_id
     WHERE s.status = 'completed' AND s.created_at >= p_from AND s.created_at < p_to
     GROUP BY sp.tenant_id, sp.method, sp.method_id;
END
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION platform_report_expiring(p_admin uuid, p_days int)
RETURNS TABLE (tenant_id uuid, code text, name text, active boolean, owner_email text, plan_name text, plan_price numeric,
               expires_at timestamptz, note text, outlet_count bigint, user_count bigint, last_login_at timestamptz,
               revenue_30d numeric)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
BEGIN
    PERFORM platform_assert_admin(p_admin);
    RETURN QUERY
    SELECT t.id, t.code, t.name, t.active,
           (SELECT u.email FROM users u JOIN roles r ON r.tenant_id = u.tenant_id AND r.id = u.role_id
             WHERE u.tenant_id = t.id AND r.is_system ORDER BY u.created_at LIMIT 1),
           p.name, p.price, s.expires_at, coalesce(s.note, '')::text,
           (SELECT count(*) FROM outlets o WHERE o.tenant_id = t.id),
           (SELECT count(*) FROM users u WHERE u.tenant_id = t.id),
           (SELECT max(u.last_login_at) FROM users u WHERE u.tenant_id = t.id),
           (SELECT coalesce(sum(x.total), 0) FROM sales x
             WHERE x.tenant_id = t.id AND x.status = 'completed' AND x.created_at >= now() - interval '30 days')
      FROM tenant_subscriptions s
      JOIN tenants t ON t.id = s.tenant_id
      JOIN plans p ON p.id = s.plan_id
     WHERE s.expires_at IS NOT NULL
       AND s.expires_at < now() + make_interval(days => LEAST(GREATEST(p_days, 1), 365))
       AND s.expires_at >= now() - interval '30 days'
     ORDER BY s.expires_at, t.name;
END
$$;
-- +goose StatementEnd
ALTER TABLE sales_daily_method_summary DROP COLUMN sale_count;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION platform_report_sales_daily(p_admin uuid, p_from timestamptz, p_to timestamptz)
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
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION platform_report_sales(p_admin uuid, p_from timestamptz, p_to timestamptz)
RETURNS TABLE (tenant_id uuid, code text, name text, active boolean, plan_name text, outlet_count bigint,
               sales_count bigint, revenue numeric, prev_count bigint, prev_revenue numeric,
               active_days bigint, last_sale_at timestamptz,
               tenant_type text, location text)
LANGUAGE plpgsql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE
    v_prev timestamptz := p_from - (p_to - p_from);
BEGIN
    PERFORM platform_assert_admin(p_admin);
    RETURN QUERY
    WITH agg AS (
        SELECT s.tenant_id,
               count(*) FILTER (WHERE s.created_at >= p_from) AS c,
               coalesce(sum(s.total) FILTER (WHERE s.created_at >= p_from), 0) AS r,
               count(*) FILTER (WHERE s.created_at < p_from) AS pc,
               coalesce(sum(s.total) FILTER (WHERE s.created_at < p_from), 0) AS pr,
               count(DISTINCT (s.created_at AT TIME ZONE 'Asia/Jakarta')::date) FILTER (WHERE s.created_at >= p_from) AS d
          FROM sales s
         WHERE s.status = 'completed' AND s.created_at >= v_prev AND s.created_at < p_to
         GROUP BY s.tenant_id)
    SELECT t.id, t.code, t.name, t.active, p.name,
           (SELECT count(*) FROM outlets o WHERE o.tenant_id = t.id),
           coalesce(a.c, 0), coalesce(a.r, 0), coalesce(a.pc, 0), coalesce(a.pr, 0), coalesce(a.d, 0),
           (SELECT max(x.created_at) FROM sales x WHERE x.tenant_id = t.id AND x.status = 'completed'),
           coalesce(t.tenant_type, ''), coalesce(t.location, '')
      FROM tenants t
      LEFT JOIN agg a ON a.tenant_id = t.id
      LEFT JOIN tenant_subscriptions ts ON ts.tenant_id = t.id AND (ts.expires_at IS NULL OR ts.expires_at > now())
      JOIN plans p ON p.id = coalesce(ts.plan_id, (SELECT d.id FROM plans d WHERE d.is_default))
     ORDER BY coalesce(a.r, 0) DESC, t.name;
END
$$;
-- +goose StatementEnd
