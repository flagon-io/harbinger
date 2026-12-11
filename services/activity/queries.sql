-- name: CreateComment :one
-- A caller may name the comment's ID (made on a device offline); one already taken writes nothing, and no row comes
-- back.
INSERT INTO activity.comments (id, object_key, record_id, thread_id, author_id, body)
VALUES (@id, @object_key, @record_id, sqlc.narg(thread_id), sqlc.narg(author_id), @body)
ON CONFLICT ON CONSTRAINT comments_pkey DO NOTHING
RETURNING *;

-- name: AddRevision :exec
INSERT INTO activity.comment_revisions (comment_id, revision, body) VALUES (@comment_id, @revision, @body);

-- name: GetComment :one
-- A comment, deleted or not: a deleted one keeps its place in its thread.
SELECT * FROM activity.comments WHERE id = @id;

-- name: LockComment :one
SELECT * FROM activity.comments WHERE id = @id FOR UPDATE;

-- name: CommentsByID :many
SELECT * FROM activity.comments WHERE id = ANY(@ids::uuid[]);

-- name: ReviseComment :one
-- A new revision: the comment shows it, edited.
UPDATE activity.comments
SET body = @body, revision = revision + 1, edited_at = now(), version = version + 1, change_xid = pg_current_xact_id()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: DeleteComment :one
-- Leaves the comment in its thread, deleted, its body cleared.
UPDATE activity.comments
SET body = '', deleted_at = now(), deleted_by = sqlc.narg(deleted_by), version = version + 1,
    change_xid = pg_current_xact_id()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: ClearRevisions :exec
DELETE FROM activity.comment_revisions WHERE comment_id = @comment_id;

-- name: RecordComments :many
-- A record's comments, oldest first, deleted ones in their places, a page at a time.
SELECT * FROM activity.comments
WHERE object_key = @object_key AND record_id = @record_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL
    OR (created_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at, id
LIMIT @row_limit;

-- name: SetMentions :exec
-- A comment's mentions, as its latest revision has them: the rest are cleared.
WITH gone AS (
  DELETE FROM activity.mentions m
  WHERE m.comment_id = @comment_id
    AND NOT (m.kind || ':' || m.mentioned::text = ANY(@keys::text[]))
)
INSERT INTO activity.mentions (comment_id, kind, mentioned)
SELECT @comment_id, split_part(k, ':', 1), split_part(k, ':', 2)::uuid FROM unnest(@keys::text[]) AS k
ON CONFLICT ON CONSTRAINT mentions_pkey DO NOTHING;

-- name: ClearMentions :exec
DELETE FROM activity.mentions WHERE comment_id = @comment_id;

-- name: CommentMentions :many
SELECT comment_id, kind, mentioned FROM activity.mentions WHERE comment_id = ANY(@ids::uuid[])
ORDER BY comment_id, created_at, kind, mentioned;

-- name: Mentioning :many
-- The comments mentioning a member or any of their teams, newest first, deleted ones left out, a page at a time.
SELECT c.* FROM activity.comments c
WHERE c.deleted_at IS NULL
  AND EXISTS (SELECT 1 FROM activity.mentions m
    WHERE m.tenant_id = c.tenant_id AND m.comment_id = c.id
      AND (m.kind = 'user' AND m.mentioned = @user_id OR m.kind = 'team' AND m.mentioned = ANY(@team_ids::uuid[])))
  AND (sqlc.narg(after_at)::timestamptz IS NULL
    OR (c.created_at, c.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY c.created_at DESC, c.id DESC
LIMIT @row_limit;

-- name: CommentChanges :many
-- Every comment written since the cursor, deleted ones too, in the order of the transactions that wrote them, and
-- only those older than every transaction still running, so nothing can commit behind the cursor.
SELECT * FROM activity.comments
WHERE change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (change_xid, id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY change_xid, id
LIMIT @row_limit;

-- name: AddEntry :exec
-- An entry from an event; the same event again adds nothing.
INSERT INTO activity.entries (id, event_id, type, actor_id, actor_workflow_id, actor_workflow_run_id,
  actor_workflow_owner_id, object_key, record_id, data, occurred_at)
VALUES (@id, @event_id, @type, sqlc.narg(actor_id), sqlc.narg(actor_workflow_id), sqlc.narg(actor_workflow_run_id),
  sqlc.narg(actor_workflow_owner_id), @object_key, @record_id, @data, @occurred_at)
ON CONFLICT (tenant_id, event_id) DO NOTHING;

-- name: EntriesByID :many
SELECT * FROM activity.entries WHERE id = ANY(@ids::uuid[]);

-- name: Timeline :many
-- A record's timeline, newest first: its comments and its entries, as each kind is asked for, a page at a time.
SELECT t.kind, t.id, t.occurred_at FROM (
  SELECT 'comment'::text AS kind, c.id, c.created_at AS occurred_at FROM activity.comments c
  WHERE @with_comments::boolean AND c.object_key = @object_key AND c.record_id = @record_id
  UNION ALL
  SELECT 'entry'::text AS kind, e.id, e.occurred_at FROM activity.entries e
  WHERE @with_entries::boolean AND e.object_key = @object_key AND e.record_id = @record_id
) t
WHERE sqlc.narg(after_at)::timestamptz IS NULL
  OR (t.occurred_at, t.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid)
ORDER BY t.occurred_at DESC, t.id DESC
LIMIT @row_limit;
