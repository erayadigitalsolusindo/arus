-- +goose Up

-- Reservasi meja dengan DP (ROADMAP 11.11, FR-RES-02).
--
-- DP mengikuti pola Deposit Member (00049): ledger hanya-tambah, ditambah SATU metode bayar sistem per tenant berjenis
-- 'reservation'. Terima DP = uang masuk shift saat itu. DP yang memotong tagihan = baris sale_payments berjenis 'reservation'
-- (nota seimbang, tidak dihitung lagi sebagai uang laci).

ALTER TABLE outlets ADD COLUMN fnb_dp_policy text NOT NULL DEFAULT 'refund'
    CONSTRAINT outlets_fnb_dp_policy_chk CHECK (fnb_dp_policy IN ('refund', 'forfeit'));

ALTER TABLE payment_methods DROP CONSTRAINT payment_methods_kind_check, DROP CONSTRAINT payment_methods_system_kinds,
    DROP CONSTRAINT payment_methods_internal_no_fee, DROP CONSTRAINT payment_methods_internal_system,
    ADD CONSTRAINT payment_methods_kind_check
        CHECK (kind IN ('cash', 'debit', 'credit_card', 'ewallet', 'transfer', 'deposit', 'supplier_credit', 'reservation')),
    ADD CONSTRAINT payment_methods_system_kinds
        CHECK (NOT is_system OR (kind IN ('cash', 'deposit', 'supplier_credit', 'reservation') AND active)),
    ADD CONSTRAINT payment_methods_internal_no_fee
        CHECK (kind NOT IN ('deposit', 'supplier_credit', 'reservation') OR (fee_pct = 0 AND fee_flat = 0 AND fee_bearer = 'store')),
    ADD CONSTRAINT payment_methods_internal_system
        CHECK (kind NOT IN ('deposit', 'supplier_credit', 'reservation') OR is_system);
CREATE UNIQUE INDEX payment_methods_one_reservation_key ON payment_methods (tenant_id) WHERE kind = 'reservation';
-- Nama metode unik per tenant: yang sudah terpakai diberi akhiran, supaya setiap tenant pasti punya metodenya.
INSERT INTO payment_methods (tenant_id, name, kind, is_system)
SELECT t.id, 'DP Reservasi' || CASE WHEN EXISTS (SELECT 1 FROM payment_methods m WHERE m.tenant_id = t.id AND lower(m.name) = 'dp reservasi')
                                    THEN ' ' || left(t.id::text, 8) ELSE '' END, 'reservation', true
FROM tenants t;

-- NOT VALID: daftar jenisnya hanya bertambah; dipindai di 00179 tanpa menahan kasir.
ALTER TABLE sale_payments DROP CONSTRAINT sale_payments_method_check,
    ADD CONSTRAINT sale_payments_method_check
        CHECK (method IN ('cash', 'debit', 'credit_card', 'ewallet', 'transfer', 'deposit', 'reservation')) NOT VALID;

CREATE TABLE fnb_reservations (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       uuid        NOT NULL,
    outlet_id       uuid        NOT NULL,
    name            text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    phone           text        NOT NULL DEFAULT '' CHECK (char_length(phone) <= 20),
    guests          int         NOT NULL CHECK (guests BETWEEN 1 AND 999),
    reserved_at     timestamptz NOT NULL,
    table_id        uuid,
    note            text        NOT NULL DEFAULT '' CHECK (char_length(note) <= 200),
    status          text        NOT NULL DEFAULT 'booked' CHECK (status IN ('booked', 'arrived', 'cancelled', 'no_show')),
    order_id        uuid, -- pesanan yang dibuka saat tamu datang; DP-nya ikut ke pesanan tujuan bila digabung
    idempotency_key text        NOT NULL CHECK (char_length(idempotency_key) BETWEEN 8 AND 100),
    request_hash    text        NOT NULL,
    created_by      uuid,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT fnb_reservations_tenant_uq UNIQUE (tenant_id, id),
    CONSTRAINT fnb_reservations_outlet_uq UNIQUE (tenant_id, outlet_id, id),
    CONSTRAINT fnb_reservations_idem_uq   UNIQUE (tenant_id, idempotency_key),
    CONSTRAINT fnb_reservations_order_chk CHECK ((status = 'arrived') = (order_id IS NOT NULL)),
    CONSTRAINT fnb_reservations_outlet_fk FOREIGN KEY (tenant_id, outlet_id) REFERENCES outlets (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT fnb_reservations_table_fk  FOREIGN KEY (tenant_id, outlet_id, table_id) REFERENCES fnb_tables (tenant_id, outlet_id, id) ON DELETE RESTRICT,
    CONSTRAINT fnb_reservations_order_fk  FOREIGN KEY (tenant_id, order_id)   REFERENCES fnb_orders (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT fnb_reservations_actor_fk  FOREIGN KEY (tenant_id, created_by) REFERENCES users (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX fnb_reservations_day_idx   ON fnb_reservations (tenant_id, outlet_id, reserved_at);
CREATE INDEX fnb_reservations_table_idx ON fnb_reservations (tenant_id, table_id, reserved_at) WHERE status = 'booked';
CREATE INDEX fnb_reservations_order_idx ON fnb_reservations (tenant_id, order_id) WHERE order_id IS NOT NULL;

ALTER TABLE fnb_reservations ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON fnb_reservations USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
GRANT SELECT, INSERT, UPDATE ON fnb_reservations TO aciraba_app;
REVOKE DELETE, TRUNCATE ON fnb_reservations FROM aciraba_app;

-- RECEIVE = terima DP; USE = memotong tagihan (sale_id); RETURN = notanya batal; REFUND = dikembalikan ke tamu (sale_id terisi =
-- kelebihan DP saat pelunasan); FORFEIT = hangus, menjadi pendapatan lain. Yang memindahkan uang wajib punya metode dan shift.
CREATE TABLE fnb_deposit_movements (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tenant_id       uuid          NOT NULL,
    outlet_id       uuid          NOT NULL,
    reservation_id  uuid          NOT NULL,
    kind            text          NOT NULL,
    amount          numeric(18,2) NOT NULL,
    balance_after   numeric(18,2) NOT NULL CHECK (balance_after >= 0),
    sale_id         uuid,
    method          text          CHECK (method IN ('cash', 'debit', 'credit_card', 'ewallet', 'transfer')),
    method_id       uuid,
    ref_no          text          NOT NULL DEFAULT '' CHECK (char_length(ref_no) <= 100),
    shift_id        uuid,
    actor_id        uuid,
    approved_by     uuid,
    idempotency_key text          CHECK (char_length(idempotency_key) BETWEEN 8 AND 100),
    request_hash    text,
    -- Waktu tulis, bukan awal transaksi: rekap shift memakai waktu, dan shift bisa dibuka sesudah transaksi ini mulai menunggu kunci.
    created_at      timestamptz   NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT fnb_deposit_movements_tenant_uq UNIQUE (tenant_id, id),
    CONSTRAINT fnb_deposit_movements_idem_uq   UNIQUE (tenant_id, idempotency_key),
    CONSTRAINT fnb_deposit_movements_sign_chk  CHECK ((kind IN ('RECEIVE', 'RETURN') AND amount > 0) OR (kind IN ('USE', 'REFUND', 'FORFEIT') AND amount < 0)),
    CONSTRAINT fnb_deposit_movements_money_chk CHECK ((kind IN ('RECEIVE', 'REFUND')) = (method_id IS NOT NULL) AND (method_id IS NULL) = (method IS NULL)),
    CONSTRAINT fnb_deposit_movements_shift_chk CHECK (shift_id IS NOT NULL OR kind = 'RETURN'),
    CONSTRAINT fnb_deposit_movements_sale_chk  CHECK (sale_id IS NOT NULL OR kind NOT IN ('USE', 'RETURN')),
    CONSTRAINT fnb_deposit_movements_res_fk    FOREIGN KEY (tenant_id, outlet_id, reservation_id) REFERENCES fnb_reservations (tenant_id, outlet_id, id) ON DELETE RESTRICT,
    CONSTRAINT fnb_deposit_movements_sale_fk   FOREIGN KEY (tenant_id, sale_id)     REFERENCES sales (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT fnb_deposit_movements_method_fk FOREIGN KEY (tenant_id, method_id)   REFERENCES payment_methods (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT fnb_deposit_movements_shift_fk  FOREIGN KEY (tenant_id, shift_id)    REFERENCES cash_shifts (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT fnb_deposit_movements_actor_fk  FOREIGN KEY (tenant_id, actor_id)    REFERENCES users (tenant_id, id) ON DELETE RESTRICT,
    CONSTRAINT fnb_deposit_movements_appr_fk   FOREIGN KEY (tenant_id, approved_by) REFERENCES users (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX fnb_deposit_movements_res_idx  ON fnb_deposit_movements (tenant_id, outlet_id, reservation_id, id);
CREATE INDEX fnb_deposit_movements_time_idx ON fnb_deposit_movements (tenant_id, outlet_id, created_at);
CREATE INDEX fnb_deposit_movements_sale_idx ON fnb_deposit_movements (tenant_id, sale_id) WHERE sale_id IS NOT NULL;

ALTER TABLE fnb_deposit_movements ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON fnb_deposit_movements USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
GRANT SELECT, INSERT ON fnb_deposit_movements TO aciraba_app;
REVOKE UPDATE, DELETE, TRUNCATE ON fnb_deposit_movements FROM aciraba_app; -- riwayat uang tidak bisa diubah

-- Hapus data penjualan: DP ikut dikosongkan seperti deposit member, karena nota dan shift yang mencatatnya hilang. Reservasi yang
-- belum datang tetap ada (tanpa DP); yang sudah datang ikut terhapus karena pesanannya bisa terhapus bersama notanya.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION danger_clear_sales(p_tenant uuid) RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE
    v jsonb := '{}';
    n bigint;
BEGIN
    PERFORM danger_guard(p_tenant);
    DELETE FROM fnb_deposit_movements WHERE tenant_id = p_tenant;              GET DIAGNOSTICS n = ROW_COUNT; v := v || jsonb_build_object('fnb_deposit_movements', n);
    DELETE FROM fnb_reservations WHERE tenant_id = p_tenant AND order_id IS NOT NULL;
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
CREATE OR REPLACE FUNCTION danger_reset_payment_methods(p_tenant uuid) RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE
    v      jsonb;
    v_cash uuid;
    n      bigint;
BEGIN
    PERFORM danger_guard(p_tenant);
    SELECT id INTO v_cash FROM payment_methods WHERE tenant_id = p_tenant AND kind = 'cash';
    IF v_cash IS NULL THEN
        RAISE EXCEPTION 'metode tunai tidak ditemukan' USING ERRCODE = 'P0001';
    END IF;
    v := danger_clear_sales(p_tenant) || danger_clear_purchasing(p_tenant);
    DELETE FROM erapay_methods WHERE tenant_id = p_tenant;
    DELETE FROM payment_methods WHERE tenant_id = p_tenant AND NOT is_system; GET DIAGNOSTICS n = ROW_COUNT;
    UPDATE payment_methods SET name = CASE kind WHEN 'cash' THEN 'Tunai' WHEN 'deposit' THEN 'Deposit Member' WHEN 'reservation' THEN 'DP Reservasi' ELSE 'Kredit Pemasok' END,
           fee_pct = 0, fee_flat = 0, fee_bearer = 'store', small_tx_limit = 0, small_tx_flat = 0, active = true
     WHERE tenant_id = p_tenant AND is_system;
    RETURN v || jsonb_build_object('payment_methods_deleted', n);
END
$$;
-- +goose StatementEnd

-- +goose Down

-- Data hilang permanen: reservasi, riwayat DP, dan aturan DP outlet. Nota yang memakai DP tetap ada dan tetap seimbang:
-- metodenya menjadi metode transfer biasa bernama "DP Reservasi".
-- Ditolak selama ada DP yang belum selesai: uang tamu itu tidak boleh hilang dari catatan.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM fnb_deposit_movements GROUP BY tenant_id, reservation_id HAVING sum(amount) > 0) THEN
        RAISE EXCEPTION 'masih ada DP reservasi yang belum selesai; kembalikan atau hanguskan dulu sebelum Down 00178';
    END IF;
END $$;
-- +goose StatementEnd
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
CREATE OR REPLACE FUNCTION danger_reset_payment_methods(p_tenant uuid) RETURNS jsonb
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS
$$
DECLARE
    v      jsonb;
    v_cash uuid;
    n      bigint;
BEGIN
    PERFORM danger_guard(p_tenant);
    SELECT id INTO v_cash FROM payment_methods WHERE tenant_id = p_tenant AND kind = 'cash';
    IF v_cash IS NULL THEN
        RAISE EXCEPTION 'metode tunai tidak ditemukan' USING ERRCODE = 'P0001';
    END IF;
    v := danger_clear_sales(p_tenant) || danger_clear_purchasing(p_tenant);
    DELETE FROM erapay_methods WHERE tenant_id = p_tenant;
    DELETE FROM payment_methods WHERE tenant_id = p_tenant AND NOT is_system; GET DIAGNOSTICS n = ROW_COUNT;
    UPDATE payment_methods SET name = CASE kind WHEN 'cash' THEN 'Tunai' WHEN 'deposit' THEN 'Deposit Member' ELSE 'Kredit Pemasok' END,
           fee_pct = 0, fee_flat = 0, fee_bearer = 'store', small_tx_limit = 0, small_tx_flat = 0, active = true
     WHERE tenant_id = p_tenant AND is_system;
    RETURN v || jsonb_build_object('payment_methods_deleted', n);
END
$$;
-- +goose StatementEnd
DROP TABLE fnb_deposit_movements;
DROP TABLE fnb_reservations;
DROP INDEX payment_methods_one_reservation_key;
ALTER TABLE payment_methods DROP CONSTRAINT payment_methods_kind_check, DROP CONSTRAINT payment_methods_system_kinds,
    DROP CONSTRAINT payment_methods_internal_no_fee, DROP CONSTRAINT payment_methods_internal_system;
ALTER TABLE sale_payments DROP CONSTRAINT sale_payments_method_check;
DELETE FROM payment_methods m WHERE kind = 'reservation' AND NOT EXISTS (SELECT 1 FROM sale_payments p WHERE p.tenant_id = m.tenant_id AND p.method_id = m.id);
UPDATE sale_payments SET method = 'transfer' WHERE method = 'reservation';
UPDATE payment_methods SET kind = 'transfer', is_system = false WHERE kind = 'reservation';
ALTER TABLE payment_methods
    ADD CONSTRAINT payment_methods_kind_check CHECK (kind IN ('cash', 'debit', 'credit_card', 'ewallet', 'transfer', 'deposit', 'supplier_credit')),
    ADD CONSTRAINT payment_methods_system_kinds CHECK (NOT is_system OR (kind IN ('cash', 'deposit', 'supplier_credit') AND active)),
    ADD CONSTRAINT payment_methods_internal_no_fee CHECK (kind NOT IN ('deposit', 'supplier_credit') OR (fee_pct = 0 AND fee_flat = 0 AND fee_bearer = 'store')),
    ADD CONSTRAINT payment_methods_internal_system CHECK (kind NOT IN ('deposit', 'supplier_credit') OR is_system);
ALTER TABLE sale_payments ADD CONSTRAINT sale_payments_method_check
    CHECK (method IN ('cash', 'debit', 'credit_card', 'ewallet', 'transfer', 'deposit')) NOT VALID;
ALTER TABLE outlets DROP COLUMN fnb_dp_policy;
