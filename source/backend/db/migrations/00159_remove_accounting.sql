-- +goose Up

-- Modul akuntansi (SIAK) dan kas kecil kasir dihapus total dari ARUS (akuntansi dibuat terpisah sebagai modul mandiri).
-- Migration ini membuang semua tabel/kolom/fungsi terkait. TIDAK BISA DIBALIKKAN: data jurnal, bagan akun, periode,
-- rekonsiliasi bank, dan catatan kas kecil ikut hilang permanen.

-- 1. Fungsi reset (zona bahaya) tidak lagi menyentuh jurnal/kas kecil.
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
    DELETE FROM cash_shift_flows WHERE tenant_id = p_tenant;
    DELETE FROM cash_shift_counts WHERE tenant_id = p_tenant;
    DELETE FROM cash_shifts WHERE tenant_id = p_tenant;                        GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('cash_shifts', n);
    RETURN v;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION danger_clear_purchasing(p_tenant uuid) RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE
    v jsonb := '{}';
    n bigint;
BEGIN
    PERFORM danger_guard(p_tenant);
    DELETE FROM purchase_return_lines WHERE tenant_id = p_tenant;              GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('purchase_return_lines', n);
    DELETE FROM purchase_returns WHERE tenant_id = p_tenant;                   GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('purchase_returns', n);
    DELETE FROM payable_payments WHERE tenant_id = p_tenant;                   GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('payable_payments', n);
    DELETE FROM payable_settlements WHERE tenant_id = p_tenant;
    DELETE FROM payables WHERE tenant_id = p_tenant;                           GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('payables', n);
    DELETE FROM receivable_payments WHERE tenant_id = p_tenant;                GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('receivable_payments', n);
    DELETE FROM receivable_settlements WHERE tenant_id = p_tenant;
    DELETE FROM receivables WHERE tenant_id = p_tenant;                        GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('receivables', n);
    DELETE FROM purchase_costs WHERE tenant_id = p_tenant;
    DELETE FROM purchase_lines WHERE tenant_id = p_tenant;
    v := v || jsonb_build_object('purchases', danger_wipe(p_tenant, 'purchases'));
    v := v || jsonb_build_object('stock_movements_purchasing', danger_restock(p_tenant, ARRAY['PURCHASE', 'PURCHASE_RETURN']));
    DELETE FROM supplier_credit_movements WHERE tenant_id = p_tenant;          GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('supplier_credit_movements', n);
    RETURN v;
END
$$;
-- +goose StatementEnd

DROP FUNCTION danger_journals(uuid, text[]);
DROP FUNCTION IF EXISTS auto_journal_targets();

-- 2. Kolom yang menempel di tabel non-akuntansi.
ALTER TABLE payment_methods DROP COLUMN account_id;
ALTER TABLE outlets DROP COLUMN petty_cash_approval_limit;

-- 3. Tabel akuntansi dan kas kecil.
DROP TABLE bank_reconciliation_matches, bank_reconciliations, journal_template_lines, journal_templates, account_mappings,
    account_period_balances, journal_lines, journal_entries, journal_counters, accounting_periods, cash_movements, accounts CASCADE;

-- 4. Izin role dan kebijakan HalloArus yang menyebut modul/domain yang sudah tidak ada.
UPDATE roles SET permissions = permissions - 'siak' - 'accounts' - 'journals' - 'accounting_periods' - 'general_ledger'
 WHERE permissions ?| ARRAY['siak', 'accounts', 'journals', 'accounting_periods', 'general_ledger'];

UPDATE ai_policies SET domains = array_remove(domains, 'accounting') WHERE 'accounting' = ANY (domains);
ALTER TABLE ai_policies DROP CONSTRAINT ai_policies_domains_valid;
ALTER TABLE ai_policies ADD CONSTRAINT ai_policies_domains_valid
    CHECK (domains IS NULL OR domains <@ ARRAY['sales','members','stock','debts','purchases','cash']::text[]);

-- +goose Down
-- Tidak dapat dibalikkan: data akuntansi dan kas kecil sudah dibuang. Pulihkan dari cadangan DB bila perlu.
SELECT 1;
