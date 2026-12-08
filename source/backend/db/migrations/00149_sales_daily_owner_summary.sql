-- +goose Up

-- Ringkasan penjualan harian per pemilik barang titipan (pola sama dengan sales_daily_summary, 00077): laporan dan saldo hutang
-- konsinyasi membaca tabel ini (baris = outlet x hari x pemilik), bukan memindai sale_lines yang bisa ratusan juta baris.
-- Diperbarui di transaksi yang sama dengan ringkasan penjualan (reports/sales/summary.go): nota, revisi, batal, retur, batal retur.
-- Tanpa backfill: fitur pemilik baru dan belum ada baris titipan sebelum migration ini.
CREATE TABLE sales_daily_owner_summary (
    tenant_id         uuid          NOT NULL,
    outlet_id         uuid          NOT NULL,
    day               date          NOT NULL,   -- tanggal LOKAL outlet
    owner_id          uuid          NOT NULL,
    gross             numeric(18,2) NOT NULL DEFAULT 0,  -- penjualan kotor barang pemilik
    commission        numeric(18,2) NOT NULL DEFAULT 0,  -- komisi toko
    share             numeric(18,2) NOT NULL DEFAULT 0,  -- bagian pemilik
    return_share      numeric(18,2) NOT NULL DEFAULT 0,  -- bagian pemilik yang dibalik retur (pada tanggal retur)
    return_commission numeric(18,2) NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, outlet_id, day, owner_id),
    CONSTRAINT sales_daily_owner_summary_outlet_fk FOREIGN KEY (tenant_id, outlet_id) REFERENCES outlets (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT sales_daily_owner_summary_owner_fk  FOREIGN KEY (tenant_id, owner_id)  REFERENCES item_owners (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX sales_daily_owner_summary_owner_idx ON sales_daily_owner_summary (tenant_id, owner_id, day);
ALTER TABLE sales_daily_owner_summary ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sales_daily_owner_summary USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
REVOKE DELETE, TRUNCATE ON sales_daily_owner_summary FROM aciraba_app;

-- Total setoran per pemilik, diperbarui di transaksi setoran (baris pemilik sudah dikunci di sana): saldo = Σ ringkasan − paid_total.
ALTER TABLE item_owners ADD COLUMN paid_total numeric(18,2) NOT NULL DEFAULT 0 CHECK (paid_total >= 0);
CREATE INDEX owner_payouts_date_idx ON owner_payouts (tenant_id, owner_id, pay_date);

-- Reset penjualan juga mengosongkan ringkasan pemilik dan setoran (paid_total kembali nol).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION danger_clear_sales(p_tenant uuid) RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE
    v jsonb := '{}';
    n bigint;
BEGIN
    PERFORM danger_guard(p_tenant);
    DELETE FROM sales_return_lines WHERE tenant_id = p_tenant;                 GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('sales_return_lines', n);
    DELETE FROM sales_returns WHERE tenant_id = p_tenant;                      GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('sales_returns', n);
    DELETE FROM receivable_payments WHERE tenant_id = p_tenant AND receivable_id IN
        (SELECT id FROM receivables WHERE tenant_id = p_tenant AND sale_id IS NOT NULL);
    DELETE FROM receivable_settlements s WHERE s.tenant_id = p_tenant AND NOT EXISTS
        (SELECT 1 FROM receivable_payments p WHERE p.tenant_id = p_tenant AND p.settlement_id = s.id);
    DELETE FROM receivables WHERE tenant_id = p_tenant AND sale_id IS NOT NULL; GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('sales_receivables', n);
    DELETE FROM sale_vouchers WHERE tenant_id = p_tenant;
    DELETE FROM sale_costs WHERE tenant_id = p_tenant;
    DELETE FROM sale_payments WHERE tenant_id = p_tenant;
    DELETE FROM sale_lines WHERE tenant_id = p_tenant;
    DELETE FROM owner_payouts WHERE tenant_id = p_tenant;                      GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('owner_payouts', n);
    DELETE FROM owner_payout_counters WHERE tenant_id = p_tenant;
    UPDATE item_owners SET paid_total = 0 WHERE tenant_id = p_tenant AND paid_total <> 0;
    v := v || jsonb_build_object('sales', danger_wipe(p_tenant, 'sales'));
    DELETE FROM erapay_charges WHERE tenant_id = p_tenant;
    DELETE FROM sales_daily_method_summary WHERE tenant_id = p_tenant;
    DELETE FROM sales_daily_summary WHERE tenant_id = p_tenant;
    DELETE FROM sales_daily_owner_summary WHERE tenant_id = p_tenant;
    UPDATE vouchers SET used_count = 0 WHERE tenant_id = p_tenant AND used_count <> 0;
    v := v || jsonb_build_object('stock_movements', danger_restock(p_tenant, ARRAY['SALE', 'SALE_VOID', 'SALE_RETURN']));
    -- Poin & deposit member dan shift kasir bersumber dari nota: ledger dikosongkan, saldo kembali nol.
    DELETE FROM member_point_movements WHERE tenant_id = p_tenant;             GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('member_point_movements', n);
    UPDATE members SET points = 0, lifetime_points = 0 WHERE tenant_id = p_tenant AND (points <> 0 OR lifetime_points <> 0);
    DELETE FROM member_deposit_movements WHERE tenant_id = p_tenant;           GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('member_deposit_movements', n);
    DELETE FROM cash_movements WHERE tenant_id = p_tenant;
    DELETE FROM cash_shift_flows WHERE tenant_id = p_tenant;
    DELETE FROM cash_shift_counts WHERE tenant_id = p_tenant;
    DELETE FROM cash_shifts WHERE tenant_id = p_tenant;                        GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('cash_shifts', n);
    v := v || jsonb_build_object('sales_journals', danger_journals(p_tenant, ARRAY['sales_daily', 'sales_returns_daily', 'receivable_payments_daily', 'owner_payouts_daily']));
    RETURN v;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION danger_clear_sales(p_tenant uuid) RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE
    v jsonb := '{}';
    n bigint;
BEGIN
    PERFORM danger_guard(p_tenant);
    DELETE FROM sales_return_lines WHERE tenant_id = p_tenant;                 GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('sales_return_lines', n);
    DELETE FROM sales_returns WHERE tenant_id = p_tenant;                      GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('sales_returns', n);
    DELETE FROM receivable_payments WHERE tenant_id = p_tenant AND receivable_id IN
        (SELECT id FROM receivables WHERE tenant_id = p_tenant AND sale_id IS NOT NULL);
    DELETE FROM receivable_settlements s WHERE s.tenant_id = p_tenant AND NOT EXISTS
        (SELECT 1 FROM receivable_payments p WHERE p.tenant_id = p_tenant AND p.settlement_id = s.id);
    DELETE FROM receivables WHERE tenant_id = p_tenant AND sale_id IS NOT NULL; GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('sales_receivables', n);
    DELETE FROM sale_vouchers WHERE tenant_id = p_tenant;
    DELETE FROM sale_costs WHERE tenant_id = p_tenant;
    DELETE FROM sale_payments WHERE tenant_id = p_tenant;
    DELETE FROM sale_lines WHERE tenant_id = p_tenant;
    DELETE FROM owner_payouts WHERE tenant_id = p_tenant;                      GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('owner_payouts', n);
    DELETE FROM owner_payout_counters WHERE tenant_id = p_tenant;
    v := v || jsonb_build_object('sales', danger_wipe(p_tenant, 'sales'));
    DELETE FROM erapay_charges WHERE tenant_id = p_tenant;
    DELETE FROM sales_daily_method_summary WHERE tenant_id = p_tenant;
    DELETE FROM sales_daily_summary WHERE tenant_id = p_tenant;
    UPDATE vouchers SET used_count = 0 WHERE tenant_id = p_tenant AND used_count <> 0;
    v := v || jsonb_build_object('stock_movements', danger_restock(p_tenant, ARRAY['SALE', 'SALE_VOID', 'SALE_RETURN']));
    -- Poin & deposit member dan shift kasir bersumber dari nota: ledger dikosongkan, saldo kembali nol.
    DELETE FROM member_point_movements WHERE tenant_id = p_tenant;             GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('member_point_movements', n);
    UPDATE members SET points = 0, lifetime_points = 0 WHERE tenant_id = p_tenant AND (points <> 0 OR lifetime_points <> 0);
    DELETE FROM member_deposit_movements WHERE tenant_id = p_tenant;           GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('member_deposit_movements', n);
    DELETE FROM cash_movements WHERE tenant_id = p_tenant;
    DELETE FROM cash_shift_flows WHERE tenant_id = p_tenant;
    DELETE FROM cash_shift_counts WHERE tenant_id = p_tenant;
    DELETE FROM cash_shifts WHERE tenant_id = p_tenant;                        GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('cash_shifts', n);
    v := v || jsonb_build_object('sales_journals', danger_journals(p_tenant, ARRAY['sales_daily', 'sales_returns_daily', 'receivable_payments_daily', 'owner_payouts_daily']));
    RETURN v;
END
$$;
-- +goose StatementEnd
DROP INDEX owner_payouts_date_idx;
ALTER TABLE item_owners DROP COLUMN paid_total;
DROP TABLE sales_daily_owner_summary;
