-- +goose Up
-- +goose StatementBegin

-- Reset penjualan juga membersihkan setoran ke pemilik barang titipan (saldo hutang konsinyasi kembali nol) dan jurnalnya.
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
    v := v || jsonb_build_object('sales_journals', danger_journals(p_tenant, ARRAY['sales_daily', 'sales_returns_daily', 'receivable_payments_daily']));
    RETURN v;
END
$$;

-- +goose StatementEnd
