-- name: InsertWorkflow :one
-- A create with a client's ID that's already there makes nothing: the caller reads the one it made (GetWorkflow).
INSERT INTO automation.workflows (id, name, description, status, definition, created_by, updated_by)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(description), sqlc.arg(status), sqlc.arg(definition),
  sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT (tenant_id, id) DO NOTHING
RETURNING id;

-- name: GetWorkflow :one
SELECT * FROM automation.workflows WHERE id = sqlc.arg(id);

-- name: LockWorkflow :one
SELECT * FROM automation.workflows WHERE id = sqlc.arg(id) AND deleted_at IS NULL FOR UPDATE;

-- name: ListWorkflows :many
-- Newest first, a page at a time, narrowed to a status.
SELECT * FROM automation.workflows
WHERE deleted_at IS NULL
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(row_limit);

-- name: CountWorkflows :one
SELECT count(*) FROM automation.workflows WHERE deleted_at IS NULL;

-- name: UpdateWorkflow :one
UPDATE automation.workflows SET
  name = sqlc.arg(name), description = sqlc.arg(description), status = sqlc.arg(status),
  definition = sqlc.arg(definition), definition_version = sqlc.arg(definition_version),
  updated_by = sqlc.narg(updated_by), version = version + 1
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteWorkflow :one
UPDATE automation.workflows SET deleted_at = now(), status = 'paused', updated_by = sqlc.narg(updated_by),
  version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING *;

-- name: WorkflowChanges :many
-- What changed after the cursor, tombstones included, in commit order, never past the oldest transaction still
-- running: one committing late can't land behind a cursor already handed out.
SELECT * FROM automation.workflows
WHERE (changed_xact, id) > (sqlc.arg(xact)::text::xid8, sqlc.arg(id)::uuid)
  AND changed_xact < pg_snapshot_xmin(pg_current_snapshot())
ORDER BY changed_xact, id
LIMIT sqlc.arg(row_limit);

-- name: SeedWorkflow :exec
-- A seeded workflow, at its fixed ID: made when missing; with reset, put back as written, out of the trash.
INSERT INTO automation.workflows AS w (id, name, description, status, definition)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(description), 'active', sqlc.arg(definition))
ON CONFLICT (tenant_id, id) DO UPDATE SET name = EXCLUDED.name, description = EXCLUDED.description,
  status = 'active', definition = EXCLUDED.definition, deleted_at = NULL,
  definition_version = CASE WHEN w.definition = EXCLUDED.definition THEN w.definition_version
    ELSE w.definition_version + 1 END,
  version = w.version + 1
WHERE sqlc.arg(reset)::boolean;

-- name: InsertWorkflowVersion :exec
INSERT INTO automation.workflow_versions (workflow_id, version, definition, created_by)
VALUES (sqlc.arg(workflow_id), sqlc.arg(version), sqlc.arg(definition), sqlc.narg(created_by))
ON CONFLICT (tenant_id, workflow_id, version) DO NOTHING;

-- name: GetWorkflowVersion :one
SELECT * FROM automation.workflow_versions WHERE workflow_id = sqlc.arg(workflow_id) AND version = sqlc.arg(version);

-- name: ClearTriggers :exec
DELETE FROM automation.triggers WHERE workflow_id = sqlc.arg(workflow_id);

-- name: AddTrigger :exec
INSERT INTO automation.triggers (event_type, workflow_id) VALUES (sqlc.arg(event_type), sqlc.arg(workflow_id))
ON CONFLICT DO NOTHING;

-- name: TriggeredBy :many
-- The live workflows an event type starts runs of, or moves timers of.
SELECT w.* FROM automation.triggers t
JOIN automation.workflows w ON w.tenant_id = t.tenant_id AND w.id = t.workflow_id
WHERE t.event_type = sqlc.arg(event_type) AND w.deleted_at IS NULL
ORDER BY w.id;

-- name: ClearTimers :exec
DELETE FROM automation.date_timers WHERE workflow_id = sqlc.arg(workflow_id);

-- name: GetTimer :one
SELECT * FROM automation.date_timers WHERE workflow_id = sqlc.arg(workflow_id) AND subject_id = sqlc.arg(subject_id);

-- name: UpsertTimer :one
-- A record's timer, set to fire at fires_at with the event's document; returned as it now stands.
INSERT INTO automation.date_timers (workflow_id, subject_id, subject, fires_at, event_id, event_type, document)
VALUES (sqlc.arg(workflow_id), sqlc.arg(subject_id), sqlc.arg(subject), sqlc.arg(fires_at), sqlc.arg(event_id),
  sqlc.arg(event_type), sqlc.arg(document))
ON CONFLICT (tenant_id, workflow_id, subject_id) DO UPDATE SET fires_at = EXCLUDED.fires_at,
  event_id = EXCLUDED.event_id, event_type = EXCLUDED.event_type, document = EXCLUDED.document, updated_at = now()
RETURNING *;

-- name: TouchTimerDocument :execrows
-- An event about a record whose timer stands, carrying no date: the timer keeps its time, its run reads the newer
-- document.
UPDATE automation.date_timers SET event_id = sqlc.arg(event_id), event_type = sqlc.arg(event_type),
  document = sqlc.arg(document), updated_at = now()
WHERE workflow_id = sqlc.arg(workflow_id) AND subject_id = sqlc.arg(subject_id);

-- name: DeleteTimer :exec
DELETE FROM automation.date_timers WHERE workflow_id = sqlc.arg(workflow_id) AND subject_id = sqlc.arg(subject_id);

-- name: RecentRuns :one
-- How many runs a workflow started for one record since a time: the rate a loop is stopped by.
SELECT count(*) FROM automation.runs
WHERE workflow_id = sqlc.arg(workflow_id) AND subject_id = sqlc.arg(subject_id) AND created_at > sqlc.arg(since);

-- name: InsertRun :one
-- A run once per workflow and what started it: a second start of the same is nothing (no rows).
INSERT INTO automation.runs (workflow_id, workflow_version, trigger_key, event_id, event_type, subject, subject_id,
  document)
VALUES (sqlc.arg(workflow_id), sqlc.arg(workflow_version), sqlc.arg(trigger_key), sqlc.narg(event_id),
  sqlc.arg(event_type), sqlc.arg(subject), sqlc.arg(subject_id), sqlc.arg(document))
ON CONFLICT (tenant_id, workflow_id, trigger_key) DO NOTHING
RETURNING *;

-- name: GetRun :one
SELECT * FROM automation.runs WHERE id = sqlc.arg(id);

-- name: LockRun :one
SELECT * FROM automation.runs WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: ListRuns :many
-- Newest first, a page at a time, narrowed to a workflow and a status.
SELECT * FROM automation.runs
WHERE (sqlc.narg(workflow_id)::uuid IS NULL OR workflow_id = sqlc.narg(workflow_id)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(row_limit);

-- name: SetRun :one
UPDATE automation.runs SET status = sqlc.arg(status), position = sqlc.arg(position), error = sqlc.narg(error),
  finished_at = CASE WHEN sqlc.arg(status)::text IN ('succeeded', 'failed') THEN now() END, updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: RunSteps :many
SELECT * FROM automation.run_steps WHERE run_id = sqlc.arg(run_id) ORDER BY position;

-- name: GetStep :one
SELECT * FROM automation.run_steps WHERE run_id = sqlc.arg(run_id) AND position = sqlc.arg(position);

-- name: UpsertStep :one
-- An action's attempt, as it went: the step is made on its first attempt and updated on each after.
INSERT INTO automation.run_steps (run_id, position, action, status, attempts, input, output, error, next_attempt_at,
  finished_at)
VALUES (sqlc.arg(run_id), sqlc.arg(position), sqlc.arg(action), sqlc.arg(status), sqlc.arg(attempts), sqlc.arg(input),
  sqlc.narg(output), sqlc.narg(error), sqlc.narg(next_attempt_at),
  CASE WHEN sqlc.arg(status)::text IN ('succeeded', 'failed') THEN now() END)
ON CONFLICT (tenant_id, run_id, position) DO UPDATE SET status = EXCLUDED.status, attempts = EXCLUDED.attempts,
  input = EXCLUDED.input, output = EXCLUDED.output, error = EXCLUDED.error, next_attempt_at = EXCLUDED.next_attempt_at,
  finished_at = EXCLUDED.finished_at
RETURNING *;

-- name: DeleteOldRuns :execrows
-- Finished runs past their time, a batch at a time, their steps with them.
DELETE FROM automation.runs WHERE id IN (
  SELECT r.id FROM automation.runs r WHERE r.finished_at < sqlc.arg(before) ORDER BY r.finished_at LIMIT 500
);
