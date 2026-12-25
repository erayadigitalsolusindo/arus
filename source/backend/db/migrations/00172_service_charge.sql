-- +goose Up

-- Biaya layanan per outlet (ROADMAP 11.8, FR-RES-09). Hanya dipakai saat Mode Restoran aktif dan pesanan makan di tempat;
-- nilainya disimpan walau mode dimatikan. Bawaan 0% = tidak ada yang berubah sampai pemilik mengisinya.
ALTER TABLE outlets
    ADD COLUMN service_pct     numeric(5,2) NOT NULL DEFAULT 0 CONSTRAINT outlets_service_pct_chk CHECK (service_pct >= 0 AND service_pct <= 100),
    ADD COLUMN service_taxable boolean      NOT NULL DEFAULT true;

-- Nota dan retur menyimpan salinan persen, status kena pajak, dan nominalnya. DEFAULT konstan = tabel tidak ditulis ulang;
-- CHECK dipasang NOT VALID (baris baru tetap diperiksa) supaya tidak memindai tabel di bawah kunci ini, lalu divalidasi di 00173.
ALTER TABLE sales
    ADD COLUMN service_pct     numeric(5,2)  NOT NULL DEFAULT 0,
    ADD COLUMN service_taxable boolean       NOT NULL DEFAULT false,
    ADD COLUMN service_charge  numeric(18,2) NOT NULL DEFAULT 0,
    DROP CONSTRAINT sales_total_chk,
    ADD CONSTRAINT sales_total_chk CHECK (total = subtotal - discount + service_charge + tax_store + tax_gov + other_cost) NOT VALID,
    ADD CONSTRAINT sales_service_chk CHECK (service_pct >= 0 AND service_pct <= 100 AND service_charge >= 0) NOT VALID;

ALTER TABLE sales_returns
    ADD COLUMN service_charge numeric(18,2) NOT NULL DEFAULT 0,
    DROP CONSTRAINT sales_returns_total_chk,
    ADD CONSTRAINT sales_returns_total_chk CHECK (total = subtotal - discount + service_charge + tax_amount + surcharge) NOT VALID,
    ADD CONSTRAINT sales_returns_service_chk CHECK (service_charge >= 0) NOT VALID;
ALTER TABLE sales_return_lines
    ADD COLUMN service_charge numeric(18,2) NOT NULL DEFAULT 0,
    ADD CONSTRAINT sales_return_lines_service_chk CHECK (service_charge >= 0) NOT VALID;

-- Nota lama tidak punya layanan, jadi ringkasan yang ada sudah benar tanpa dihitung ulang.
ALTER TABLE sales_daily_summary ADD COLUMN service_charge numeric(18,2) NOT NULL DEFAULT 0;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sales_summary_rebuild() RETURNS void
LANGUAGE plpgsql AS
$$
BEGIN
    DELETE FROM sales_daily_method_summary;
    DELETE FROM sales_daily_summary;
INSERT INTO sales_daily_summary (tenant_id, outlet_id, day, cashier_id,
    sale_count, void_count, subtotal, discount, tax_store, tax_gov, service_charge, total, paid_net, receivable, void_total)
SELECT s.tenant_id, s.outlet_id, (s.created_at AT TIME ZONE o.timezone)::date AS day,
    coalesce(s.cashier_id, '00000000-0000-0000-0000-000000000000'),
    count(*) FILTER (WHERE s.status = 'completed'),
    count(*) FILTER (WHERE s.status = 'void'),
    coalesce(sum(s.subtotal) FILTER (WHERE s.status = 'completed'), 0),
    coalesce(sum(s.discount) FILTER (WHERE s.status = 'completed'), 0),
    coalesce(sum(s.tax_store) FILTER (WHERE s.status = 'completed'), 0),
    coalesce(sum(s.tax_gov) FILTER (WHERE s.status = 'completed'), 0),
    coalesce(sum(s.service_charge) FILTER (WHERE s.status = 'completed'), 0),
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

-- +goose Down
-- KEHILANGAN DATA: persen layanan outlet serta rincian layanan nota dan retur dibuang. Nominalnya dilebur ke other_cost (nota)
-- dan surcharge (retur) supaya total tetap cocok.
UPDATE sales SET other_cost = other_cost + service_charge, service_charge = 0 WHERE service_charge <> 0;
UPDATE sales_returns SET surcharge = surcharge + service_charge, service_charge = 0 WHERE service_charge <> 0;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sales_summary_rebuild() RETURNS void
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
ALTER TABLE sales_daily_summary DROP COLUMN service_charge;
ALTER TABLE sales_return_lines DROP COLUMN service_charge;
ALTER TABLE sales_returns
    DROP CONSTRAINT sales_returns_total_chk,
    DROP COLUMN service_charge,
    ADD CONSTRAINT sales_returns_total_chk CHECK (total = subtotal - discount + tax_amount + surcharge);
ALTER TABLE sales
    DROP CONSTRAINT sales_total_chk,
    DROP COLUMN service_charge,
    DROP COLUMN service_taxable,
    DROP COLUMN service_pct,
    ADD CONSTRAINT sales_total_chk CHECK (total = subtotal - discount + tax_store + tax_gov + other_cost);
ALTER TABLE outlets DROP COLUMN service_taxable, DROP COLUMN service_pct;
