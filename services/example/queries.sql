-- name: CreateNote :one
INSERT INTO example.notes (id, body, custom_fields, owner_id) VALUES (@id, @body, @custom_fields, sqlc.narg(owner_id))
RETURNING *;

-- name: GetNote :one
SELECT * FROM example.notes WHERE id = @id;

-- name: ListNotes :many
-- Newest first: a UUIDv7 sorts by when it was made. A page starts after the cursor's note (keyset pagination), so
-- notes added or deleted elsewhere never shift it, and the index answers every page as fast as the first.
SELECT * FROM example.notes
WHERE sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid
ORDER BY id DESC
LIMIT @row_limit;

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
