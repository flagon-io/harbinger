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

-- name: DirectoryNames :many
-- The directory's names of an object's records among ids, out of the trash: for the readable check of a record's life.
SELECT id, display_name FROM records.directory WHERE object = @object AND id = ANY(@ids::uuid[]) AND NOT deleted;

-- Tags (docs/engineering/records-life.md#tags-owners-and-statuses). A deleted tag is a tombstone: every read but the
-- changes feed passes it by.

-- name: CreateTag :one
-- A caller may name the tag's ID (made on a device offline); one already taken writes nothing, and no row comes back.
INSERT INTO records.tags (id, name, color, description, created_by, updated_by)
VALUES (@id, @name, @color, @description, sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT ON CONSTRAINT tags_pkey DO NOTHING
RETURNING *;

-- name: GetTag :one
SELECT * FROM records.tags WHERE id = @id AND deleted_at IS NULL;

-- name: LockTag :one
-- The tag's version, its row locked for the write that follows.
SELECT version FROM records.tags WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: ListTags :many
-- By name, case aside, then ID: a page starts after the cursor's (name, ID). Filters by whether it's archived and by
-- a piece of its name.
SELECT * FROM records.tags
WHERE deleted_at IS NULL
  AND (sqlc.narg(archived)::boolean IS NULL OR archived = sqlc.narg(archived)::boolean)
  AND (sqlc.narg(query)::text IS NULL OR strpos(lower(name), lower(sqlc.narg(query)::text)) > 0)
  AND (sqlc.narg(after_name)::text IS NULL OR (lower(name), id) > (sqlc.narg(after_name)::text, sqlc.narg(after_id)::uuid))
ORDER BY lower(name), id
LIMIT @row_limit;

-- name: UpdateTag :one
UPDATE records.tags
SET name = coalesce(sqlc.narg(name), name),
    color = coalesce(sqlc.narg(color), color),
    description = coalesce(sqlc.narg(description), description),
    archived = coalesce(sqlc.narg(archived), archived),
    updated_by = sqlc.narg(updated_by),
    version = version + 1,
    change_xid = pg_current_xact_id(),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: DeleteTag :execrows
-- Leaves a tombstone: the row stays, deleted, for the changes feed to report.
UPDATE records.tags
SET deleted_at = now(), version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL;

-- name: TagChanges :many
-- Every tag written since the cursor, deleted ones too, in the order of the transactions that wrote them, and only
-- those older than every transaction still running, so nothing can commit behind the cursor.
SELECT * FROM records.tags
WHERE change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (change_xid, id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY change_xid, id
LIMIT @row_limit;

-- name: ClearTag :exec
-- Takes a deleted tag off every record it was on.
DELETE FROM records.record_tags WHERE tag_id = @tag_id;

-- name: ApplyTag :exec
-- Puts a tag on a record; one already there stays as it was.
INSERT INTO records.record_tags (object_key, record_id, tag_id, applied_by)
VALUES (@object_key, @record_id, @tag_id, sqlc.narg(applied_by))
ON CONFLICT ON CONSTRAINT record_tags_pkey DO NOTHING;

-- name: RemoveTag :exec
DELETE FROM records.record_tags WHERE object_key = @object_key AND record_id = @record_id AND tag_id = @tag_id;

-- name: RecordTags :many
-- The tags on a record, by name, case aside.
SELECT t.* FROM records.record_tags rt
JOIN records.tags t ON t.tenant_id = rt.tenant_id AND t.id = rt.tag_id
WHERE rt.object_key = @object_key AND rt.record_id = @record_id AND t.deleted_at IS NULL
ORDER BY lower(t.name), t.id;

-- name: RecordsTags :many
-- The tags on each of some of an object's records, for a list's page.
SELECT rt.record_id, rt.tag_id FROM records.record_tags rt
JOIN records.tags t ON t.tenant_id = rt.tenant_id AND t.id = rt.tag_id
WHERE rt.object_key = @object_key AND rt.record_id = ANY(@record_ids::uuid[]) AND t.deleted_at IS NULL
ORDER BY rt.record_id, lower(t.name), t.id;

-- name: TaggedRecords :many
-- The records a tag is on, by object and ID, of one object or every one, a page at a time.
SELECT object_key, record_id FROM records.record_tags
WHERE tag_id = @tag_id
  AND (sqlc.narg(object_key)::text IS NULL OR object_key = sqlc.narg(object_key)::text)
  AND (sqlc.narg(after_object)::text IS NULL
    OR (object_key, record_id) > (sqlc.narg(after_object)::text, sqlc.narg(after_id)::uuid))
ORDER BY object_key, record_id
LIMIT @row_limit;
