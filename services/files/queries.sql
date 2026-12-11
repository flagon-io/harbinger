-- name: CreateFile :one
-- A file, made with its ID if the client gave one; nothing when that ID is taken (the caller tells a create sent again
-- from another by its digest).
INSERT INTO files.files (id, name, create_digest, created_by, updated_by)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), @name, @create_digest, sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT ON CONSTRAINT files_pkey DO NOTHING
RETURNING *;

-- name: FileDigest :one
-- The fingerprint of the create that made a file, deleted or not.
SELECT create_digest FROM files.files WHERE id = @id;

-- name: GetFile :one
SELECT * FROM files.files WHERE id = @id AND deleted_at IS NULL;

-- name: LockFile :one
SELECT * FROM files.files WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: TouchFile :one
-- A change to a file, its versions or its attachments: its version up one, and into the changes feed again.
UPDATE files.files
SET version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by), updated_at = now()
WHERE id = @id
RETURNING *;

-- name: RenameFile :one
UPDATE files.files
SET name = @name, version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: SetCurrentVersion :one
UPDATE files.files
SET current_version_id = @version_id, version = version + 1, change_xid = pg_current_xact_id(), updated_at = now()
WHERE id = @id
RETURNING *;

-- name: TrashFile :one
-- To the trash: a tombstone in the changes feed, its bytes deleted by the sweep 30 days later.
UPDATE files.files
SET deleted_at = now(), version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: CreateVersion :one
INSERT INTO files.versions (id, file_id, number, key, size, content_type, declared_sha256, captured_at, uploaded_by)
VALUES (@id, @file_id, @number, @key, @size, @content_type, sqlc.narg(declared_sha256), sqlc.narg(captured_at),
  sqlc.narg(uploaded_by))
RETURNING *;

-- name: FileVersions :many
-- The versions of some files, newest first.
SELECT * FROM files.versions WHERE file_id = ANY(@file_ids::uuid[]) ORDER BY file_id, number DESC;

-- name: LockVersion :one
SELECT * FROM files.versions WHERE id = @id AND file_id = @file_id FOR UPDATE;

-- name: CheckVersion :one
-- What checking a version found: what it is, its hash, and where it's got to.
UPDATE files.versions
SET found_type = @found_type, sha256 = @sha256, state = @state, scan = @scan, rejected_reason = sqlc.narg(rejected_reason),
    checked_at = now()
WHERE id = @id
RETURNING *;

-- name: ScannedVersion :one
UPDATE files.versions
SET state = @state, scan = @scan, rejected_reason = sqlc.narg(rejected_reason), checked_at = now()
WHERE id = @id AND state = 'checking'
RETURNING *;

-- name: Attach :execrows
INSERT INTO files.attachments (file_id, object_key, record_id, record_prefix, field_key, attached_by)
VALUES (@file_id, @object_key, @record_id, @record_prefix, '', sqlc.narg(attached_by))
ON CONFLICT ON CONSTRAINT attachments_pkey DO NOTHING;

-- name: Detach :execrows
DELETE FROM files.attachments
WHERE file_id = @file_id AND object_key = @object_key AND record_id = @record_id AND field_key = '';

-- name: FileAttachments :many
-- What some files are attached to, oldest first.
SELECT * FROM files.attachments WHERE file_id = ANY(@file_ids::uuid[]) ORDER BY file_id, attached_at, object_key, record_id;

-- name: CountAttachments :one
SELECT count(*) FROM files.attachments WHERE file_id = @file_id;

-- name: RecordFiles :many
-- A record's files out of the trash, newest attached first, a page at a time.
SELECT f.*, a.attached_at
FROM files.attachments a
JOIN files.files f ON f.tenant_id = a.tenant_id AND f.id = a.file_id
WHERE a.object_key = @object_key AND a.record_id = @record_id AND a.field_key = '' AND f.deleted_at IS NULL
  AND (sqlc.narg(after_at)::timestamptz IS NULL
    OR (a.attached_at, a.file_id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY a.attached_at DESC, a.file_id DESC
LIMIT @row_limit;

-- name: FileChanges :many
-- Files changed after the cursor, in the order the changes became visible, trashed ones as tombstones.
SELECT * FROM files.files f
WHERE f.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (f.change_xid, f.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY f.change_xid, f.id
LIMIT @row_limit;

-- name: AbandonedUploads :many
-- Versions never completed, made before a time: the sweep deletes them, row and bytes.
SELECT * FROM files.versions WHERE state = 'uploading' AND created_at < @before ORDER BY created_at LIMIT @row_limit;

-- name: DeleteVersion :exec
DELETE FROM files.versions WHERE id = @id;

-- name: CountVersions :one
SELECT count(*) FROM files.versions WHERE file_id = @file_id;

-- name: TrashedBefore :many
-- Files in the trash since before a time: the sweep purges them.
SELECT * FROM files.files WHERE deleted_at < @before ORDER BY deleted_at LIMIT @row_limit;

-- name: PurgeFile :exec
-- A file gone for good: its versions and attachments with it.
DELETE FROM files.files WHERE id = @id;

-- name: VersionKeys :many
SELECT key FROM files.versions WHERE file_id = @file_id;

-- name: CreateWriteOnceFile :one
-- A write-once file a service keeps, at the ID it made; nothing when that ID is taken (the caller tells the same keep
-- sent again from another by its digest).
INSERT INTO files.files (id, name, create_digest, write_once)
VALUES (@id, @name, @create_digest, true)
ON CONFLICT ON CONSTRAINT files_pkey DO NOTHING
RETURNING *;

-- name: CreateReadyVersion :one
-- A version made with its bytes, checked as it's made: ready, its scan skipped, as a service's own file is never
-- uploaded.
INSERT INTO files.versions (id, file_id, number, key, size, content_type, found_type, declared_sha256, sha256, state,
  scan, checked_at)
VALUES (@id, @file_id, 1, @key, @size, @content_type, @found_type, @sha256, @sha256, 'ready', 'skipped', now())
RETURNING *;

-- name: AttachAs :execrows
-- An attachment a service makes, with no person acting.
INSERT INTO files.attachments (file_id, object_key, record_id, record_prefix, field_key)
VALUES (@file_id, @object_key, @record_id, @record_prefix, '')
ON CONFLICT ON CONSTRAINT attachments_pkey DO NOTHING;

-- name: SeedFile :execrows
-- A seeded file (internal/seed): made if it isn't there; with reset, put back as written, its name, out of the trash.
-- Never a write-once file, which stays as it was made.
INSERT INTO files.files (id, name, created_by, updated_by)
VALUES (@id, @name, sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT ON CONSTRAINT files_pkey DO UPDATE
SET name = excluded.name, deleted_at = NULL, updated_by = excluded.updated_by, version = files.files.version + 1,
    change_xid = pg_current_xact_id(), updated_at = now()
WHERE sqlc.arg(reset)::boolean AND NOT files.files.write_once;

-- name: SeedVersion :one
-- A seeded file's first version, made with its bytes, ready as it's made, its scan skipped: the seed drew them. Seeded
-- again, it's put back as written.
INSERT INTO files.versions (id, file_id, number, key, size, content_type, found_type, declared_sha256, sha256, state,
  scan, captured_at, uploaded_by, checked_at)
VALUES (@id, @file_id, 1, @key, @size, @content_type, @content_type, @sha256, @sha256, 'ready', 'skipped',
  sqlc.narg(captured_at), sqlc.narg(uploaded_by), now())
ON CONFLICT ON CONSTRAINT versions_pkey DO UPDATE
SET key = excluded.key, size = excluded.size, content_type = excluded.content_type, found_type = excluded.found_type,
    declared_sha256 = excluded.declared_sha256, sha256 = excluded.sha256, state = 'ready', scan = 'skipped',
    rejected_reason = NULL, captured_at = excluded.captured_at, uploaded_by = excluded.uploaded_by, checked_at = now()
RETURNING *;
