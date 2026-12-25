-- name: KitchenLines :many
-- Item yang masih urusan dapur: dikirim 24 jam terakhir, belum tersaji, dan (bila batal) belum dinyatakan diketahui dapur.
-- Pesanan asal ditelusuri ke ujung rantai merged_into: nomor, meja, dan status batalnya yang berlaku. Tanpa harga.
WITH RECURSIVE chain AS (
    SELECT o.id AS src, o.id AS cur, o.merged_into FROM fnb_orders o
    WHERE o.tenant_id = @tenant_id AND o.outlet_id = @outlet_id AND (o.status = 'open' OR o.closed_at > now() - interval '24 hours')
    UNION ALL
    SELECT c.src, p.id, p.merged_into FROM chain c JOIN fnb_orders p ON p.tenant_id = @tenant_id AND p.id = c.merged_into
)
SELECT l.id, l.order_id, l.batch_no, b.created_at AS sent_at, r.queue_no, r.service_type, r.label, coalesce(t.name, '')::text AS table_name,
       (r.status = 'cancelled' OR coalesce(s.status = 'void', false))::boolean AS cancelled,
       i.name, u.name AS unit_name, l.qty, l.note, l.options, coalesce(ls.status, 'new')::text AS status, ls.ready_at, st.id AS station_id
FROM chain c
JOIN fnb_orders r ON r.tenant_id = @tenant_id AND r.id = c.cur
JOIN fnb_order_batches b ON b.tenant_id = @tenant_id AND b.order_id = c.src AND b.created_at > now() - interval '24 hours'
JOIN fnb_order_lines l ON l.tenant_id = @tenant_id AND l.order_id = b.order_id AND l.batch_no = b.batch_no
JOIN items i ON i.tenant_id = @tenant_id AND i.id = l.item_id
JOIN units u ON u.tenant_id = @tenant_id AND u.id = l.unit_id
LEFT JOIN fnb_tables t ON t.tenant_id = @tenant_id AND t.id = r.table_id
LEFT JOIN sales s ON s.tenant_id = @tenant_id AND s.id = r.sale_id
LEFT JOIN fnb_order_line_status ls ON ls.tenant_id = @tenant_id AND ls.line_id = l.id
LEFT JOIN fnb_station_categories sc ON sc.tenant_id = @tenant_id AND sc.outlet_id = @outlet_id AND sc.category_id = i.category_id
LEFT JOIN fnb_stations st ON st.tenant_id = @tenant_id AND st.id = sc.station_id AND st.active
WHERE c.merged_into IS NULL AND coalesce(ls.status, 'new') NOT IN ('served', 'cancelled')
ORDER BY b.created_at, l.order_id, l.batch_no, l.position;

-- name: KitchenLineOrders :many
-- Baris milik outlet ini beserta batal/tidaknya pesanan ujung rantainya.
WITH RECURSIVE chain AS (
    SELECT l.id AS line_id, o.status, o.sale_id, o.merged_into
    FROM fnb_order_lines l JOIN fnb_orders o ON o.tenant_id = @tenant_id AND o.id = l.order_id
    WHERE l.tenant_id = @tenant_id AND l.id = ANY (@line_ids::uuid[]) AND o.outlet_id = @outlet_id
    UNION ALL
    SELECT c.line_id, p.status, p.sale_id, p.merged_into FROM chain c JOIN fnb_orders p ON p.tenant_id = @tenant_id AND p.id = c.merged_into
)
SELECT c.line_id, (c.status = 'cancelled' OR coalesce(s.status = 'void', false))::boolean AS cancelled
FROM chain c LEFT JOIN sales s ON s.tenant_id = @tenant_id AND s.id = c.sale_id
WHERE c.merged_into IS NULL;

-- name: KitchenSetStatus :execrows
-- Hanya baris yang statusnya masih from_status yang berubah: tekan ganda atau dua layar bersamaan tidak melompati langkah.
-- ORDER BY = urutan kunci tetap, jadi dua layar yang mengubah baris yang sama antre, bukan deadlock.
INSERT INTO fnb_order_line_status AS cur (tenant_id, line_id, status, started_at, updated_by)
SELECT @tenant_id, x.id, @to_status, CASE WHEN @to_status::text = 'cooking' THEN now() END, sqlc.narg('updated_by')::uuid
FROM unnest(@line_ids::uuid[]) AS x (id)
WHERE @from_status::text = 'new' OR EXISTS (SELECT 1 FROM fnb_order_line_status e WHERE e.tenant_id = @tenant_id AND e.line_id = x.id)
ORDER BY x.id
ON CONFLICT (tenant_id, line_id) DO UPDATE SET
    status     = excluded.status,
    started_at = CASE excluded.status WHEN 'new' THEN NULL ELSE coalesce(cur.started_at, excluded.started_at) END,
    ready_at   = CASE excluded.status WHEN 'ready' THEN coalesce(cur.ready_at, now()) WHEN 'served' THEN cur.ready_at WHEN 'cancelled' THEN cur.ready_at END,
    served_at  = CASE excluded.status WHEN 'served' THEN now() END,
    updated_at = now(),
    updated_by = excluded.updated_by
WHERE cur.status = @from_status;

-- name: KitchenStations :many
SELECT id, name, active FROM fnb_stations WHERE tenant_id = @tenant_id AND outlet_id = @outlet_id ORDER BY lower(name);

-- name: KitchenStationInsert :one
INSERT INTO fnb_stations (tenant_id, outlet_id, name) VALUES (@tenant_id, @outlet_id, @name) RETURNING id, name, active;

-- name: KitchenStationLock :one
SELECT name, active FROM fnb_stations WHERE tenant_id = @tenant_id AND outlet_id = @outlet_id AND id = @id FOR UPDATE;

-- name: KitchenStationUpdate :one
UPDATE fnb_stations SET name = @name, active = @active WHERE tenant_id = @tenant_id AND id = @id RETURNING id, name, active;

-- name: KitchenRoutes :many
-- Semua kategori beserta stasiunnya di outlet ini (NULL = belum diarahkan).
SELECT c.id AS category_id, c.name, sc.station_id
FROM categories c LEFT JOIN fnb_station_categories sc ON sc.tenant_id = c.tenant_id AND sc.outlet_id = @outlet_id AND sc.category_id = c.id
WHERE c.tenant_id = @tenant_id AND (c.active OR sc.station_id IS NOT NULL) ORDER BY lower(c.name);

-- name: KitchenCategoryName :one
SELECT name FROM categories WHERE tenant_id = @tenant_id AND id = @id;

-- name: KitchenRouteSet :exec
INSERT INTO fnb_station_categories (tenant_id, outlet_id, category_id, station_id) VALUES (@tenant_id, @outlet_id, @category_id, @station_id)
ON CONFLICT (tenant_id, outlet_id, category_id) DO UPDATE SET station_id = excluded.station_id;

-- name: KitchenRouteClear :exec
DELETE FROM fnb_station_categories WHERE tenant_id = @tenant_id AND outlet_id = @outlet_id AND category_id = @category_id;
