-- Ringkasan transaksi satu outlet satu hari untuk jurnal harian ke IAS. Nota void/superseded tidak dihitung.

-- name: IasOutletWindow :one
SELECT o.name, o.active,
       ((sqlc.arg(day)::date)::timestamp AT TIME ZONE o.timezone)::timestamptz AS t0,
       ((((sqlc.arg(day)::date) + 1)::timestamp) AT TIME ZONE o.timezone)::timestamptz AS t1,
       (now() AT TIME ZONE o.timezone)::date AS today
FROM outlets o WHERE o.tenant_id = sqlc.arg(tenant_id) AND o.id = sqlc.arg(outlet_id);

-- name: IasSalesTotals :one
SELECT count(*)::bigint AS n,
       coalesce(sum(subtotal - discount), 0)::numeric(18,2) AS revenue,
       coalesce(sum(tax_store + tax_gov), 0)::numeric(18,2) AS tax,
       coalesce(sum(service_charge), 0)::numeric(18,2) AS service,
       coalesce(sum(other_cost), 0)::numeric(18,2) AS other_cost,
       coalesce(sum(change), 0)::numeric(18,2) AS change_given
FROM sales
WHERE tenant_id = $1 AND outlet_id = $2 AND status = 'completed' AND created_at >= $3 AND created_at < $4;

-- name: IasSalesPayments :many
SELECT m.id AS method_id, m.name, m.kind,
       coalesce(sum(p.amount), 0)::numeric(18,2) AS amount,
       coalesce(sum(p.fee_amount), 0)::numeric(18,2) AS fee,
       coalesce(sum(CASE WHEN p.fee_bearer = 'customer' THEN p.fee_amount ELSE 0 END), 0)::numeric(18,2) AS surcharge
FROM sale_payments p
JOIN sales s ON s.tenant_id = p.tenant_id AND s.id = p.sale_id
JOIN payment_methods m ON m.tenant_id = p.tenant_id AND m.id = p.method_id
WHERE s.tenant_id = $1 AND s.outlet_id = $2 AND s.status = 'completed' AND s.created_at >= $3 AND s.created_at < $4
GROUP BY m.id, m.name, m.kind ORDER BY m.name;

-- name: IasSalesReceivable :one
SELECT coalesce(sum(receivable), 0)::numeric(18,2) FROM sales
WHERE tenant_id = $1 AND outlet_id = $2 AND status = 'completed' AND created_at >= $3 AND created_at < $4;

-- name: IasSalesCogs :one
SELECT coalesce(sum(l.unit_cost * l.qty), 0)::numeric(18,2)
FROM sale_lines l JOIN sales s ON s.tenant_id = l.tenant_id AND s.id = l.sale_id
WHERE s.tenant_id = $1 AND s.outlet_id = $2 AND s.status = 'completed' AND s.created_at >= $3 AND s.created_at < $4
  AND l.owner_id IS NULL; -- barang titipan bukan persediaan/HPP toko

-- name: IasSalesConsigned :one
-- Barang titipan: komisi toko dan bagian pemilik (hutang konsinyasi) dari baris nota.
SELECT coalesce(sum(l.commission), 0)::numeric(18,2) AS commission, coalesce(sum(l.owner_share), 0)::numeric(18,2) AS share
FROM sale_lines l JOIN sales s ON s.tenant_id = l.tenant_id AND s.id = l.sale_id
WHERE s.tenant_id = $1 AND s.outlet_id = $2 AND s.status = 'completed' AND s.created_at >= $3 AND s.created_at < $4
  AND l.owner_id IS NOT NULL;

-- name: IasOwnerPayouts :many
SELECT m.id AS method_id, m.name, count(*)::bigint AS n, coalesce(sum(p.amount), 0)::numeric(18,2) AS amount
FROM owner_payouts p JOIN payment_methods m ON m.tenant_id = p.tenant_id AND m.id = p.method_id
WHERE p.tenant_id = $1 AND p.outlet_id = $2 AND p.created_at >= $3 AND p.created_at < $4
GROUP BY m.id, m.name ORDER BY m.name;

-- name: IasCashMethod :one
SELECT id, name FROM payment_methods WHERE tenant_id = $1 AND kind = 'cash' LIMIT 1;

-- name: IasSalesReturnTotals :one
SELECT count(*)::bigint AS n,
       coalesce(sum(subtotal - discount), 0)::numeric(18,2) AS revenue,
       coalesce(sum(tax_amount), 0)::numeric(18,2) AS tax,
       coalesce(sum(service_charge), 0)::numeric(18,2) AS service,
       coalesce(sum(receivable_cut), 0)::numeric(18,2) AS receivable_cut
FROM sales_returns WHERE tenant_id = $1 AND outlet_id = $2 AND status = 'completed' AND return_date = $3;

-- name: IasSalesReturnRefunds :many
SELECT m.id AS method_id, m.name, coalesce(sum(r.refund), 0)::numeric(18,2) AS amount
FROM sales_returns r JOIN payment_methods m ON m.tenant_id = r.tenant_id AND m.id = r.refund_method_id
WHERE r.tenant_id = $1 AND r.outlet_id = $2 AND r.status = 'completed' AND r.return_date = $3 AND r.refund > 0
GROUP BY m.id, m.name ORDER BY m.name;

-- name: IasSalesReturnCost :one
SELECT coalesce(sum(l.unit_cost * l.qty), 0)::numeric(18,2)
FROM sales_return_lines l JOIN sales_returns r ON r.tenant_id = l.tenant_id AND r.id = l.return_id
JOIN sale_lines sl ON sl.tenant_id = r.tenant_id AND sl.sale_id = r.sale_id AND sl.position = l.sale_position
WHERE r.tenant_id = $1 AND r.outlet_id = $2 AND r.status = 'completed' AND r.return_date = $3 AND sl.owner_id IS NULL;

-- name: IasSalesReturnConsigned :one
-- Retur barang titipan: komisi dibalik proporsional terhadap nilai retur (value - discount) dari komisi baris nota asli.
SELECT coalesce(sum(x.comm), 0)::numeric(18,2) AS commission, coalesce(sum(x.net - x.comm), 0)::numeric(18,2) AS share
FROM (
  SELECT l.value - l.discount AS net,
         CASE WHEN sl.line_total > 0 THEN round((l.value - l.discount) * sl.commission / sl.line_total, 2) ELSE 0 END AS comm
  FROM sales_return_lines l JOIN sales_returns r ON r.tenant_id = l.tenant_id AND r.id = l.return_id
  JOIN sale_lines sl ON sl.tenant_id = r.tenant_id AND sl.sale_id = r.sale_id AND sl.position = l.sale_position
  WHERE r.tenant_id = $1 AND r.outlet_id = $2 AND r.status = 'completed' AND r.return_date = $3 AND sl.owner_id IS NOT NULL
) x;

-- name: IasPurchaseTotals :one
SELECT count(*)::bigint AS n,
       coalesce(sum(subtotal + other_cost), 0)::numeric(18,2) AS inventory,
       coalesce(sum(tax_amount), 0)::numeric(18,2) AS tax,
       coalesce(sum(total) FILTER (WHERE payment_type = 'credit'), 0)::numeric(18,2) AS credit_total,
       coalesce(sum(total) FILTER (WHERE payment_type = 'cash'), 0)::numeric(18,2) AS cash_total
FROM purchases WHERE tenant_id = $1 AND outlet_id = $2 AND status = 'completed' AND purchase_date = $3;

-- name: IasPurchaseReturnTotals :one
SELECT count(*)::bigint AS n,
       coalesce(sum(subtotal), 0)::numeric(18,2) AS subtotal,
       coalesce(sum(tax_amount), 0)::numeric(18,2) AS tax,
       coalesce(sum(payable_cut), 0)::numeric(18,2) AS payable_cut
FROM purchase_returns WHERE tenant_id = $1 AND outlet_id = $2 AND status = 'completed' AND return_date = $3;

-- name: IasPurchaseReturnRefunds :many
SELECT m.id AS method_id, m.name, coalesce(sum(r.refund), 0)::numeric(18,2) AS amount
FROM purchase_returns r JOIN payment_methods m ON m.tenant_id = r.tenant_id AND m.id = r.refund_method_id
WHERE r.tenant_id = $1 AND r.outlet_id = $2 AND r.status = 'completed' AND r.return_date = $3 AND r.refund > 0
GROUP BY m.id, m.name ORDER BY m.name;

-- name: IasPurchaseReturnCost :one
SELECT coalesce(sum(l.unit_cost * l.qty), 0)::numeric(18,2)
FROM purchase_return_lines l JOIN purchase_returns r ON r.tenant_id = l.tenant_id AND r.id = l.return_id
WHERE r.tenant_id = $1 AND r.outlet_id = $2 AND r.status = 'completed' AND r.return_date = $3;

-- name: IasReceivablePayments :many
SELECT m.id AS method_id, m.name, count(*)::bigint AS n,
       coalesce(sum(p.amount), 0)::numeric(18,2) AS amount,
       coalesce(sum(p.fee_amount), 0)::numeric(18,2) AS fee,
       coalesce(sum(CASE WHEN p.fee_bearer = 'customer' THEN p.fee_amount ELSE 0 END), 0)::numeric(18,2) AS surcharge
FROM receivable_payments p JOIN payment_methods m ON m.tenant_id = p.tenant_id AND m.id = p.method_id
WHERE p.tenant_id = $1 AND p.outlet_id = $2 AND p.created_at >= $3 AND p.created_at < $4
GROUP BY m.id, m.name ORDER BY m.name;

-- name: IasPayablePayments :many
SELECT m.id AS method_id, m.name, count(*)::bigint AS n, coalesce(sum(p.amount), 0)::numeric(18,2) AS amount
FROM payable_payments p JOIN payment_methods m ON m.tenant_id = p.tenant_id AND m.id = p.method_id
WHERE p.tenant_id = $1 AND p.outlet_id = $2 AND p.created_at >= $3 AND p.created_at < $4
GROUP BY m.id, m.name ORDER BY m.name;

-- name: IasDepositMoves :many
SELECT m.id AS method_id, m.name, d.kind, count(*)::bigint AS n, coalesce(sum(d.amount), 0)::numeric(18,2) AS amount
FROM member_deposit_movements d JOIN payment_methods m ON m.tenant_id = d.tenant_id AND m.id = d.method_id
WHERE d.tenant_id = $1 AND d.outlet_id = $2 AND d.kind IN ('TOPUP', 'WITHDRAW') AND d.created_at >= $3 AND d.created_at < $4
GROUP BY m.id, m.name, d.kind ORDER BY m.name, d.kind;

-- name: IasSupplierCashOuts :many
SELECT m.id AS method_id, m.name, count(*)::bigint AS n, coalesce(sum(-d.amount), 0)::numeric(18,2) AS amount
FROM supplier_credit_movements d JOIN payment_methods m ON m.tenant_id = d.tenant_id AND m.id = d.method_id
WHERE d.tenant_id = $1 AND d.outlet_id = $2 AND d.kind = 'CASH_OUT' AND d.created_at >= $3 AND d.created_at < $4
GROUP BY m.id, m.name ORDER BY m.name;

-- name: IasStockCountTotals :one
-- shortcut: pemilik titipan dibaca dari master saat ini, bukan snapshot; simpan di stock_count_lines bila pemilik barang sering diganti.
SELECT count(DISTINCT c.id)::bigint AS n, coalesce(sum(l.diff * coalesce(l.unit_cost, 0)), 0)::numeric(18,2) AS value
FROM stock_counts c JOIN stock_count_lines l ON l.tenant_id = c.tenant_id AND l.count_id = c.id
JOIN items i ON i.tenant_id = l.tenant_id AND i.id = l.item_id AND i.owner_id IS NULL -- barang titipan bukan persediaan toko
WHERE c.tenant_id = $1 AND c.outlet_id = $2 AND c.status = 'completed' AND c.completed_at >= $3 AND c.completed_at < $4
  AND l.diff IS NOT NULL AND l.diff <> 0;

-- name: IasTransfersOut :many
-- Mutasi antar outlet yang diterima hari itu, dari sisi pengirim, per perusahaan IAS penerima. Nilai dibulatkan per baris supaya
-- angka pengirim dan penerima selalu sama. n_short = dokumen yang diterima kurang.
SELECT c.id AS company_id, c.name AS company_name, x.n, x.n_short, x.value, x.short
FROM (
    SELECT ias_outlet_company(t.tenant_id, t.to_outlet_id, @day::date) AS company_id, count(DISTINCT t.id)::bigint AS n,
           count(DISTINCT t.id) FILTER (WHERE l.qty_received < l.qty_sent)::bigint AS n_short,
           coalesce(sum(round(l.qty_received * l.unit_cost, 2)), 0)::numeric(18,2) AS value,
           coalesce(sum(round((l.qty_sent - l.qty_received) * l.unit_cost, 2)), 0)::numeric(18,2) AS short
    FROM stock_transfers t
    JOIN stock_transfer_lines l ON l.tenant_id = t.tenant_id AND l.transfer_id = t.id
    JOIN items i ON i.tenant_id = l.tenant_id AND i.id = l.item_id AND i.owner_id IS NULL
    WHERE t.tenant_id = @tenant_id AND t.from_outlet_id = @outlet_id AND t.to_outlet_id <> t.from_outlet_id AND t.status = 'received'
      AND t.received_at >= @t0::timestamptz AND t.received_at < @t1::timestamptz
    GROUP BY 1) x
JOIN ias_companies c ON c.tenant_id = @tenant_id AND c.id = x.company_id
ORDER BY c.name, c.id;

-- name: IasTransfersIn :many
-- Sisi penerima, per perusahaan IAS pengirim.
SELECT c.id AS company_id, c.name AS company_name, x.n, x.value
FROM (
    SELECT ias_outlet_company(t.tenant_id, t.from_outlet_id, @day::date) AS company_id, count(DISTINCT t.id)::bigint AS n,
           coalesce(sum(round(l.qty_received * l.unit_cost, 2)), 0)::numeric(18,2) AS value
    FROM stock_transfers t
    JOIN stock_transfer_lines l ON l.tenant_id = t.tenant_id AND l.transfer_id = t.id
    JOIN items i ON i.tenant_id = l.tenant_id AND i.id = l.item_id AND i.owner_id IS NULL
    WHERE t.tenant_id = @tenant_id AND t.to_outlet_id = @outlet_id AND t.to_outlet_id <> t.from_outlet_id AND t.status = 'received'
      AND t.received_at >= @t0::timestamptz AND t.received_at < @t1::timestamptz
    GROUP BY 1) x
JOIN ias_companies c ON c.tenant_id = @tenant_id AND c.id = x.company_id
ORDER BY c.name, c.id;

-- name: IasShiftVariances :many
SELECT m.id AS method_id, m.name, count(DISTINCT s.id)::bigint AS n,
       coalesce(sum(GREATEST(c.diff, 0)), 0)::numeric(18,2) AS over_amount,
       coalesce(sum(GREATEST(-c.diff, 0)), 0)::numeric(18,2) AS short_amount
FROM cash_shift_counts c
JOIN cash_shifts s ON s.tenant_id = c.tenant_id AND s.id = c.shift_id
JOIN payment_methods m ON m.tenant_id = c.tenant_id AND m.id = c.method_id
WHERE s.tenant_id = $1 AND s.outlet_id = $2 AND s.status = 'closed' AND s.closed_at >= $3 AND s.closed_at < $4 AND c.diff <> 0
GROUP BY m.id, m.name ORDER BY m.name;

-- name: IasReservationMoves :many
-- DP reservasi yang memindahkan uang atau hangus. Pemakaiannya di nota sudah ada di IasSalesPayments.
SELECT d.kind, m.id AS method_id, coalesce(m.name, '')::text AS name, count(*)::bigint AS n, sum(d.amount)::numeric(18,2) AS amount
FROM fnb_deposit_movements d LEFT JOIN payment_methods m ON m.tenant_id = d.tenant_id AND m.id = d.method_id
WHERE d.tenant_id = $1 AND d.outlet_id = $2 AND d.kind IN ('RECEIVE', 'REFUND', 'FORFEIT') AND d.created_at >= $3 AND d.created_at < $4
GROUP BY d.kind, m.id, m.name ORDER BY d.kind, m.name;

-- name: IasReservationMethod :one
SELECT id FROM payment_methods WHERE tenant_id = $1 AND kind = 'reservation';
