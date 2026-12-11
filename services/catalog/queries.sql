-- Prices are numeric in the table and exact decimal strings everywhere else: each query reads one as text and writes
-- one from text, so no float ever holds a price. A deleted item is a tombstone: every read but the changes feed
-- passes it by.

-- name: CreateItem :one
-- A caller may name the item's ID (made on a device offline); one already taken writes nothing, and no row comes
-- back.
INSERT INTO catalog.items (id, kind, name, description, unit_price_amount, unit_price_currency, unit, tax_behavior,
  tax_code, duration, active, registration_number, active_ingredient, created_by, updated_by)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), @kind, @name, @description,
  CAST(sqlc.arg(unit_price_amount)::text AS numeric), @unit_price_currency, @unit, @tax_behavior, @tax_code,
  sqlc.narg(duration), @active, @registration_number, @active_ingredient, sqlc.narg(created_by),
  sqlc.narg(created_by))
ON CONFLICT ON CONSTRAINT items_pkey DO NOTHING
RETURNING id, kind, name, description, unit_price_amount::text AS unit_price_amount,
  unit_price_currency::text AS unit_price_currency, unit, tax_behavior, tax_code, duration, active, registration_number, active_ingredient, version,
  created_at, updated_at;

-- name: GetItem :one
SELECT id, kind, name, description, unit_price_amount::text AS unit_price_amount,
  unit_price_currency::text AS unit_price_currency, unit, tax_behavior, tax_code, duration, active, registration_number, active_ingredient, version,
  created_at, updated_at
FROM catalog.items WHERE id = @id AND deleted_at IS NULL;

-- name: LockItem :one
-- The item's version, its row locked for the write that follows.
SELECT version FROM catalog.items WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: GetItems :many
SELECT id, kind, name, description, unit_price_amount::text AS unit_price_amount,
  unit_price_currency::text AS unit_price_currency, unit, tax_behavior, tax_code, duration, active, registration_number, active_ingredient, version,
  created_at, updated_at
FROM catalog.items WHERE id = ANY(@ids::uuid[]) AND deleted_at IS NULL;

-- name: ListItems :many
-- By name, case aside, then ID: a page starts after the cursor's (name, ID). Filters by kind, by whether it's active,
-- by a piece of its name, and by whether it's a regulated product (one with a registration number).
SELECT id, kind, name, description, unit_price_amount::text AS unit_price_amount,
  unit_price_currency::text AS unit_price_currency, unit, tax_behavior, tax_code, duration, active, registration_number, active_ingredient, version,
  created_at, updated_at
FROM catalog.items
WHERE deleted_at IS NULL
  AND (sqlc.narg(kind)::text IS NULL OR kind = sqlc.narg(kind)::text)
  AND (sqlc.narg(active)::boolean IS NULL OR active = sqlc.narg(active)::boolean)
  AND (sqlc.narg(query)::text IS NULL OR strpos(lower(name), lower(sqlc.narg(query)::text)) > 0)
  AND (sqlc.narg(regulated)::boolean IS NULL OR (registration_number <> '') = sqlc.narg(regulated)::boolean)
  AND (sqlc.narg(after_name)::text IS NULL
    OR (lower(name), id) > (sqlc.narg(after_name)::text, sqlc.narg(after_id)::uuid))
ORDER BY lower(name), id
LIMIT @row_limit;

-- name: UpdateItem :one
-- Each field left null is left as it is; duration is cleared only when clear_duration says so, since null is "no
-- change" here.
UPDATE catalog.items
SET kind = coalesce(sqlc.narg(kind), kind),
    name = coalesce(sqlc.narg(name), name),
    description = coalesce(sqlc.narg(description), description),
    unit_price_amount = coalesce(CAST(sqlc.narg(unit_price_amount)::text AS numeric), unit_price_amount),
    unit_price_currency = coalesce(sqlc.narg(unit_price_currency), unit_price_currency),
    unit = coalesce(sqlc.narg(unit), unit),
    tax_behavior = coalesce(sqlc.narg(tax_behavior), tax_behavior),
    tax_code = coalesce(sqlc.narg(tax_code), tax_code),
    duration = CASE WHEN @clear_duration::boolean THEN NULL ELSE coalesce(sqlc.narg(duration), duration) END,
    active = coalesce(sqlc.narg(active), active),
    registration_number = coalesce(sqlc.narg(registration_number), registration_number),
    active_ingredient = coalesce(sqlc.narg(active_ingredient), active_ingredient),
    updated_by = sqlc.narg(updated_by),
    version = version + 1,
    change_xid = pg_current_xact_id(),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING id, kind, name, description, unit_price_amount::text AS unit_price_amount,
  unit_price_currency::text AS unit_price_currency, unit, tax_behavior, tax_code, duration, active, registration_number, active_ingredient, version,
  created_at, updated_at;

-- name: DeleteItem :execrows
-- Leaves a tombstone: the row stays, deleted, for the changes feed to report.
UPDATE catalog.items
SET deleted_at = now(), version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL;

-- name: ItemChanges :many
-- Every item written since the cursor, deleted ones too, in the order of the transactions that wrote them, and only
-- those older than every transaction still running, so nothing can commit behind the cursor.
SELECT id, kind, name, description, unit_price_amount::text AS unit_price_amount,
  unit_price_currency::text AS unit_price_currency, unit, tax_behavior, tax_code, duration, active, registration_number, active_ingredient, version,
  created_at, updated_at, change_xid, deleted_at
FROM catalog.items
WHERE change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (change_xid, id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY change_xid, id
LIMIT @row_limit;

-- name: SeedItem :execrows
-- A seeded item (internal/seed), made if it isn't there; with reset, put back as written, out of the trash.
INSERT INTO catalog.items (id, kind, name, description, unit_price_amount, unit_price_currency, unit, duration,
  registration_number, active_ingredient)
VALUES (@id, @kind, @name, @description, CAST(sqlc.arg(unit_price_amount)::text AS numeric), @unit_price_currency,
  @unit, sqlc.narg(duration), @registration_number, @active_ingredient)
ON CONFLICT ON CONSTRAINT items_pkey DO UPDATE
SET kind = excluded.kind, name = excluded.name, description = excluded.description,
    unit_price_amount = excluded.unit_price_amount, unit_price_currency = excluded.unit_price_currency,
    unit = excluded.unit, duration = excluded.duration, registration_number = excluded.registration_number,
    active_ingredient = excluded.active_ingredient, tax_behavior = 'exclusive', tax_code = 'general', active = true,
    deleted_at = NULL, version = catalog.items.version + 1, change_xid = pg_current_xact_id(), updated_at = now()
WHERE sqlc.arg(reset)::boolean;
