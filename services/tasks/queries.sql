-- A deleted task is a tombstone: every read but the changes feed passes it by.

-- name: CreateTask :one
-- A caller may name the task's ID (made on a device offline); one already taken writes nothing, and no row comes back.
INSERT INTO tasks.tasks (id, title, description, status, object_key, record_id, owner_id, due_on, due_at, due_key,
  completed_at, completed_by, created_by, updated_by)
VALUES (@id, @title, @description, @status, sqlc.narg(object_key), sqlc.narg(record_id), sqlc.narg(owner_id),
  sqlc.narg(due_on), sqlc.narg(due_at), @due_key, sqlc.narg(completed_at), sqlc.narg(completed_by),
  sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT ON CONSTRAINT tasks_pkey DO NOTHING
RETURNING *;

-- name: GetTask :one
SELECT * FROM tasks.tasks WHERE id = @id AND deleted_at IS NULL;

-- name: LockTask :one
-- A task, its row locked for the write that follows.
SELECT * FROM tasks.tasks WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: ListTasks :many
-- Soonest due first, undated last, then by ID: a page starts after the cursor's (due, ID). Filters by assignee, by
-- statuses, and by the record it's on.
SELECT * FROM tasks.tasks
WHERE deleted_at IS NULL
  AND (sqlc.narg(owner_id)::uuid IS NULL OR owner_id = sqlc.narg(owner_id)::uuid)
  AND (NOT @unassigned::boolean OR owner_id IS NULL)
  AND (cardinality(@statuses::text[]) = 0 OR status = ANY(@statuses::text[]))
  AND (sqlc.narg(object_key)::text IS NULL OR object_key = sqlc.narg(object_key)::text)
  AND (sqlc.narg(record_id)::uuid IS NULL OR record_id = sqlc.narg(record_id)::uuid)
  AND (sqlc.narg(after_due)::timestamptz IS NULL
    OR (due_key, id) > (sqlc.narg(after_due)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY due_key, id
LIMIT @row_limit;

-- name: SaveTask :one
-- Writes a task's fields as the caller worked them out from its locked row.
UPDATE tasks.tasks
SET title = @title, description = @description, status = @status, owner_id = sqlc.narg(owner_id),
    due_on = sqlc.narg(due_on), due_at = sqlc.narg(due_at), due_key = @due_key,
    completed_at = sqlc.narg(completed_at), completed_by = sqlc.narg(completed_by),
    updated_by = sqlc.narg(updated_by), version = version + 1, change_xid = pg_current_xact_id(), updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: RestoreSeededTask :execrows
-- A seeded task someone deleted, back out of the trash: what seeding's reset does before putting it back as written.
UPDATE tasks.tasks SET deleted_at = NULL, version = version + 1, change_xid = pg_current_xact_id(), updated_at = now()
WHERE id = @id AND deleted_at IS NOT NULL;

-- name: DeleteTask :execrows
-- Leaves a tombstone: the row stays, deleted, for the changes feed to report.
UPDATE tasks.tasks
SET deleted_at = now(), version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL;

-- name: TaskChanges :many
-- Every task written since the cursor, deleted ones too, in the order of the transactions that wrote them, and only
-- those older than every transaction still running, so nothing can commit behind the cursor.
SELECT * FROM tasks.tasks
WHERE change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (change_xid, id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY change_xid, id
LIMIT @row_limit;
