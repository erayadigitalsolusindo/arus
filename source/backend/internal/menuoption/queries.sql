-- name: OptionGroupList :many
SELECT g.id, g.name, g.min_select, g.max_select, g.active,
       (SELECT count(*) FROM item_option_groups ig WHERE ig.tenant_id = g.tenant_id AND ig.group_id = g.id)::int AS item_count
FROM option_groups g WHERE g.tenant_id = @tenant_id
ORDER BY lower(g.name), g.id;

-- name: OptionGroupLock :one
SELECT id, name, min_select, max_select, active FROM option_groups WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: OptionGroupCount :one
SELECT count(*)::int FROM option_groups WHERE tenant_id = @tenant_id;

-- name: OptionGroupInsert :one
INSERT INTO option_groups (tenant_id, name, min_select, max_select) VALUES (@tenant_id, @name, @min_select, @max_select) RETURNING id;

-- name: OptionGroupUpdate :exec
UPDATE option_groups SET name = @name, min_select = @min_select, max_select = @max_select WHERE tenant_id = @tenant_id AND id = @id;

-- name: OptionGroupSetActive :one
UPDATE option_groups SET active = @active WHERE tenant_id = @tenant_id AND id = @id RETURNING name;

-- name: OptionChoiceList :many
SELECT id, group_id, name, price, active FROM option_choices
WHERE tenant_id = @tenant_id AND group_id = ANY(@group_ids::uuid[])
ORDER BY group_id, position, id;

-- name: OptionChoiceInsert :exec
INSERT INTO option_choices (tenant_id, group_id, name, price, position, active) VALUES (@tenant_id, @group_id, @name, @price, @position, @active);

-- name: OptionChoiceUpdate :execrows
UPDATE option_choices SET name = @name, price = @price, position = @position, active = @active
WHERE tenant_id = @tenant_id AND group_id = @group_id AND id = @id;

-- name: OptionChoiceDeleteExcept :exec
DELETE FROM option_choices WHERE tenant_id = @tenant_id AND group_id = @group_id AND id <> ALL(@keep::uuid[]);

-- name: OptionGroupItems :many
SELECT i.id, i.sku, i.name FROM item_option_groups ig
JOIN items i ON i.tenant_id = ig.tenant_id AND i.id = ig.item_id
WHERE ig.tenant_id = @tenant_id AND ig.group_id = @group_id
ORDER BY lower(i.name), i.id;

-- name: OptionGroupItemsClear :exec
DELETE FROM item_option_groups WHERE tenant_id = @tenant_id AND group_id = @group_id AND item_id <> ALL(@keep::uuid[]);

-- name: OptionGroupItemsAdd :exec
INSERT INTO item_option_groups (tenant_id, group_id, item_id)
SELECT i.tenant_id, @group_id, i.id FROM items i WHERE i.tenant_id = @tenant_id AND i.id = ANY(@item_ids::uuid[])
ON CONFLICT DO NOTHING;

-- name: OptionItemsFound :one
SELECT count(*)::int FROM items WHERE tenant_id = @tenant_id AND id = ANY(@ids::uuid[]);

-- name: OptionLinks :many
-- Pasangan menu–kelompok aktif. Kelompok wajib tampil lebih dulu. item_ids NULL = semua menu (daftar untuk layar kasir).
SELECT ig.item_id, g.id AS group_id, g.name, g.min_select, g.max_select
FROM item_option_groups ig
JOIN option_groups g ON g.tenant_id = ig.tenant_id AND g.id = ig.group_id AND g.active
WHERE ig.tenant_id = @tenant_id AND (sqlc.narg('item_ids')::uuid[] IS NULL OR ig.item_id = ANY(sqlc.narg('item_ids')::uuid[]))
ORDER BY ig.item_id, (g.min_select = 0), lower(g.name), g.id;
