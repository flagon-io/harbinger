-- name: CreateNote :one
INSERT INTO example.notes (body) VALUES (@body)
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

-- name: DeleteNote :execrows
DELETE FROM example.notes WHERE id = @id;
