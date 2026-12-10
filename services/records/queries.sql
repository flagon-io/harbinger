-- name: CreateRecord :one
INSERT INTO records.records (id, object, number, fields, change, created_by, updated_by, client_recorded_at)
VALUES (@id, @object, sqlc.narg(number), @fields, @change, sqlc.narg(created_by), sqlc.narg(created_by),
  sqlc.narg(client_recorded_at))
RETURNING *;

-- name: Record :one
-- One of an object's records, in the trash or not.
SELECT * FROM records.records WHERE object = @object AND id = @id;

-- name: RecordByID :one
-- The workspace's record with this ID, of any object: a client's ID names one record.
SELECT * FROM records.records WHERE id = @id;

-- name: LockRecord :one
-- One of an object's records, its row locked until the transaction ends: every change to it, its values and its
-- periods holds the lock, so none interleaves.
SELECT * FROM records.records WHERE object = @object AND id = @id FOR UPDATE;

-- name: Records :many
-- An object's records out of the trash, newest first, a page at a time.
SELECT * FROM records.records
WHERE object = @object AND deleted_at IS NULL
  AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: UpdateRecord :one
UPDATE records.records
SET fields = @fields, version = version + 1, change = @change, updated_at = now(), updated_by = sqlc.narg(updated_by),
  client_recorded_at = sqlc.narg(client_recorded_at)
WHERE object = @object AND id = @id
RETURNING *;

-- name: TrashRecord :one
UPDATE records.records
SET deleted_at = now(), version = version + 1, change = @change, updated_at = now(),
  updated_by = sqlc.narg(updated_by), client_recorded_at = sqlc.narg(client_recorded_at)
WHERE object = @object AND id = @id AND deleted_at IS NULL
RETURNING *;

-- name: RestoreRecord :one
UPDATE records.records
SET deleted_at = NULL, version = version + 1, change = @change, updated_at = now(),
  updated_by = sqlc.narg(updated_by), client_recorded_at = sqlc.narg(client_recorded_at)
WHERE object = @object AND id = @id AND deleted_at IS NOT NULL
RETURNING *;

-- name: TouchRecord :one
-- A change to a record's periods alone: a new version.
UPDATE records.records SET version = version + 1, change = @change, updated_at = now(),
  updated_by = sqlc.narg(updated_by), client_recorded_at = sqlc.narg(client_recorded_at)
WHERE object = @object AND id = @id
RETURNING *;

-- name: PutDirectory :exec
INSERT INTO records.directory (object, id, display_name, deleted, subject_version)
VALUES (@object, @id, @display_name, @deleted, @subject_version)
ON CONFLICT (tenant_id, object, id) DO UPDATE
SET display_name = excluded.display_name, deleted = excluded.deleted, subject_version = excluded.subject_version
WHERE records.directory.subject_version < excluded.subject_version;

-- name: PresentRecords :many
-- The directory's rows of objects and ids out of the trash (the caller keeps the pairs it asked for), each row's lock
-- shared until the transaction ends, so none goes to the trash before the reference to it is written.
SELECT object, id FROM records.directory
WHERE object = ANY(@objects::text[]) AND id = ANY(@ids::uuid[]) AND NOT deleted
FOR SHARE;

-- name: RecordChanges :many
-- An object's records changed after since, in the order the changes became visible, trashed ones as tombstones, a
-- page at a time.
SELECT * FROM records.records
WHERE object = @object AND change > @since
ORDER BY change
LIMIT @row_limit;
