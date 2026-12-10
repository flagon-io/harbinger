-- Every query runs in the transaction's workspace (database.InTenant), under its row-level security.

-- name: CreateExport :one
-- Queued, for the person who asked: a second while one is queued or building breaks exports_building_key.
INSERT INTO exports.exports (requested_by) VALUES (@requested_by)
RETURNING *;

-- name: Exports :many
-- The workspace's exports, the newest first, a page at a time: those before the cursor's (keyset pagination).
SELECT * FROM exports.exports
WHERE tenant_id = current_setting('app.tenant_id')::uuid
  AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: Export :one
SELECT * FROM exports.exports WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id;

-- name: Building :one
-- The workspace's export being made, if one is.
SELECT * FROM exports.exports
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND state IN ('queued', 'building');

-- name: StartExport :one
-- Its job begun: building, from now, unless it's no longer queued or building (a job run again finds it so).
UPDATE exports.exports
SET state = 'building', started_at = coalesce(started_at, now()), kinds_done = 0, rows_written = 0,
  updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id AND state IN ('queued', 'building')
RETURNING *;

-- name: ExportProgress :exec
-- How far its build has come.
UPDATE exports.exports
SET kinds_done = @kinds_done, kinds_total = @kinds_total, rows_written = @rows_written, updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id AND state = 'building';

-- name: FinishExport :execrows
-- Its archive put in the bucket: ready to download until expires_at.
UPDATE exports.exports
SET state = 'ready', object_key = @object_key, size_bytes = @size_bytes, kinds_done = @kinds_total,
  kinds_total = @kinds_total, rows_written = @rows_written, completed_at = now(), expires_at = @expires_at,
  updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id AND state = 'building';

-- name: FailExport :execrows
-- Its job given up, with why, in words an owner reads.
UPDATE exports.exports
SET state = 'failed', error = @error, completed_at = now(), updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id AND state IN ('queued', 'building');

-- name: ExpireExport :execrows
-- Past its time, its archive deleted: no longer downloadable.
UPDATE exports.exports
SET state = 'expired', object_key = NULL, size_bytes = NULL, updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id AND state = 'ready';

-- name: FailStale :execrows
-- The workspace's export being made, failed if its build hasn't written since before: lost with every machine that
-- ran it, so asking again isn't refused for it forever.
UPDATE exports.exports
SET state = 'failed', error = @error, completed_at = now(), updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND state IN ('queued', 'building')
  AND updated_at < @before;

-- name: CreateImport :one
-- Waiting for its archive's upload: a second while one is under way breaks imports_active_key.
INSERT INTO exports.imports (id, requested_by, object_key, size_bytes, expires_at)
VALUES (@id, @requested_by, @object_key, @size_bytes, @expires_at)
RETURNING *;

-- name: Imports :many
-- The workspace's imports, the newest first, a page at a time: those before the cursor's (keyset pagination).
SELECT * FROM exports.imports
WHERE tenant_id = current_setting('app.tenant_id')::uuid
  AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: GetImport :one
SELECT * FROM exports.imports WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id;

-- name: ActiveImport :one
-- The workspace's import under way, if one is.
SELECT * FROM exports.imports
WHERE tenant_id = current_setting('app.tenant_id')::uuid
  AND state IN ('uploading', 'checking', 'checked', 'applying', 'undoing');

-- name: StartPhase :execrows
-- A phase begun, from its first kind, its summary and results of any run before cleared, from the states it starts
-- from: checking from uploading, checked or failed before applying; applying from checked.
UPDATE exports.imports
SET state = @state, phase = @phase, position = 0, line = 0, error = NULL, updated_at = now(),
  apply_started_at = CASE WHEN @phase = 'apply' THEN now() ELSE apply_started_at END
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id AND state = ANY(@from_states::text[]);

-- name: ClearKinds :exec
-- A phase's summary, before it runs.
DELETE FROM exports.import_kinds
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND import_id = @import_id AND phase = @phase;

-- name: ClearResults :exec
-- A phase's results, before it runs.
DELETE FROM exports.import_results
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND import_id = @import_id AND phase = @phase;

-- name: SetSource :exec
-- The archive's account of itself, from its manifest.
UPDATE exports.imports
SET source_workspace_id = @source_workspace_id, source_workspace_name = @source_workspace_name,
  source_export_id = @source_export_id, exported_at = @exported_at, updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id;

-- name: AddImportKind :exec
-- One kind of a phase's summary, once: a phase run again keeps the first.
INSERT INTO exports.import_kinds (import_id, phase, position, part, kind, description, imported, note, rows)
VALUES (@import_id, @phase, @position, @part, @kind, @description, @imported, @note, @rows)
ON CONFLICT (tenant_id, import_id, phase, position) DO NOTHING;

-- name: ImportKinds :many
SELECT * FROM exports.import_kinds
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND import_id = @import_id AND phase = @phase
ORDER BY position;

-- name: CountOutcomes :exec
-- A page's outcomes, added to its kind's.
UPDATE exports.import_kinds
SET creates = creates + @creates, updates = updates + @updates, unchanged = unchanged + @unchanged,
  skips = skips + @skips, invalid = invalid + @invalid
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND import_id = @import_id AND phase = @phase
  AND position = @position;

-- name: AddImportResult :exec
-- One row's result, once.
INSERT INTO exports.import_results (import_id, phase, position, line, source_id, outcome, target_id, diff, message)
VALUES (@import_id, @phase, @position, @line, @source_id, @outcome, sqlc.narg(target_id), sqlc.narg(diff),
  sqlc.narg(message))
ON CONFLICT (tenant_id, import_id, phase, position, line) DO NOTHING;

-- name: ImportResults :many
-- A phase's results, in the archive's order, a page at a time after the cursor's (position, line).
SELECT r.position, r.line, r.source_id, r.outcome, r.target_id, r.diff, r.message, k.part, k.kind
FROM exports.import_results r
JOIN exports.import_kinds k ON k.tenant_id = r.tenant_id AND k.import_id = r.import_id AND k.phase = r.phase
  AND k.position = r.position
WHERE r.tenant_id = current_setting('app.tenant_id')::uuid AND r.import_id = @import_id AND r.phase = @phase
  AND (sqlc.narg(after_position)::int IS NULL
       OR (r.position, r.line) > (sqlc.narg(after_position)::int, sqlc.narg(after_line)::bigint))
ORDER BY r.position, r.line
LIMIT @row_limit;

-- name: AdvanceImport :exec
-- How far its phase has come: the next row to send.
UPDATE exports.imports SET position = @position, line = @line, updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id;

-- name: FinishPhase :execrows
-- Its phase done: checked, or applied.
UPDATE exports.imports
SET state = @state, checked_at = CASE WHEN @state = 'checked' THEN now() ELSE checked_at END,
  applied_at = CASE WHEN @state = 'applied' THEN now() ELSE applied_at END, updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id AND state = @from_state;

-- name: FailImport :execrows
-- Given up on, saying why.
UPDATE exports.imports SET state = 'failed', error = @error, updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id
  AND state IN ('uploading', 'checking', 'applying', 'undoing');

-- name: StartUndo :execrows
-- Undoing, from applied, or failed while applying.
UPDATE exports.imports SET state = 'undoing', error = NULL, updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id
  AND (state = 'applied' OR (state = 'failed' AND apply_started_at IS NOT NULL));

-- name: FinishUndo :execrows
UPDATE exports.imports SET state = 'undone', undone_at = now(), updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id AND state = 'undoing';

-- name: DiscardImport :execrows
-- Discarded, before it's applied: by an owner, or once its archive expires.
UPDATE exports.imports SET state = 'discarded', updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id
  AND (state IN ('uploading', 'checked') OR (state = 'failed' AND apply_started_at IS NULL));
