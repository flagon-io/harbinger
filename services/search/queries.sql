-- Search's queries, compiled by sqlc into internal/store (make generate). Every one runs in database.InTenant, under
-- the tenant's policy and views_owner's: a view nobody may see here is a row that isn't there.

-- name: InsertView :execrows
INSERT INTO search.views (id, object, owner_kind, owner_id, name, definition, created_by, create_digest)
VALUES (sqlc.arg(id), sqlc.arg(object), sqlc.arg(owner_kind), sqlc.narg(owner_id), sqlc.arg(name), sqlc.arg(definition),
  sqlc.narg(created_by), sqlc.narg(create_digest))
ON CONFLICT DO NOTHING;

-- name: GetView :one
SELECT * FROM search.views WHERE id = sqlc.arg(id);

-- name: LockView :one
SELECT * FROM search.views WHERE id = sqlc.arg(id) AND deleted_at IS NULL FOR UPDATE;

-- name: ListViews :many
-- The views the transaction sees, of one object or of every one, oldest first, after the cursor's.
SELECT * FROM search.views
WHERE deleted_at IS NULL
  AND (sqlc.narg(object)::text IS NULL OR object = sqlc.narg(object)::text)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
    OR (created_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.arg(after_id)::uuid))
ORDER BY created_at, id
LIMIT sqlc.arg(row_limit);

-- name: UpdateView :one
UPDATE search.views SET name = sqlc.arg(name), definition = sqlc.arg(definition), owner_kind = sqlc.arg(owner_kind),
  owner_id = sqlc.narg(owner_id), version = version + 1
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteView :exec
UPDATE search.views SET deleted_at = now(), version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: ViewChanges :many
-- The views the transaction sees, written after the cursor, tombstones included.
SELECT * FROM search.views
WHERE (changed_xact, id) > (sqlc.arg(xact)::text::xid8, sqlc.arg(after_id)::uuid)
  AND changed_xact < pg_snapshot_xmin(pg_current_snapshot())
ORDER BY changed_xact, id
LIMIT sqlc.arg(row_limit);
