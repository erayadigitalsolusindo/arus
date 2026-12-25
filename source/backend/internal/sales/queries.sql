-- name: SalesOutletInfo :one
SELECT code, name, tax_store_pct, tax_gov_pct, active, timezone, fnb_enabled, service_pct, service_taxable, service_takeaway,
       (now() AT TIME ZONE timezone)::date AS local_day
FROM outlets WHERE tenant_id = $1 AND id = $2;

-- name: SalesItemsForPricing :many
-- Data harga/stok semua barang dalam satu nota (satu kueri). outlet_price NULL = pakai harga default.
SELECT i.id, i.sku, i.name, i.kind, i.active, i.sell_below_cost, i.allow_negative_stock, coalesce(oc.avg_cost, i.avg_cost)::numeric AS avg_cost, i.sell_price,
       i.unit_id, u.name AS unit_name, op.sell_price AS outlet_price,
       coalesce(sb.qty, 0)::numeric AS stock_display,
       i.owner_id, coalesce(ow.commission_pct, 0)::numeric AS owner_commission_pct,
       EXISTS (SELECT 1 FROM fnb_sold_out so WHERE so.tenant_id = i.tenant_id AND so.outlet_id = @outlet_id AND so.item_id = i.id) AS sold_out
FROM items i
JOIN units u ON u.tenant_id = i.tenant_id AND u.id = i.unit_id
LEFT JOIN item_owners ow ON ow.tenant_id = i.tenant_id AND ow.id = i.owner_id
LEFT JOIN item_outlet_prices op ON op.tenant_id = i.tenant_id AND op.item_id = i.id AND op.outlet_id = @outlet_id
LEFT JOIN item_outlet_costs oc ON oc.tenant_id = i.tenant_id AND oc.item_id = i.id AND oc.outlet_id = @outlet_id
LEFT JOIN stock_balances sb ON sb.tenant_id = i.tenant_id AND sb.outlet_id = @outlet_id AND sb.item_id = i.id AND sb.bucket = 'display'
WHERE i.tenant_id = @tenant_id AND i.id = ANY(@ids::uuid[]);

-- name: SalesTiers :many
-- Tier grosir default (outlet_id NULL) dan milik outlet ini untuk barang-barang nota.
SELECT item_id, outlet_id, min_qty, price FROM item_wholesale_tiers
WHERE tenant_id = @tenant_id AND item_id = ANY(@ids::uuid[]) AND (outlet_id IS NULL OR outlet_id = @outlet_id)
ORDER BY item_id, outlet_id NULLS FIRST, min_qty;

-- name: SalesAltUnits :many
SELECT iu.item_id, iu.unit_id, u.name AS unit_name, iu.factor, iu.sell_price
FROM item_units iu
JOIN units u ON u.tenant_id = iu.tenant_id AND u.id = iu.unit_id
WHERE iu.tenant_id = @tenant_id AND iu.item_id = ANY(@ids::uuid[]);

-- name: SalesNextNo :one
INSERT INTO sale_counters (tenant_id, outlet_id, day, last_no) VALUES (@tenant_id, @outlet_id, @day, 1)
ON CONFLICT (tenant_id, outlet_id, day) DO UPDATE SET last_no = sale_counters.last_no + 1
RETURNING last_no;

-- name: SalesInsert :one
-- DO NOTHING pada kunci idempotensi: pengiriman ulang tidak membuat nota ganda (pemanggil lalu membaca nota lama).
INSERT INTO sales (tenant_id, outlet_id, doc_no, idempotency_key, request_hash, cashier_id, approved_by, note, subtotal, discount,
                   tax_store_pct, tax_gov_pct, tax_store, tax_gov, service_pct, service_taxable, service_charge, other_cost, total, paid, change, surcharge, receivable,
                   member_id, points_earned, points_redeemed, redeem_amount, salesperson_id, erapay_pending)
VALUES (@tenant_id, @outlet_id, @doc_no, @idempotency_key, @request_hash, sqlc.narg('cashier_id'), sqlc.narg('approved_by'), @note, @subtotal, @discount,
        @tax_store_pct, @tax_gov_pct, @tax_store, @tax_gov, @service_pct, @service_taxable, @service_charge, @other_cost, @total, @paid, @change, @surcharge, @receivable,
        sqlc.narg('member_id'), @points_earned, @points_redeemed, @redeem_amount, sqlc.narg('salesperson_id'), @erapay_pending)
ON CONFLICT (tenant_id, idempotency_key) DO NOTHING
RETURNING id, created_at;

-- name: SalesByIdemKey :one
SELECT id, request_hash FROM sales WHERE tenant_id = $1 AND idempotency_key = $2;

-- name: SalesLineInsert :exec
INSERT INTO sale_lines (tenant_id, sale_id, position, item_id, sku, name, unit_id, unit_name, factor, qty, unit_price,
                        unit_cost, discount, line_total, note, list_price, price_override, owner_id, commission, owner_share, options)
VALUES (@tenant_id, @sale_id, @position, @item_id, @sku, @name, @unit_id, @unit_name, @factor, @qty, @unit_price,
        @unit_cost, @discount, @line_total, @note, @list_price, @price_override, sqlc.narg('owner_id'), @commission, @owner_share, @options);

-- name: SalesPaymentInsert :exec
INSERT INTO sale_payments (tenant_id, sale_id, position, method, method_id, method_name, amount, ref_no, fee_pct, fee_flat, fee_amount, fee_bearer, payer)
VALUES (@tenant_id, @sale_id, @position, @method, @method_id, @method_name, @amount, @ref_no, @fee_pct, @fee_flat, @fee_amount, @fee_bearer, @payer);

-- name: SalesPaymentMethodByID :one
SELECT id, name, kind, active, fee_pct, fee_flat, fee_bearer, small_tx_limit, small_tx_flat FROM payment_methods WHERE tenant_id = $1 AND id = $2;

-- name: SalesPaymentMethodByKind :one
-- Pemanggil lama yang hanya mengirim jenis dasar: pakai metode aktif tertua berjenis itu (Tunai bawaan lebih dulu).
SELECT id, name, kind, active, fee_pct, fee_flat, fee_bearer, small_tx_limit, small_tx_flat FROM payment_methods
WHERE tenant_id = $1 AND kind = $2 AND active
ORDER BY is_system DESC, created_at, id LIMIT 1;

-- name: SalesGet :one
SELECT s.id, s.outlet_id, s.doc_no, s.status, s.note, s.subtotal, s.discount, s.tax_store_pct, s.tax_gov_pct,
       s.tax_store, s.tax_gov, s.service_pct, s.service_taxable, s.service_charge, s.other_cost, s.total, s.paid, s.change, s.surcharge, s.receivable, s.created_at,
       s.cashier_id, coalesce(u.name, '')::text AS cashier_name, coalesce(ap.name, '')::text AS approver_name,
       s.member_id, coalesce(mb.code, '')::text AS member_code, coalesce(mb.name, '')::text AS member_name,
       s.points_earned, s.points_redeemed, s.redeem_amount,
       s.salesperson_id, coalesce(sp.name, '')::text AS salesperson_name,
       s.erapay_pending,
       s.revision, s.root_id, s.supersedes_id, s.superseded_by, coalesce(s.void_reason, '')::text AS void_reason,
       coalesce(s.revision_reason, '')::text AS revision_reason,
       -- Nota split bill ditautkan lewat fnb_order_line_payments; hanya yang terakhir juga menjadi sale_id pesanan.
       coalesce((SELECT o.queue_no FROM fnb_orders o WHERE o.tenant_id = s.tenant_id AND o.sale_id = s.id),
                (SELECT o.queue_no FROM fnb_order_line_payments p JOIN fnb_orders o ON o.tenant_id = p.tenant_id AND o.id = p.order_id
                 WHERE p.tenant_id = s.tenant_id AND p.sale_id = s.id LIMIT 1), 0)::int AS queue_no
FROM sales s LEFT JOIN salespeople sp ON sp.tenant_id = s.tenant_id AND sp.id = s.salesperson_id
LEFT JOIN users u ON u.tenant_id = s.tenant_id AND u.id = s.cashier_id
LEFT JOIN members mb ON mb.tenant_id = s.tenant_id AND mb.id = s.member_id
LEFT JOIN users ap ON ap.tenant_id = s.tenant_id AND ap.id = s.approved_by
WHERE s.tenant_id = $1 AND s.id = $2;

-- name: SalesLines :many
SELECT item_id, sku, name, unit_id, unit_name, factor, qty, unit_price, unit_cost, discount, line_total, note, list_price, price_override, options
FROM sale_lines WHERE tenant_id = $1 AND sale_id = $2 ORDER BY position;

-- name: SalesPayments :many
-- gateway_ref = ID pembayaran EraPay (sama dengan partnerReferenceNo di DOKU); ref_no pada pembayaran EraPay berisi id charge ARUS.
-- Join lewat PK charge (ref_no bukan UUID untuk metode lain → CASE melindungi cast).
SELECT p.method, p.method_id, p.method_name, p.amount, p.ref_no, p.fee_pct, p.fee_amount, p.fee_bearer, p.payer,
       coalesce(c.erapay_payment_id, '')::text AS gateway_ref, coalesce(c.gateway, '')::text AS gateway,
       (CASE WHEN c.pay_amount > c.amount THEN c.pay_amount - c.amount ELSE 0 END)::numeric AS unique_code
FROM sale_payments p
LEFT JOIN erapay_charges c ON c.tenant_id = p.tenant_id AND c.sale_id = p.sale_id
  AND c.id = (CASE WHEN p.ref_no ~ '^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$' THEN p.ref_no::uuid END)
WHERE p.tenant_id = $1 AND p.sale_id = $2 ORDER BY p.position;

-- name: SalesSalespersonState :one
SELECT active, name FROM salespeople WHERE tenant_id = $1 AND id = $2;

-- name: SalesList :many
SELECT s.id, s.doc_no, s.status, s.total, s.surcharge, s.receivable, s.paid, s.created_at,
       coalesce(u.name, '')::text AS cashier_name,
       coalesce(mb.name, '')::text AS member_name,
       (SELECT count(*) FROM sale_lines l WHERE l.tenant_id = s.tenant_id AND l.sale_id = s.id)::int AS line_count,
       -- Per METODE (id + nama sekarang + jenis). Tunai dihitung bersih (diterima - kembalian); metode lain apa adanya.
       coalesce((SELECT jsonb_agg(jsonb_build_object('id', m.method_id, 'name', m.name, 'kind', m.method, 'amount', m.amt) ORDER BY (m.method <> 'cash'), m.name)
                 -- amt = uang yang masuk lewat metode itu: termasuk biaya yang ditagihkan ke pelanggan (fee_bearer = customer).
                 FROM (SELECT p.method_id, pm.name, p.method, sum(p.amount) + coalesce(sum(p.fee_amount) FILTER (WHERE p.fee_bearer = 'customer'), 0) - CASE WHEN p.method = 'cash' THEN s.change ELSE 0 END AS amt
                       FROM sale_payments p JOIN payment_methods pm ON pm.tenant_id = p.tenant_id AND pm.id = p.method_id
                       WHERE p.tenant_id = s.tenant_id AND p.sale_id = s.id GROUP BY p.method_id, pm.name, p.method) m), '[]'::jsonb)::text AS pay_amounts
FROM sales s
JOIN outlets o ON o.tenant_id = s.tenant_id AND o.id = s.outlet_id
LEFT JOIN users u ON u.tenant_id = s.tenant_id AND u.id = s.cashier_id
LEFT JOIN members mb ON mb.tenant_id = s.tenant_id AND mb.id = s.member_id
WHERE s.tenant_id = @tenant_id AND s.outlet_id = @outlet_id
  AND s.status <> 'superseded'
  AND (@all_cashiers::bool OR s.cashier_id = @cashier_id)
  AND s.created_at >= @from_at::timestamptz AND s.created_at < @to_at::timestamptz
  AND (@q::text = '' OR s.doc_no ILIKE '%' || @q::text || '%')
ORDER BY s.created_at DESC, s.doc_no DESC
LIMIT 500;

-- name: SalesVoucherInsert :exec
INSERT INTO sale_vouchers (tenant_id, sale_id, voucher_id, position, code, name, kind, value, amount)
VALUES (@tenant_id, @sale_id, @voucher_id, @position, @code, @name, @kind, @value, @amount);

-- name: SalesVouchers :many
SELECT code, name, kind, value, amount FROM sale_vouchers
WHERE tenant_id = @tenant_id AND sale_id = @sale_id ORDER BY position;

-- name: SalesListAll :many
-- Daftar penjualan lintas kasir untuk pemegang sales_list.view: satu atau beberapa outlet (outlet_ids = yang boleh diakses
-- pemanggil), semua kasir. Keyset: urut (created_at, id) menurun, @has_cursor + (cursor_at, cursor_id) = halaman berikutnya.
-- Nilai HPP (cost) selalu dibaca; yang memutuskan dikirim ke klien adalah service (izin sales_cost).
-- Pencarian: by_ids = kandidat dari sale_search_ids (00052, indeks trigram di bawah RLS) dan q dikosongkan; q tetap dipakai
-- bila kandidat melebihi db.SearchCap. Berlaku sama untuk tiga query ringkasan di bawah.
SELECT s.id, s.doc_no, s.status, s.created_at, s.revision, s.outlet_id, o.code AS outlet_code, o.name AS outlet_name,
       coalesce(u.name, '')::text AS cashier_name,
       coalesce(mb.name, '')::text AS member_name,
       coalesce(sp.name, '')::text AS salesperson_name,
       s.subtotal, s.discount, s.tax_store, s.tax_gov, s.service_charge, s.other_cost, s.total, s.change, s.receivable,
       s.points_earned, s.points_redeemed, s.redeem_amount,
       lc.line_count, lc.line_discount, lc.cost, lc.override_count,
       vc.voucher_amount, vc.voucher_codes,
       coalesce((SELECT string_agg(m.method || ':' || m.amt::text, ',' ORDER BY m.method)
                 FROM (SELECT p.method, sum(p.amount) - CASE WHEN p.method = 'cash' THEN s.change ELSE 0 END AS amt
                       FROM sale_payments p WHERE p.tenant_id = s.tenant_id AND p.sale_id = s.id GROUP BY p.method) m), '')::text AS pay_amounts
FROM sales s
JOIN outlets o ON o.tenant_id = s.tenant_id AND o.id = s.outlet_id
LEFT JOIN users u ON u.tenant_id = s.tenant_id AND u.id = s.cashier_id
LEFT JOIN members mb ON mb.tenant_id = s.tenant_id AND mb.id = s.member_id
LEFT JOIN salespeople sp ON sp.tenant_id = s.tenant_id AND sp.id = s.salesperson_id
CROSS JOIN LATERAL (
    SELECT count(*)::int AS line_count,
           coalesce(sum(l.discount), 0)::numeric AS line_discount,
           coalesce(sum(l.unit_cost * l.qty), 0)::numeric AS cost,
           count(*) FILTER (WHERE l.price_override)::int AS override_count
    FROM sale_lines l WHERE l.tenant_id = s.tenant_id AND l.sale_id = s.id
) lc
CROSS JOIN LATERAL (
    SELECT coalesce(sum(v.amount), 0)::numeric AS voucher_amount,
           coalesce(string_agg(v.code, ',' ORDER BY v.position), '')::text AS voucher_codes
    FROM sale_vouchers v WHERE v.tenant_id = s.tenant_id AND v.sale_id = s.id
) vc
WHERE s.tenant_id = @tenant_id AND s.outlet_id = ANY(@outlet_ids::uuid[]) AND s.status <> 'superseded'
  AND (s.created_at AT TIME ZONE o.timezone)::date BETWEEN @from_day::date AND @to_day::date
  AND (@status::text = '' OR s.status = @status::text)
  AND (@cashier_id::uuid = '00000000-0000-0000-0000-000000000000' OR s.cashier_id = @cashier_id::uuid)
  AND (@method::text = '' OR EXISTS (SELECT 1 FROM sale_payments p WHERE p.tenant_id = s.tenant_id AND p.sale_id = s.id AND p.method = @method::text))
  AND (@q::text = '' OR s.doc_no ILIKE '%' || @q::text || '%' OR mb.name ILIKE '%' || @q::text || '%'
       OR mb.code ILIKE '%' || @q::text || '%' OR u.name ILIKE '%' || @q::text || '%')
  AND (NOT @by_ids::bool OR s.id = ANY(@ids::uuid[]))
  AND (NOT @has_cursor::bool OR (s.created_at, s.id) < (@cursor_at::timestamptz, @cursor_id::uuid))
ORDER BY s.created_at DESC, s.id DESC
LIMIT @page_limit;

-- name: SalesListAllSummary :one
-- Ringkasan atas SELURUH hasil filter (bukan hanya halaman yang tampil). Uang hanya dari nota berstatus completed.
SELECT count(*)::int AS sale_count,
       (count(*) FILTER (WHERE s.status = 'completed'))::int AS completed_count,
       coalesce(sum(s.total) FILTER (WHERE s.status = 'completed'), 0)::numeric AS total,
       coalesce(sum(s.receivable) FILTER (WHERE s.status = 'completed'), 0)::numeric AS receivable,
       coalesce(sum(s.discount + lc.line_discount) FILTER (WHERE s.status = 'completed'), 0)::numeric AS discount,
       coalesce(sum(lc.cost) FILTER (WHERE s.status = 'completed'), 0)::numeric AS cost,
       coalesce(sum(s.subtotal - s.discount) FILTER (WHERE s.status = 'completed'), 0)::numeric AS net_sales
FROM sales s
JOIN outlets o ON o.tenant_id = s.tenant_id AND o.id = s.outlet_id
LEFT JOIN members mb ON mb.tenant_id = s.tenant_id AND mb.id = s.member_id
LEFT JOIN users u ON u.tenant_id = s.tenant_id AND u.id = s.cashier_id
CROSS JOIN LATERAL (
    SELECT coalesce(sum(l.discount), 0)::numeric AS line_discount,
           coalesce(sum(l.unit_cost * l.qty), 0)::numeric AS cost
    FROM sale_lines l WHERE l.tenant_id = s.tenant_id AND l.sale_id = s.id
) lc
WHERE s.tenant_id = @tenant_id AND s.outlet_id = ANY(@outlet_ids::uuid[]) AND s.status <> 'superseded'
  AND (s.created_at AT TIME ZONE o.timezone)::date BETWEEN @from_day::date AND @to_day::date
  AND (@status::text = '' OR s.status = @status::text)
  AND (@cashier_id::uuid = '00000000-0000-0000-0000-000000000000' OR s.cashier_id = @cashier_id::uuid)
  AND (@method::text = '' OR EXISTS (SELECT 1 FROM sale_payments p WHERE p.tenant_id = s.tenant_id AND p.sale_id = s.id AND p.method = @method::text))
  AND (@q::text = '' OR s.doc_no ILIKE '%' || @q::text || '%' OR mb.name ILIKE '%' || @q::text || '%'
       OR mb.code ILIKE '%' || @q::text || '%' OR u.name ILIKE '%' || @q::text || '%')
  AND (NOT @by_ids::bool OR s.id = ANY(@ids::uuid[]));

-- name: SalesListAllMethodTotals :many
-- Jumlah per metode bayar (tunai bersih dari kembalian) untuk nota completed pada filter yang sama.
SELECT m.method::text AS method, sum(m.amt)::numeric AS amount
FROM sales s
JOIN outlets o ON o.tenant_id = s.tenant_id AND o.id = s.outlet_id
LEFT JOIN members mb ON mb.tenant_id = s.tenant_id AND mb.id = s.member_id
LEFT JOIN users u ON u.tenant_id = s.tenant_id AND u.id = s.cashier_id
CROSS JOIN LATERAL (
    SELECT p.method, sum(p.amount) - CASE WHEN p.method = 'cash' THEN s.change ELSE 0 END AS amt
    FROM sale_payments p WHERE p.tenant_id = s.tenant_id AND p.sale_id = s.id GROUP BY p.method
) m
WHERE s.tenant_id = @tenant_id AND s.outlet_id = ANY(@outlet_ids::uuid[]) AND s.status = 'completed'
  AND (s.created_at AT TIME ZONE o.timezone)::date BETWEEN @from_day::date AND @to_day::date
  AND (@cashier_id::uuid = '00000000-0000-0000-0000-000000000000' OR s.cashier_id = @cashier_id::uuid)
  AND (@method::text = '' OR EXISTS (SELECT 1 FROM sale_payments p WHERE p.tenant_id = s.tenant_id AND p.sale_id = s.id AND p.method = @method::text))
  AND (@q::text = '' OR s.doc_no ILIKE '%' || @q::text || '%' OR mb.name ILIKE '%' || @q::text || '%'
       OR mb.code ILIKE '%' || @q::text || '%' OR u.name ILIKE '%' || @q::text || '%')
  AND (NOT @by_ids::bool OR s.id = ANY(@ids::uuid[]))
GROUP BY m.method
ORDER BY m.method;

-- name: SalesListAllMethodBreakdown :many
-- Seperti SalesListAllMethodTotals tetapi per METODE (master), bukan per jenis: QRIS dan GoPay terpisah.
-- Nama = nama metode saat ini (nota lama yang metodenya diganti nama ikut dikelompokkan di bawah nama baru).
SELECT m.method_id::uuid AS method_id, pm.name::text AS name, pm.kind::text AS kind, sum(m.amt)::numeric AS amount, sum(m.fee)::numeric AS fee, sum(m.surcharge)::numeric AS surcharge
FROM sales s
JOIN outlets o ON o.tenant_id = s.tenant_id AND o.id = s.outlet_id
LEFT JOIN members mb ON mb.tenant_id = s.tenant_id AND mb.id = s.member_id
LEFT JOIN users u ON u.tenant_id = s.tenant_id AND u.id = s.cashier_id
CROSS JOIN LATERAL (
    SELECT p.method_id, sum(p.amount) - CASE WHEN p.method = 'cash' THEN s.change ELSE 0 END AS amt, coalesce(sum(p.fee_amount) FILTER (WHERE p.fee_bearer = 'store'), 0) AS fee,
           coalesce(sum(p.fee_amount) FILTER (WHERE p.fee_bearer = 'customer'), 0) AS surcharge
    FROM sale_payments p WHERE p.tenant_id = s.tenant_id AND p.sale_id = s.id GROUP BY p.method_id, p.method
) m
JOIN payment_methods pm ON pm.tenant_id = s.tenant_id AND pm.id = m.method_id
WHERE s.tenant_id = @tenant_id AND s.outlet_id = ANY(@outlet_ids::uuid[]) AND s.status = 'completed'
  AND (s.created_at AT TIME ZONE o.timezone)::date BETWEEN @from_day::date AND @to_day::date
  AND (@cashier_id::uuid = '00000000-0000-0000-0000-000000000000' OR s.cashier_id = @cashier_id::uuid)
  AND (@method::text = '' OR EXISTS (SELECT 1 FROM sale_payments p WHERE p.tenant_id = s.tenant_id AND p.sale_id = s.id AND p.method = @method::text))
  AND (@q::text = '' OR s.doc_no ILIKE '%' || @q::text || '%' OR mb.name ILIKE '%' || @q::text || '%'
       OR mb.code ILIKE '%' || @q::text || '%' OR u.name ILIKE '%' || @q::text || '%')
  AND (NOT @by_ids::bool OR s.id = ANY(@ids::uuid[]))
GROUP BY m.method_id, pm.name, pm.kind
ORDER BY (pm.kind = 'cash') DESC, lower(pm.name);

-- name: SalesStockMovements :many
-- sale_ids = seluruh versi nota (asli + revisi): pembalikan stok nota lama ikut tampil di nota revisinya.
-- Gerakan stok yang ditimbulkan satu nota (jual, pembatalan, retur). Satuan = satuan dasar barang.
SELECT m.id, m.created_at, m.ref_type, m.bucket, m.qty_delta, m.balance_after, m.item_id,
       i.sku, i.name, un.name AS unit_name, coalesce(u.name, '')::text AS actor_name
FROM stock_movements m
JOIN items i ON i.tenant_id = m.tenant_id AND i.id = m.item_id
JOIN units un ON un.tenant_id = i.tenant_id AND un.id = i.unit_id
LEFT JOIN users u ON u.tenant_id = m.tenant_id AND u.id = m.actor_id
WHERE m.tenant_id = @tenant_id AND m.ref_id = ANY(@sale_ids::uuid[]) AND m.ref_type IN ('SALE', 'SALE_VOID', 'SALE_RETURN')
ORDER BY m.id;

-- name: SalesAuditEvents :many
-- Riwayat audit satu nota (buat, ubah harga/potongan disetujui PIN; edit/void nanti ikut tercatat di sini).
SELECT action, actor_name, details, created_at FROM audit_log
WHERE tenant_id = @tenant_id AND entity = 'sale' AND entity_id = ANY(@sale_ids::text[])
ORDER BY id;

-- name: SalesCostInsert :exec
INSERT INTO sale_costs (tenant_id, sale_id, position, name, amount)
VALUES (@tenant_id, @sale_id, @position, @name, @amount);

-- name: SalesCosts :many
SELECT name, amount FROM sale_costs WHERE tenant_id = @tenant_id AND sale_id = @sale_id ORDER BY position;

-- name: SalesLockForEdit :one
-- Mengunci satu nota untuk edit/batal sekaligus membaca konteks aturannya: hari lokal nota, hari ini (zona waktu outlet),
-- dan batas hari edit tenant (diatur operator platform).
SELECT s.id, s.outlet_id, s.doc_no, s.status, s.cashier_id, s.created_at, s.revision, s.root_id, s.note,
       s.member_id, s.salesperson_id, s.total, s.service_pct, s.service_taxable,
       (s.created_at AT TIME ZONE o.timezone)::date AS local_day,
       (now() AT TIME ZONE o.timezone)::date AS today,
       t.sale_edit_window_days
FROM sales s
JOIN outlets o ON o.tenant_id = s.tenant_id AND o.id = s.outlet_id
JOIN tenants t ON t.id = s.tenant_id
WHERE s.tenant_id = @tenant_id AND s.id = @id
FOR UPDATE OF s;

-- name: SaleHasReturns :one
SELECT EXISTS (SELECT 1 FROM sales_returns WHERE tenant_id = @tenant_id AND sale_id = @sale_id AND status = 'completed');

-- name: SalesLinesForReverse :many
-- Baris nota + jenis barang, untuk membalik stok (hanya barang berstok yang menggerakkan stok).
SELECT l.item_id, l.factor, l.qty, i.kind
FROM sale_lines l JOIN items i ON i.tenant_id = l.tenant_id AND i.id = l.item_id
WHERE l.tenant_id = @tenant_id AND l.sale_id = @sale_id ORDER BY l.position;

-- name: SalesVoucherIDs :many
SELECT voucher_id FROM sale_vouchers WHERE tenant_id = @tenant_id AND sale_id = @sale_id ORDER BY position;

-- name: SalesInsertRevision :one
-- Revisi nota (hasil edit): sama dengan SalesInsert + tautan ke nota yang digantikan. created_at dibawa dari nota asli
-- (tanggal bisnis tidak bergeser), revised_at = saat edit.
INSERT INTO sales (tenant_id, outlet_id, doc_no, idempotency_key, request_hash, cashier_id, approved_by, note, subtotal, discount,
                   tax_store_pct, tax_gov_pct, tax_store, tax_gov, service_pct, service_taxable, service_charge, other_cost, total, paid, change, surcharge, receivable,
                   member_id, points_earned, points_redeemed, redeem_amount, salesperson_id, erapay_pending,
                   created_at, root_id, revision, supersedes_id, revision_reason, revised_at, revised_by)
VALUES (@tenant_id, @outlet_id, @doc_no, @idempotency_key, @request_hash, sqlc.narg('cashier_id'), sqlc.narg('approved_by'), @note, @subtotal, @discount,
        @tax_store_pct, @tax_gov_pct, @tax_store, @tax_gov, @service_pct, @service_taxable, @service_charge, @other_cost, @total, @paid, @change, @surcharge, @receivable,
        sqlc.narg('member_id'), @points_earned, @points_redeemed, @redeem_amount, sqlc.narg('salesperson_id'), @erapay_pending,
        @created_at, @root_id, @revision, @supersedes_id, @revision_reason, now(), @revised_by)
ON CONFLICT (tenant_id, idempotency_key) DO NOTHING
RETURNING id, created_at;

-- name: SalesMarkSuperseded :execrows
UPDATE sales SET status = 'superseded', superseded_by = @superseded_by
WHERE tenant_id = @tenant_id AND id = @id AND status = 'completed';

-- name: SalesMarkVoid :execrows
UPDATE sales SET status = 'void', void_reason = @reason, voided_at = now(), voided_by = sqlc.narg('voided_by'), erapay_pending = false
WHERE tenant_id = @tenant_id AND id = @id AND status = 'completed';

-- name: SalesClearEraPayPending :execrows
-- Rekonsiliasi EraPay: pembayaran ternyata lunas → hapus penanda "perlu dicek EraPay".
UPDATE sales SET erapay_pending = false
WHERE tenant_id = @tenant_id AND id = @id AND erapay_pending;

-- name: SalesRevisionChain :many
-- Seluruh versi satu nota (asli + revisi), urut revisi.
SELECT id, doc_no, revision, status, created_at, revised_at, total, revision_reason, void_reason
FROM sales WHERE tenant_id = @tenant_id AND coalesce(root_id, id) = @root_id ORDER BY revision;

-- name: FnbOrderOutlet :one
-- FOR SHARE antre dengan outlet.Service.Update: mode tidak bisa dimatikan di sela pembuatan pesanan.
SELECT active, fnb_enabled, (now() AT TIME ZONE timezone)::date AS local_day
FROM outlets WHERE tenant_id = $1 AND id = $2 FOR SHARE;

-- name: FnbOrderNextNo :one
INSERT INTO fnb_order_counters (tenant_id, outlet_id, day, last_no) VALUES (@tenant_id, @outlet_id, @day, 1)
ON CONFLICT (tenant_id, outlet_id, day) DO UPDATE SET last_no = fnb_order_counters.last_no + 1
RETURNING last_no;

-- name: FnbOrderInsert :one
INSERT INTO fnb_orders (tenant_id, outlet_id, day, queue_no, service_type, label, table_id)
VALUES (@tenant_id, @outlet_id, @day, @queue_no, @service_type, @label, sqlc.narg('table_id'))
RETURNING id;

-- name: FnbOrderInsertPaid :one
-- Jualan langsung di outlet Mode Restoran: pesanan yang langsung lunas, supaya sampai ke dapur dan punya nomor antrean.
-- Meja yang sudah tidak ada dikosongkan: pembayaran tidak digagalkan karenanya.
INSERT INTO fnb_orders (tenant_id, outlet_id, day, queue_no, service_type, table_id, status, sale_id, closed_at)
VALUES (@tenant_id, @outlet_id, @day, @queue_no, @service_type,
        (SELECT t.id FROM fnb_tables t WHERE t.tenant_id = @tenant_id AND t.outlet_id = @outlet_id AND t.id = sqlc.narg('table_id') AND t.active),
        'paid', @sale_id, now())
RETURNING id;

-- name: FnbOrderLock :one
SELECT id, day, queue_no, service_type, label, status, table_id, split FROM fnb_orders WHERE tenant_id = @tenant_id AND outlet_id = @outlet_id AND id = @id FOR UPDATE;

-- name: FnbOrderLockPair :many
-- Selalu dikunci urut id: gabung silang A→B dan B→A antre, bukan deadlock.
SELECT id, day, queue_no, label, status, table_id, merged_into
FROM fnb_orders WHERE tenant_id = @tenant_id AND outlet_id = @outlet_id AND id = ANY (@ids::uuid[]) ORDER BY id FOR UPDATE;

-- name: FnbTableLock :one
-- Mengunci meja: semua yang akan menempati atau mengarsipkannya antre, jadi FnbTableOccupied sesudahnya pasti terbaru.
SELECT name, active FROM fnb_tables WHERE tenant_id = @tenant_id AND outlet_id = @outlet_id AND id = @id FOR NO KEY UPDATE;

-- name: FnbTableOccupied :one
SELECT EXISTS (SELECT 1 FROM fnb_orders WHERE tenant_id = @tenant_id AND table_id = @table_id::uuid AND status = 'open');

-- name: FnbOrderMove :one
-- Mengembalikan nama meja lama ('' = tadinya tanpa meja).
UPDATE fnb_orders o SET table_id = @table_id::uuid WHERE o.tenant_id = @tenant_id AND o.id = @id
RETURNING (SELECT coalesce((SELECT t.name FROM fnb_orders old JOIN fnb_tables t ON t.tenant_id = old.tenant_id AND t.id = old.table_id
                            WHERE old.tenant_id = o.tenant_id AND old.id = o.id), ''))::text AS from_table;

-- name: FnbOrderMerge :exec
UPDATE fnb_orders SET status = 'merged', merged_into = @into_id::uuid, closed_at = now() WHERE tenant_id = @tenant_id AND id = @id;

-- name: FnbOrderGet :one
SELECT o.id, o.day, o.queue_no, o.service_type, o.label, o.status, o.sale_id, coalesce(o.cancel_reason, '')::text AS cancel_reason, o.created_at,
       o.table_id, coalesce(t.name, '')::text AS table_name, o.merged_into, o.split
FROM fnb_orders o LEFT JOIN fnb_tables t ON t.tenant_id = o.tenant_id AND t.id = o.table_id
WHERE o.tenant_id = @tenant_id AND o.outlet_id = @outlet_id AND o.id = @id;

-- name: FnbOrdersOpen :many
SELECT o.id, o.day, o.queue_no, o.service_type, o.label, o.created_at, o.table_id, coalesce(t.name, '')::text AS table_name, o.split
FROM fnb_orders o LEFT JOIN fnb_tables t ON t.tenant_id = o.tenant_id AND t.id = o.table_id
WHERE o.tenant_id = @tenant_id AND o.outlet_id = @outlet_id AND o.status = 'open'
ORDER BY o.created_at, o.id;

-- name: FnbOrderLines :many
-- Isi beberapa pesanan sekaligus, termasuk pesanan yang digabung ke dalamnya (berantai). root_id = pesanan yang diminta.
-- qty = yang masih berlaku (dipesan dikurangi batal item; 0 = batal seluruhnya). paid_* = bagiannya yang sudah dibayar lewat split bill.
-- Urutannya tidak berubah saat pesanan ditutup: hash bayar memakai urutan ini.
WITH RECURSIVE parts AS (
    SELECT o.id AS root_id, o.id, o.closed_at FROM fnb_orders o WHERE o.tenant_id = @tenant_id AND o.id = ANY (@order_ids::uuid[])
    UNION ALL
    SELECT p.root_id, c.id, c.closed_at FROM parts p JOIN fnb_orders c ON c.tenant_id = @tenant_id AND c.merged_into = p.id
)
SELECT p.root_id, l.id, l.order_id, l.batch_no, l.item_id, l.unit_id, (l.qty - coalesce(c.qty, 0))::numeric AS qty, l.note, l.options, i.name,
       coalesce(iu.factor, 1)::numeric AS factor,
       coalesce(pd.qty, 0)::numeric AS paid_qty, coalesce(pd.amount, 0)::numeric AS paid_amount, coalesce(pd.exact, 0)::numeric AS paid_exact,
       coalesce(pd.unit_price, 0)::numeric AS paid_price
FROM parts p
JOIN fnb_order_lines l ON l.tenant_id = @tenant_id AND l.order_id = p.id
JOIN items i ON i.tenant_id = l.tenant_id AND i.id = l.item_id
LEFT JOIN item_units iu ON iu.tenant_id = l.tenant_id AND iu.item_id = l.item_id AND iu.unit_id = l.unit_id
LEFT JOIN LATERAL (SELECT sum(x.qty) AS qty FROM fnb_order_line_cancels x WHERE x.tenant_id = l.tenant_id AND x.line_id = l.id) c ON true
LEFT JOIN LATERAL (SELECT sum(y.qty) AS qty, sum(y.amount) AS amount, sum(y.exact) AS exact, max(y.unit_price) AS unit_price
                   FROM fnb_order_line_payments y JOIN sales s ON s.tenant_id = y.tenant_id AND s.id = y.sale_id AND s.status = 'completed'
                   WHERE y.tenant_id = l.tenant_id AND y.line_id = l.id) pd ON true
ORDER BY p.root_id, (l.order_id = p.root_id) DESC, p.closed_at, l.order_id, l.batch_no, l.position;

-- name: FnbOrderBatchByKey :one
SELECT order_id, request_hash FROM fnb_order_batches WHERE tenant_id = $1 AND idempotency_key = $2;

-- name: FnbOrderBatchInsert :execrows
INSERT INTO fnb_order_batches (tenant_id, order_id, batch_no, idempotency_key, request_hash, created_by, created_at)
VALUES (@tenant_id, @order_id, @batch_no, @idempotency_key, @request_hash, sqlc.narg('created_by'), coalesce(sqlc.narg('created_at')::timestamptz, now()))
ON CONFLICT (tenant_id, idempotency_key) DO NOTHING;

-- name: FnbOrderLineInsert :exec
INSERT INTO fnb_order_lines (tenant_id, order_id, batch_no, position, item_id, unit_id, qty, note, options)
VALUES (@tenant_id, @order_id, @batch_no, @position, @item_id, @unit_id, @qty, @note, @options);

-- name: FnbCancelByKey :one
SELECT request_hash FROM fnb_order_line_cancels WHERE tenant_id = $1 AND idempotency_key = $2;

-- name: FnbCancelInsert :execrows
INSERT INTO fnb_order_line_cancels (tenant_id, line_id, qty, reason, idempotency_key, request_hash, cancelled_by, approved_by)
VALUES (@tenant_id, @line_id, @qty, @reason, @idempotency_key, @request_hash, sqlc.narg('cancelled_by'), @approved_by)
ON CONFLICT (tenant_id, idempotency_key) DO NOTHING;

-- name: FnbCancels :many
SELECT c.line_id, i.name, c.qty, c.reason, c.created_at, coalesce(u.name, '')::text AS cancelled_by, ap.name AS approved_by
FROM fnb_order_line_cancels c
JOIN fnb_order_lines l ON l.tenant_id = c.tenant_id AND l.id = c.line_id
JOIN items i ON i.tenant_id = c.tenant_id AND i.id = l.item_id
JOIN users ap ON ap.tenant_id = c.tenant_id AND ap.id = c.approved_by
LEFT JOIN users u ON u.tenant_id = c.tenant_id AND u.id = c.cancelled_by
WHERE c.tenant_id = @tenant_id AND c.line_id = ANY (@line_ids::uuid[]) ORDER BY c.created_at, c.id;

-- name: FnbOrderMarkPaid :exec
UPDATE fnb_orders SET status = 'paid', sale_id = @sale_id, closed_at = now() WHERE tenant_id = @tenant_id AND id = @id;

-- name: FnbOrderCancel :exec
UPDATE fnb_orders SET status = 'cancelled', cancel_reason = @reason, closed_at = now() WHERE tenant_id = @tenant_id AND id = @id;

-- name: FnbOrderMoveSale :exec
-- Nota diedit = revisi baru: pesanan menunjuk nota yang berlaku.
UPDATE fnb_orders SET sale_id = @new_sale_id WHERE tenant_id = @tenant_id AND sale_id = @old_sale_id;

-- name: FnbOrderSetSplit :exec
UPDATE fnb_orders SET split = @split WHERE tenant_id = @tenant_id AND id = @id;

-- name: FnbLinePaymentInsert :exec
INSERT INTO fnb_order_line_payments (tenant_id, order_id, line_id, sale_id, sale_position, payer, payer_no, qty, unit_price, amount, exact)
VALUES (@tenant_id, @order_id, @line_id, @sale_id, @sale_position, @payer, @payer_no, @qty, @unit_price, @amount, @exact);

-- name: FnbOrderPaidSales :many
-- Nota split bill yang berlaku per pesanan, terlama dulu, beserta nama pembayarnya.
SELECT p.order_id, s.id, s.doc_no, s.created_at, s.subtotal, s.discount, s.service_charge, s.tax_store, s.tax_gov, s.total,
       s.service_pct, s.service_taxable, s.tax_store_pct, s.tax_gov_pct, p.payers::text[] AS payers
FROM (SELECT x.order_id, x.sale_id, array_agg(DISTINCT x.payer) FILTER (WHERE x.payer <> '') AS payers
      FROM fnb_order_line_payments x WHERE x.tenant_id = @tenant_id AND x.order_id = ANY (@order_ids::uuid[]) GROUP BY x.order_id, x.sale_id) p
JOIN sales s ON s.tenant_id = @tenant_id AND s.id = p.sale_id AND s.status = 'completed'
ORDER BY p.order_id, s.created_at, s.id;

-- name: FnbSaleShares :many
-- Bagian per nama di satu nota split bill, urut nama lalu baris nota.
SELECT payer, sale_position, qty, amount FROM fnb_order_line_payments WHERE tenant_id = @tenant_id AND sale_id = @sale_id ORDER BY payer_no, sale_position;

-- name: SaleIsSplit :one
SELECT EXISTS (SELECT 1 FROM fnb_order_line_payments WHERE tenant_id = @tenant_id AND sale_id = @sale_id);

-- name: FnbTableReserved :one
-- Meja ditahan reservasi lain di sekitar waktu itu (batasnya di reservations.go).
SELECT EXISTS (SELECT 1 FROM fnb_reservations WHERE tenant_id = @tenant_id AND table_id = @table_id::uuid AND status = 'booked' AND id <> @except_id
               AND reserved_at > @after::timestamptz AND reserved_at < @before::timestamptz);

-- name: FnbReservationInsert :one
INSERT INTO fnb_reservations (tenant_id, outlet_id, name, phone, guests, reserved_at, table_id, note, idempotency_key, request_hash, created_by)
VALUES (@tenant_id, @outlet_id, @name, @phone, @guests, @reserved_at, sqlc.narg('table_id'), @note, @idempotency_key, @request_hash, sqlc.narg('created_by'))
ON CONFLICT (tenant_id, idempotency_key) DO NOTHING RETURNING id;

-- name: FnbReservationByKey :one
SELECT id, request_hash FROM fnb_reservations WHERE tenant_id = $1 AND idempotency_key = $2;

-- name: FnbReservationLock :one
SELECT * FROM fnb_reservations WHERE tenant_id = @tenant_id AND outlet_id = @outlet_id AND id = @id FOR UPDATE;

-- name: FnbReservationUpdate :exec
UPDATE fnb_reservations SET name = @name, phone = @phone, guests = @guests, reserved_at = @reserved_at, table_id = sqlc.narg('table_id'), note = @note
WHERE tenant_id = @tenant_id AND id = @id;

-- name: FnbReservationArrive :exec
UPDATE fnb_reservations SET status = 'arrived', order_id = @order_id::uuid, table_id = sqlc.narg('table_id') WHERE tenant_id = @tenant_id AND id = @id;

-- name: FnbReservationClose :exec
UPDATE fnb_reservations SET status = @status WHERE tenant_id = @tenant_id AND id = @id;

-- name: FnbReservations :many
-- only_id terisi = satu reservasi; selain itu semua pada [t0, t1), atau (unsettled) yang lewat sebelum t0 tetapi DP-nya belum selesai.
SELECT r.id, r.name, r.phone, r.guests, r.reserved_at, r.table_id, coalesce(t.name, '')::text AS table_name, r.note, r.status, r.order_id,
       coalesce(d.balance, 0)::numeric AS balance, coalesce(u.name, '')::text AS created_by
FROM fnb_reservations r
LEFT JOIN fnb_tables t ON t.tenant_id = r.tenant_id AND t.id = r.table_id
LEFT JOIN users u ON u.tenant_id = r.tenant_id AND u.id = r.created_by
LEFT JOIN LATERAL (SELECT sum(m.amount) AS balance FROM fnb_deposit_movements m
                   WHERE m.tenant_id = r.tenant_id AND m.outlet_id = r.outlet_id AND m.reservation_id = r.id) d ON true
WHERE r.tenant_id = @tenant_id AND r.outlet_id = @outlet_id
  AND CASE WHEN sqlc.narg('only_id')::uuid IS NOT NULL THEN r.id = sqlc.narg('only_id')::uuid
           WHEN @unsettled::bool THEN r.reserved_at < @t0::timestamptz AND d.balance > 0
           ELSE r.reserved_at >= @t0::timestamptz AND r.reserved_at < @t1::timestamptz END
ORDER BY r.reserved_at, r.id;

-- name: FnbOrderFinalStatus :many
-- Status pesanan yang sekarang memuat tiap pesanan (mengikuti gabung meja).
WITH RECURSIVE up AS (
    SELECT x.id AS start_id, x.status, x.merged_into FROM fnb_orders x WHERE x.tenant_id = @tenant_id AND x.id = ANY (@order_ids::uuid[])
    UNION ALL
    SELECT up.start_id, x.status, x.merged_into FROM up JOIN fnb_orders x ON x.tenant_id = @tenant_id AND x.id = up.merged_into
)
SELECT start_id, status FROM up WHERE merged_into IS NULL;

-- name: FnbReservationMoves :many
SELECT m.reservation_id, m.kind, m.amount, m.created_at, coalesce(p.name, '')::text AS method, m.ref_no, coalesce(u.name, '')::text AS actor,
       coalesce(ap.name, '')::text AS approver, coalesce(s.doc_no, '')::text AS sale_doc_no
FROM fnb_deposit_movements m
LEFT JOIN payment_methods p ON p.tenant_id = m.tenant_id AND p.id = m.method_id
LEFT JOIN users u  ON u.tenant_id = m.tenant_id AND u.id = m.actor_id
LEFT JOIN users ap ON ap.tenant_id = m.tenant_id AND ap.id = m.approved_by
LEFT JOIN sales s  ON s.tenant_id = m.tenant_id AND s.id = m.sale_id
WHERE m.tenant_id = @tenant_id AND m.outlet_id = @outlet_id AND m.reservation_id = ANY (@reservation_ids::uuid[]) ORDER BY m.id;

-- name: FnbOrderDeposits :many
-- DP yang masih bisa dipakai per pesanan, termasuk dari pesanan yang digabung ke dalamnya (berantai).
WITH RECURSIVE parts AS (
    SELECT o.id AS root_id, o.id FROM fnb_orders o WHERE o.tenant_id = @tenant_id AND o.id = ANY (@order_ids::uuid[])
    UNION ALL
    SELECT p.root_id, c.id FROM parts p JOIN fnb_orders c ON c.tenant_id = @tenant_id AND c.merged_into = p.id
)
SELECT p.root_id, sum(m.amount)::numeric AS amount
FROM parts p
JOIN fnb_reservations r ON r.tenant_id = @tenant_id AND r.order_id = p.id
JOIN fnb_deposit_movements m ON m.tenant_id = r.tenant_id AND m.outlet_id = r.outlet_id AND m.reservation_id = r.id
GROUP BY p.root_id HAVING sum(m.amount) > 0;

-- name: FnbReservationLockByOrder :many
-- Hanya mengunci; saldonya dibaca pernyataan berikutnya supaya memuat hasil transaksi yang baru saja ditunggu.
WITH RECURSIVE parts AS (
    SELECT o.id FROM fnb_orders o WHERE o.tenant_id = @tenant_id AND o.id = @order_id
    UNION ALL
    SELECT c.id FROM parts p JOIN fnb_orders c ON c.tenant_id = @tenant_id AND c.merged_into = p.id
)
SELECT r.id FROM fnb_reservations r WHERE r.tenant_id = @tenant_id AND r.order_id IN (SELECT id FROM parts) ORDER BY r.id FOR UPDATE;

-- name: FnbReservationLockBySale :many
SELECT r.id FROM fnb_reservations r
WHERE r.tenant_id = @tenant_id AND r.id IN (SELECT m.reservation_id FROM fnb_deposit_movements m WHERE m.tenant_id = @tenant_id AND m.sale_id = @sale_id::uuid)
ORDER BY r.id FOR UPDATE;

-- name: FnbDepositBalances :many
-- balance = saldo DP; used = yang sedang dipakai nota sale_id. Reservasinya sudah dikunci pemanggil.
SELECT r.id, r.outlet_id, coalesce(sum(m.amount), 0)::numeric AS balance,
       coalesce(-sum(m.amount) FILTER (WHERE m.kind IN ('USE', 'RETURN') AND m.sale_id = sqlc.narg('sale_id')::uuid), 0)::numeric AS used
FROM fnb_reservations r
LEFT JOIN fnb_deposit_movements m ON m.tenant_id = r.tenant_id AND m.outlet_id = r.outlet_id AND m.reservation_id = r.id
WHERE r.tenant_id = @tenant_id AND r.id = ANY (@ids::uuid[]) GROUP BY r.id, r.outlet_id, r.created_at ORDER BY r.created_at, r.id;

-- name: FnbDepositByKey :one
SELECT reservation_id, request_hash FROM fnb_deposit_movements WHERE tenant_id = $1 AND idempotency_key = $2;

-- name: FnbDepositInsert :execrows
-- Shift = shift terbuka pelakunya di outlet itu; tanpa shift hanya RETURN yang lolos (CHECK).
INSERT INTO fnb_deposit_movements (tenant_id, outlet_id, reservation_id, kind, amount, balance_after, sale_id, method, method_id, ref_no, shift_id, actor_id,
                                   approved_by, idempotency_key, request_hash)
VALUES (@tenant_id, @outlet_id, @reservation_id, @kind, @amount, @balance_after, sqlc.narg('sale_id'), sqlc.narg('method'), sqlc.narg('method_id'), @ref_no,
        (SELECT c.id FROM cash_shifts c WHERE c.tenant_id = @tenant_id AND c.outlet_id = @outlet_id AND c.user_id = sqlc.narg('actor_id')::uuid AND c.status = 'open'),
        sqlc.narg('actor_id'), sqlc.narg('approved_by'), sqlc.narg('idempotency_key'), sqlc.narg('request_hash'))
ON CONFLICT (tenant_id, idempotency_key) DO NOTHING;

-- name: FnbDepositRefundBySale :one
SELECT coalesce(-sum(amount), 0)::numeric FROM fnb_deposit_movements WHERE tenant_id = @tenant_id AND sale_id = @sale_id::uuid AND kind = 'REFUND';

-- name: SaleUsesDeposit :one
SELECT EXISTS (SELECT 1 FROM sale_payments WHERE tenant_id = @tenant_id AND sale_id = @sale_id AND method = 'reservation');
