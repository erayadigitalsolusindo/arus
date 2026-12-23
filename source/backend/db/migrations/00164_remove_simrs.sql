-- +goose Up

-- Integrasi SIMRS batal: modul farmasi (resep, lot, pengeluaran), webhook stok, dan bucket depo RS dihapus dari ARUS.
-- TIDAK BISA DIBALIKKAN: isi tabel simrs_* dan stock_depo hilang permanen. Ledger dan saldo stok dipertahankan.

-- 1. Webhook stok.
DROP TRIGGER simrs_webhook_stok_trg ON stock_movements;
DROP FUNCTION simrs_webhook_stok();
DROP FUNCTION simrs_webhook_klaim(integer);
DROP FUNCTION simrs_webhook_tandai(bigint, text, text, timestamptz);
DROP FUNCTION simrs_webhook_ambil(uuid);
DROP FUNCTION simrs_webhook_simpan(uuid, text, text);
DROP FUNCTION simrs_webhook_hapus(uuid);
DROP FUNCTION simrs_webhook_ubah_url(uuid, text);
DROP FUNCTION simrs_webhook_rotasi(uuid, text);
DROP FUNCTION simrs_webhook_aktifkan(uuid);
DROP TABLE simrs_webhook_kirim;
DROP TABLE simrs_webhook;

-- 2. Modul farmasi.
ALTER TABLE stock_movements DROP COLUMN simrs_lot_id;
DROP TABLE simrs_resep_item;
DROP TABLE simrs_resep;
DROP TABLE simrs_issue_lines;
DROP TABLE simrs_issues;
DROP TABLE simrs_issue_counters;
DROP TABLE simrs_idempotency;
DROP TABLE simrs_lots;
DROP TABLE simrs_tenant;
DROP TABLE stock_depo;

-- 3. Pengeluaran resmi tetap di ledger sebagai penyesuaian (qty dan catatan nomor dokumen tidak berubah).
ALTER TABLE stock_movements DROP CONSTRAINT stock_movements_ref_type_check;
UPDATE stock_movements SET ref_type = 'ADJUSTMENT' WHERE ref_type IN ('ISSUE', 'ISSUE_VOID');
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_ref_type_check CHECK (ref_type IN (
  'OPENING', 'SALE', 'SALE_VOID', 'SALE_RETURN', 'PURCHASE', 'PURCHASE_RETURN', 'PURCHASE_VOID', 'OPNAME',
  'TRANSFER_OUT', 'TRANSFER_IN', 'UNIT_CONVERSION', 'ADJUSTMENT'));

-- 4. Stok di bucket depo digabung ke gudang outlet yang sama; saldo berjalan barang yang terkena dihitung ulang.
CREATE TEMP TABLE depo_keys ON COMMIT DROP AS
  SELECT DISTINCT tenant_id, outlet_id, item_id FROM stock_movements WHERE bucket NOT IN ('display', 'warehouse', 'returns');
UPDATE stock_movements SET bucket = 'warehouse' WHERE bucket NOT IN ('display', 'warehouse', 'returns');
UPDATE stock_movements m SET balance_after = x.bal
  FROM (SELECT s.id, sum(s.qty_delta) OVER (PARTITION BY s.tenant_id, s.outlet_id, s.item_id ORDER BY s.id) AS bal
          FROM stock_movements s JOIN depo_keys k USING (tenant_id, outlet_id, item_id) WHERE s.bucket = 'warehouse') x
 WHERE m.id = x.id AND m.balance_after <> x.bal;
INSERT INTO stock_balances (tenant_id, outlet_id, item_id, bucket, qty)
  SELECT tenant_id, outlet_id, item_id, 'warehouse', sum(qty) FROM stock_balances
   WHERE bucket NOT IN ('display', 'warehouse', 'returns') GROUP BY 1, 2, 3
  ON CONFLICT (tenant_id, outlet_id, item_id, bucket) DO UPDATE SET qty = stock_balances.qty + excluded.qty;
DELETE FROM stock_balances WHERE bucket NOT IN ('display', 'warehouse', 'returns');
UPDATE stock_counts SET bucket = 'warehouse' WHERE bucket NOT IN ('display', 'warehouse', 'returns');

-- Mutasi antar depo/gudang dalam satu outlet tidak lagi memindahkan apa pun: dokumennya dihapus, movement-nya (saling meniadakan) tetap.
CREATE TEMP TABLE depo_noop ON COMMIT DROP AS
  SELECT tenant_id, id FROM stock_transfers
   WHERE from_outlet_id = to_outlet_id AND from_bucket NOT IN ('display', 'returns') AND to_bucket NOT IN ('display', 'returns');
DELETE FROM stock_transfer_lines l USING depo_noop d WHERE l.tenant_id = d.tenant_id AND l.transfer_id = d.id;
DELETE FROM stock_transfers t USING depo_noop d WHERE t.tenant_id = d.tenant_id AND t.id = d.id;
UPDATE stock_transfers SET
    from_bucket = CASE WHEN from_bucket IN ('display', 'returns') THEN from_bucket ELSE 'warehouse' END,
    to_bucket   = CASE WHEN to_bucket   IN ('display', 'returns') THEN to_bucket   ELSE 'warehouse' END
 WHERE from_bucket NOT IN ('display', 'warehouse', 'returns') OR to_bucket NOT IN ('display', 'warehouse', 'returns');

ALTER TABLE stock_balances  DROP CONSTRAINT stock_balances_bucket_check,
    ADD CONSTRAINT stock_balances_bucket_check CHECK (bucket IN ('display', 'warehouse', 'returns'));
ALTER TABLE stock_movements DROP CONSTRAINT stock_movements_bucket_check,
    ADD CONSTRAINT stock_movements_bucket_check CHECK (bucket IN ('display', 'warehouse', 'returns'));
ALTER TABLE stock_counts    DROP CONSTRAINT stock_counts_bucket_check,
    ADD CONSTRAINT stock_counts_bucket_check CHECK (bucket IN ('display', 'warehouse', 'returns'));
ALTER TABLE stock_transfers DROP CONSTRAINT stock_transfers_from_bucket_check, DROP CONSTRAINT stock_transfers_to_bucket_check,
    ADD CONSTRAINT stock_transfers_from_bucket_check CHECK (from_bucket IN ('display', 'warehouse', 'returns')),
    ADD CONSTRAINT stock_transfers_to_bucket_check   CHECK (to_bucket   IN ('display', 'warehouse', 'returns'));

-- 5. Hak akses di role dan paket langganan.
UPDATE roles SET permissions = permissions - ARRAY['simrs_resep', 'stock_lots', 'stock_issue']
 WHERE permissions ?| ARRAY['simrs_resep', 'stock_lots', 'stock_issue'];
UPDATE plans SET modules = array_remove(array_remove(array_remove(modules, 'simrs_resep'), 'stock_lots'), 'stock_issue')
 WHERE modules && ARRAY['simrs_resep', 'stock_lots', 'stock_issue'];

-- +goose Down
-- Tidak dapat dibalikkan: data sudah dibuang. Pulihkan dari cadangan DB bila perlu.
SELECT 1;
