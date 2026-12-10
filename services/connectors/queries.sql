-- name: CreateConnection :one
INSERT INTO connectors.connections (id, connector, user_id, connected_by, account_id, account_email, scopes,
  sealed_access_token, access_token_expires_at, sealed_refresh_token, last_success_at)
VALUES (sqlc.arg(id), sqlc.arg(connector), sqlc.narg(user_id), sqlc.arg(connected_by), sqlc.arg(account_id),
  sqlc.arg(account_email), sqlc.arg(scopes)::text[], sqlc.arg(sealed_access_token), sqlc.narg(access_token_expires_at),
  sqlc.narg(sealed_refresh_token), now())
RETURNING id, connector, user_id, connected_by, account_id, account_email, scopes, status, access_token_expires_at,
  last_success_at, last_synced_at, last_error, last_error_at, last_test, last_tested_at, version, created_at,
  updated_at, deleted_at, sealed_access_token, sealed_refresh_token, channel_id, channel_resource, channel_expires_at;

-- name: Reconnect :one
-- A connection authorized again, by the same account: fresh tokens and scopes, and whatever stopped it, cleared.
UPDATE connectors.connections
SET scopes = sqlc.arg(scopes)::text[], account_email = sqlc.arg(account_email),
  sealed_access_token = sqlc.arg(sealed_access_token), access_token_expires_at = sqlc.narg(access_token_expires_at),
  sealed_refresh_token = COALESCE(sqlc.narg(sealed_refresh_token), sealed_refresh_token), status = 'active',
  last_error = NULL, last_error_at = NULL, last_success_at = now(), version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING id, connector, user_id, connected_by, account_id, account_email, scopes, status, access_token_expires_at,
  last_success_at, last_synced_at, last_error, last_error_at, last_test, last_tested_at, version, created_at,
  updated_at, deleted_at, sealed_access_token, sealed_refresh_token, channel_id, channel_resource, channel_expires_at;

-- name: GetConnection :one
SELECT id, connector, user_id, connected_by, account_id, account_email, scopes, status, access_token_expires_at,
  last_success_at, last_synced_at, last_error, last_error_at, last_test, last_tested_at, version, created_at,
  updated_at, deleted_at, sealed_access_token, sealed_refresh_token, channel_id, channel_resource, channel_expires_at
FROM connectors.connections
WHERE id = sqlc.arg(id);

-- name: LockConnection :one
-- The connection, held until the transaction ends: refreshing its tokens is one machine's at a time.
SELECT id, connector, user_id, connected_by, account_id, account_email, scopes, status, access_token_expires_at,
  last_success_at, last_synced_at, last_error, last_error_at, last_test, last_tested_at, version, created_at,
  updated_at, deleted_at, sealed_access_token, sealed_refresh_token, channel_id, channel_resource, channel_expires_at
FROM connectors.connections
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
FOR UPDATE;

-- name: FindLiveConnection :one
SELECT id FROM connectors.connections
WHERE connector = sqlc.arg(connector)
  AND COALESCE(user_id, '00000000-0000-0000-0000-000000000000'::uuid)
    = COALESCE(sqlc.narg(user_id)::uuid, '00000000-0000-0000-0000-000000000000'::uuid)
  AND account_id = sqlc.arg(account_id) AND deleted_at IS NULL;

-- name: ListConnections :many
-- The workspace's live connections, newest first: a member's own (mine), the workspace's (workspace), or both. A
-- member's own is theirs alone: nobody else lists it, owners and admins included.
SELECT id, connector, user_id, connected_by, account_id, account_email, scopes, status, access_token_expires_at,
  last_success_at, last_synced_at, last_error, last_error_at, last_test, last_tested_at, version, created_at,
  updated_at, deleted_at, sealed_access_token, sealed_refresh_token, channel_id, channel_resource, channel_expires_at
FROM connectors.connections
WHERE deleted_at IS NULL
  AND (user_id = sqlc.narg(mine)::uuid OR (sqlc.arg(workspace)::boolean AND user_id IS NULL))
  AND (NOT sqlc.arg(has_after)::boolean OR id < sqlc.arg(after)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(row_limit);

-- name: ConnectionChanges :many
-- Connections changed after the cursor, tombstones included, in the order their transactions began, up to the oldest
-- one still running: a change committing late is never skipped.
SELECT id, connector, user_id, connected_by, account_id, account_email, scopes, status, access_token_expires_at,
  last_success_at, last_synced_at, last_error, last_error_at, last_test, last_tested_at, version, created_at,
  updated_at, deleted_at, sealed_access_token, sealed_refresh_token, channel_id, channel_resource, channel_expires_at,
  changed_xid::text::bigint AS changed
FROM connectors.connections
WHERE (changed_xid, id) > (sqlc.arg(after_xid)::text::xid8, sqlc.arg(after_id)::uuid)
  AND changed_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (user_id = sqlc.narg(mine)::uuid OR (sqlc.arg(workspace)::boolean AND user_id IS NULL))
ORDER BY changed_xid, id
LIMIT sqlc.arg(row_limit);

-- name: SyncableConnections :many
-- A member's live calendar connections, which their calendar entries are written to.
SELECT id, connector FROM connectors.connections
WHERE user_id = sqlc.arg(user_id)::uuid AND connector = ANY(sqlc.arg(connectors)::text[]) AND deleted_at IS NULL
  AND status = 'active';

-- name: SaveTokens :exec
UPDATE connectors.connections
SET sealed_access_token = sqlc.arg(sealed_access_token), access_token_expires_at = sqlc.narg(access_token_expires_at),
  sealed_refresh_token = COALESCE(sqlc.narg(sealed_refresh_token), sealed_refresh_token)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: MarkWorked :exec
-- It worked: its error cleared, and when, kept.
UPDATE connectors.connections
SET last_success_at = now(), last_error = NULL, last_error_at = NULL,
  last_synced_at = CASE WHEN sqlc.arg(synced)::boolean THEN now() ELSE last_synced_at END,
  version = CASE WHEN last_error IS NOT NULL THEN version + 1 ELSE version END
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: MarkFailed :exec
-- It failed, saying why in our words; reauthorize when the other side no longer takes its tokens.
UPDATE connectors.connections
SET last_error = sqlc.arg(last_error)::text, last_error_at = now(),
  status = CASE WHEN sqlc.arg(reauthorize)::boolean THEN 'reauthorize' ELSE status END,
  version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: SaveTest :exec
UPDATE connectors.connections
SET last_test = sqlc.arg(last_test), last_tested_at = now(), version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: Tombstone :one
-- Disconnects it: its tokens and its notification channel gone, a tombstone left for the changes feed.
UPDATE connectors.connections
SET sealed_access_token = NULL, sealed_refresh_token = NULL, access_token_expires_at = NULL, deleted_at = now(),
  channel_id = NULL, channel_resource = NULL, channel_token_hash = NULL, channel_expires_at = NULL,
  version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING id;

-- name: SealedConnections :many
-- A page of the workspace's live tokens not sealed under the current key, for re-sealing.
SELECT id, sealed_access_token, sealed_refresh_token FROM connectors.connections
WHERE deleted_at IS NULL AND id > sqlc.arg(after)::uuid
  AND ((sealed_access_token IS NOT NULL AND substring(sealed_access_token FROM 1 FOR octet_length(sqlc.arg(prefix)::bytea)) <> sqlc.arg(prefix)::bytea)
    OR (sealed_refresh_token IS NOT NULL AND substring(sealed_refresh_token FROM 1 FOR octet_length(sqlc.arg(prefix)::bytea)) <> sqlc.arg(prefix)::bytea))
ORDER BY id
LIMIT sqlc.arg(row_limit);

-- name: ResealTokens :exec
UPDATE connectors.connections
SET sealed_access_token = sqlc.narg(sealed_access_token), sealed_refresh_token = sqlc.narg(sealed_refresh_token)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: HasLiveConnections :one
SELECT EXISTS (SELECT 1 FROM connectors.connections WHERE deleted_at IS NULL);

-- name: CreateRequest :exec
INSERT INTO connectors.connection_requests (id, connection_id, connector, user_id, personal, state_hash, binding_hash,
  sealed_verifier, return_to, expires_at)
VALUES (sqlc.arg(id), sqlc.arg(connection_id), sqlc.arg(connector), sqlc.arg(user_id), sqlc.arg(personal),
  sqlc.arg(state_hash), sqlc.arg(binding_hash), sqlc.arg(sealed_verifier), sqlc.arg(return_to), sqlc.arg(expires_at));

-- name: SpendRequest :one
-- The request this state started, once: spent as it's read, so a state works once.
DELETE FROM connectors.connection_requests
WHERE state_hash = sqlc.arg(state_hash)
RETURNING id, connection_id, connector, user_id, personal, binding_hash, sealed_verifier, return_to, expires_at;

-- name: ClearExpiredRequests :exec
DELETE FROM connectors.connection_requests WHERE expires_at < now() - interval '1 hour';

-- name: AddActivity :exec
INSERT INTO connectors.activity (connection_id, kind, outcome, summary, duration_ms, by_user)
VALUES (sqlc.arg(connection_id), sqlc.arg(kind), sqlc.arg(outcome), sqlc.arg(summary), sqlc.arg(duration_ms),
  sqlc.narg(by_user));

-- name: PruneActivity :exec
-- Keeps a connection's newest 50 from the last 30 days.
DELETE FROM connectors.activity a
WHERE a.connection_id = sqlc.arg(connection_id)
  AND (a.at < now() - interval '30 days' OR a.id IN (
    SELECT id FROM connectors.activity b WHERE b.connection_id = sqlc.arg(connection_id) ORDER BY b.id DESC OFFSET 50));

-- name: ListActivity :many
SELECT id, connection_id, at, kind, outcome, summary, duration_ms, by_user
FROM connectors.activity
WHERE connection_id = sqlc.arg(connection_id) AND (NOT sqlc.arg(has_after)::boolean OR id < sqlc.arg(after)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(row_limit);

-- name: GetCursor :one
SELECT cursor, full_at FROM connectors.cursors
WHERE connection_id = sqlc.arg(connection_id) AND stream = sqlc.arg(stream);

-- name: SaveCursor :exec
INSERT INTO connectors.cursors (connection_id, stream, cursor, full_at)
VALUES (sqlc.arg(connection_id), sqlc.arg(stream), sqlc.arg(cursor), now())
ON CONFLICT (tenant_id, connection_id, stream) DO UPDATE
SET cursor = EXCLUDED.cursor, updated_at = now(),
  full_at = CASE WHEN sqlc.arg(whole)::boolean THEN now() ELSE connectors.cursors.full_at END;

-- name: ClearCursor :exec
DELETE FROM connectors.cursors WHERE connection_id = sqlc.arg(connection_id) AND stream = sqlc.arg(stream);

-- name: GetLink :one
SELECT connection_id, stream, local_id, external_id, external_version, local_version, digest
FROM connectors.links
WHERE connection_id = sqlc.arg(connection_id) AND stream = sqlc.arg(stream) AND local_id = sqlc.arg(local_id);

-- name: LinkByExternalID :one
SELECT connection_id, stream, local_id, external_id, external_version, local_version, digest
FROM connectors.links
WHERE connection_id = sqlc.arg(connection_id) AND stream = sqlc.arg(stream) AND external_id = sqlc.arg(external_id);

-- name: SaveLink :exec
INSERT INTO connectors.links (connection_id, stream, local_id, external_id, external_version, local_version, digest)
VALUES (sqlc.arg(connection_id), sqlc.arg(stream), sqlc.arg(local_id), sqlc.arg(external_id),
  sqlc.arg(external_version), sqlc.arg(local_version), sqlc.arg(digest))
ON CONFLICT (tenant_id, connection_id, stream, local_id) DO UPDATE
SET external_id = EXCLUDED.external_id, external_version = EXCLUDED.external_version,
  local_version = EXCLUDED.local_version, digest = EXCLUDED.digest, updated_at = now();

-- name: DeleteLink :exec
DELETE FROM connectors.links
WHERE connection_id = sqlc.arg(connection_id) AND stream = sqlc.arg(stream) AND local_id = sqlc.arg(local_id);

-- name: UpsertBusyTime :exec
-- A busy time read from a calendar: made, or moved if its times changed; brought back if it had been removed.
INSERT INTO connectors.busy_times (connection_id, user_id, external_id, start_at, end_at, test)
VALUES (sqlc.arg(connection_id), sqlc.arg(user_id), sqlc.arg(external_id), sqlc.arg(start_at), sqlc.arg(end_at), sqlc.arg(test))
ON CONFLICT (tenant_id, connection_id, external_id) DO UPDATE
SET start_at = EXCLUDED.start_at, end_at = EXCLUDED.end_at, deleted_at = NULL,
  version = connectors.busy_times.version + 1
WHERE connectors.busy_times.start_at <> EXCLUDED.start_at OR connectors.busy_times.end_at <> EXCLUDED.end_at
  OR connectors.busy_times.deleted_at IS NOT NULL;

-- name: RemoveBusyTime :exec
UPDATE connectors.busy_times SET deleted_at = now(), version = version + 1
WHERE connection_id = sqlc.arg(connection_id) AND external_id = sqlc.arg(external_id) AND deleted_at IS NULL;

-- name: RemoveBusyTimesNotSeen :execrows
-- After reading a calendar whole: what it no longer has, removed.
UPDATE connectors.busy_times SET deleted_at = now(), version = version + 1
WHERE connection_id = sqlc.arg(connection_id) AND deleted_at IS NULL
  AND NOT (external_id = ANY(sqlc.arg(seen)::text[]));

-- name: RemoveConnectionBusyTimes :exec
UPDATE connectors.busy_times SET deleted_at = now(), version = version + 1
WHERE connection_id = sqlc.arg(connection_id) AND deleted_at IS NULL;

-- name: ListBusyTimes :many
-- Members' busy times overlapping [start_at, end_at), earliest first.
SELECT id, connection_id, user_id, start_at, end_at, test, version, updated_at
FROM connectors.busy_times
WHERE user_id = ANY(sqlc.arg(user_ids)::uuid[]) AND deleted_at IS NULL
  AND start_at < sqlc.arg(end_at) AND end_at > sqlc.arg(start_at)
ORDER BY start_at, id
LIMIT 1000;

-- name: BusyTimesPage :many
-- A member's busy times overlapping [start_at, end_at), earliest first, a page after a key.
SELECT id, connection_id, user_id, start_at, end_at, test, version, updated_at
FROM connectors.busy_times
WHERE user_id = sqlc.arg(user_id) AND deleted_at IS NULL
  AND start_at < sqlc.arg(end_at) AND end_at > sqlc.arg(start_at)
  AND (NOT sqlc.arg(has_after)::boolean OR (start_at, id) > (sqlc.arg(after_start)::timestamptz, sqlc.arg(after_id)::uuid))
ORDER BY start_at, id
LIMIT sqlc.arg(row_limit);

-- name: BusyTimeChanges :many
SELECT id, connection_id, user_id, start_at, end_at, test, version, updated_at, deleted_at, changed_xid::text::bigint AS changed
FROM connectors.busy_times
WHERE (changed_xid, id) > (sqlc.arg(after_xid)::text::xid8, sqlc.arg(after_id)::uuid)
  AND changed_xid < pg_snapshot_xmin(pg_current_snapshot())
ORDER BY changed_xid, id
LIMIT sqlc.arg(row_limit);

-- name: PutCalendarEntry :one
-- An entry made with the caller's ID, or changed: its version bumped only when something changed.
INSERT INTO connectors.calendar_entries (id, user_id, source, source_id, title, description, location, start_at, end_at)
VALUES (sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(source), sqlc.arg(source_id), sqlc.arg(title), sqlc.arg(description),
  sqlc.arg(location), sqlc.arg(start_at), sqlc.arg(end_at))
ON CONFLICT (id) DO UPDATE
SET user_id = EXCLUDED.user_id, title = EXCLUDED.title, description = EXCLUDED.description,
  location = EXCLUDED.location, start_at = EXCLUDED.start_at, end_at = EXCLUDED.end_at, deleted_at = NULL,
  version = connectors.calendar_entries.version + 1
WHERE (connectors.calendar_entries.user_id, connectors.calendar_entries.title, connectors.calendar_entries.description,
    connectors.calendar_entries.location, connectors.calendar_entries.start_at, connectors.calendar_entries.end_at,
    connectors.calendar_entries.deleted_at IS NULL)
  IS DISTINCT FROM (EXCLUDED.user_id, EXCLUDED.title, EXCLUDED.description, EXCLUDED.location, EXCLUDED.start_at,
    EXCLUDED.end_at, true)
RETURNING id, user_id, source, source_id, title, description, location, start_at, end_at, version, created_at,
  updated_at, deleted_at;

-- name: GetCalendarEntry :one
SELECT id, user_id, source, source_id, title, description, location, start_at, end_at, version, created_at,
  updated_at, deleted_at
FROM connectors.calendar_entries
WHERE id = sqlc.arg(id);

-- name: CalendarEntryBySource :one
SELECT id, user_id, source, source_id, title, description, location, start_at, end_at, version, created_at,
  updated_at, deleted_at
FROM connectors.calendar_entries
WHERE source = sqlc.arg(source) AND source_id = sqlc.arg(source_id);

-- name: RemoveCalendarEntry :one
UPDATE connectors.calendar_entries SET deleted_at = now(), version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING id, user_id, source, source_id, title, description, location, start_at, end_at, version, created_at,
  updated_at, deleted_at;

-- name: ListCalendarEntries :many
SELECT id, user_id, source, source_id, title, description, location, start_at, end_at, version, created_at,
  updated_at, deleted_at
FROM connectors.calendar_entries
WHERE user_id = sqlc.arg(user_id) AND deleted_at IS NULL
  AND start_at < sqlc.arg(end_at) AND end_at > sqlc.arg(start_at)
  AND (NOT sqlc.arg(has_after)::boolean OR (start_at, id) > (sqlc.arg(after_start)::timestamptz, sqlc.arg(after_id)::uuid))
ORDER BY start_at, id
LIMIT sqlc.arg(row_limit);

-- name: MemberEntries :many
-- A member's entries still to come, and those that ended in the last day, for writing to a calendar newly connected.
SELECT id FROM connectors.calendar_entries
WHERE user_id = sqlc.arg(user_id) AND deleted_at IS NULL AND end_at > now() - interval '1 day'
ORDER BY start_at
LIMIT 500;

-- name: CalendarEntryChanges :many
SELECT id, user_id, source, source_id, title, description, location, start_at, end_at, version, created_at,
  updated_at, deleted_at, changed_xid::text::bigint AS changed
FROM connectors.calendar_entries
WHERE (changed_xid, id) > (sqlc.arg(after_xid)::text::xid8, sqlc.arg(after_id)::uuid)
  AND changed_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(only_user)::uuid IS NULL OR user_id = sqlc.narg(only_user)::uuid)
ORDER BY changed_xid, id
LIMIT sqlc.arg(row_limit);

-- name: LinksOfLocal :many
-- Every connection's link to one of our records on a stream.
SELECT connection_id, stream, local_id, external_id, external_version, local_version, digest
FROM connectors.links
WHERE stream = sqlc.arg(stream) AND local_id = sqlc.arg(local_id);

-- name: SaveChannel :exec
-- The calendar's notification channel, made or renewed: the provider's IDs for it, its token's hash, when it ends.
UPDATE connectors.connections
SET channel_id = sqlc.arg(channel_id)::text, channel_resource = sqlc.arg(channel_resource)::text,
  channel_token_hash = sqlc.arg(channel_token_hash)::bytea,
  channel_expires_at = sqlc.arg(channel_expires_at)::timestamptz, version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: ClearChannel :exec
-- The calendar's notification channel, ended: it's read on its turns alone.
UPDATE connectors.connections
SET channel_id = NULL, channel_resource = NULL, channel_token_hash = NULL, channel_expires_at = NULL,
  version = version + 1
WHERE id = sqlc.arg(id) AND channel_id IS NOT NULL;

-- name: LookUpNotified :exec
-- Acting for no workspace, for this transaction alone, naming a connection: what shows its row (the notified
-- policy), to check a notification to it, and nothing else.
SELECT set_config('app.notified_connection', sqlc.arg(id)::uuid::text, true);

-- name: NotifiedConnection :one
-- The named connection (LookUpNotified), live: its workspace, and its notification channel.
SELECT tenant_id, connector, channel_id, channel_token_hash FROM connectors.connections
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;
