-- name: CreateNote :one
INSERT INTO example.notes (id, body, custom_fields, owner_id) VALUES (@id, @body, @custom_fields, sqlc.narg(owner_id))
RETURNING *;

-- name: GetNote :one
SELECT * FROM example.notes WHERE id = @id;

-- name: ListNotesByID :many
-- The notes a list's page names (internal/filter, which filters, sorts and pages them): in any order, the list puts
-- them in its own.
SELECT * FROM example.notes WHERE id = ANY(@ids::uuid[]);

-- name: LockNote :one
-- A note, its row locked until the transaction ends: every change to it, its custom values and their periods holds
-- the lock, so none interleaves.
SELECT * FROM example.notes WHERE id = @id FOR UPDATE;

-- name: UpdateNote :one
UPDATE example.notes SET body = @body, custom_fields = @custom_fields, updated_at = now()
WHERE id = @id
RETURNING *;

-- name: DeleteNote :execrows
DELETE FROM example.notes WHERE id = @id;
