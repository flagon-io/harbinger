-- Every query runs in a workspace's tenant (database.InTenant), so it never names one: row-level security keeps it to
-- the workspace's rows.

-- name: LockEndpoints :exec
-- One of a workspace's adds at a time, from the count to the new endpoint, so two at once can't both count under the
-- limit: the transaction's lock, released with it.
SELECT pg_advisory_xact_lock(hashtextextended('webhooks.endpoints:' || current_setting('app.tenant_id'), 0));

-- name: CountEndpoints :one
SELECT count(*) FROM webhooks.endpoints;

-- name: CreateEndpoint :one
-- With the ID given, or a new one: a client may name what it creates.
INSERT INTO webhooks.endpoints (id, url, description, active, event_types, created_by, create_digest)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), @url, @description, @active, @event_types, @created_by,
  @create_digest)
RETURNING *;

-- name: ListEndpoints :many
-- Newest first, a page after the cursor's endpoint (keyset pagination).
SELECT * FROM webhooks.endpoints
WHERE sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid
ORDER BY id DESC
LIMIT @row_limit;

-- name: GetEndpoint :one
SELECT * FROM webhooks.endpoints WHERE id = @id;

-- name: EndpointByURL :one
-- The workspace's first webhook to this URL: the one an imported webhook matches, where none was imported.
SELECT * FROM webhooks.endpoints WHERE url = @url ORDER BY id LIMIT 1;

-- name: UpdateEndpoint :one
-- Each change is the webhook's next version; given the version expected (If-Match), only a webhook still at it
-- changes, and none comes back otherwise.
UPDATE webhooks.endpoints
SET url = coalesce(sqlc.narg(url), url),
    description = coalesce(sqlc.narg(description), description),
    active = coalesce(sqlc.narg(active), active),
    event_types = coalesce(sqlc.narg(event_types)::text[], event_types),
    version = version + 1,
    updated_at = now()
WHERE id = @id AND (sqlc.narg(expected)::integer IS NULL OR version = sqlc.narg(expected)::integer)
RETURNING *;

-- name: DeleteEndpoint :execrows
-- Given the version expected (If-Match), only a webhook still at it.
DELETE FROM webhooks.endpoints WHERE id = @id
  AND (sqlc.narg(expected)::integer IS NULL OR version = sqlc.narg(expected)::integer);

-- name: CreateSecret :one
-- A new signing secret, sealed, its ID given: it's sealed with the ID as associated data.
INSERT INTO webhooks.secrets (id, endpoint_id, sealed_secret, secret_hint)
VALUES (@id, @endpoint_id, @sealed_secret, @secret_hint)
RETURNING *;

-- name: SecretsToReseal :many
-- The workspace's secrets that aren't sealed under the current key (prefix, secretbox.Prefix's), or aren't sealed at
-- all, a page after the cursor's.
SELECT * FROM webhooks.secrets
WHERE (sealed_secret IS NULL OR substring(sealed_secret FOR octet_length(@prefix::bytea)) <> @prefix::bytea)
  AND id > @after::uuid
ORDER BY id
LIMIT @row_limit;

-- name: ResealSecret :exec
-- A secret sealed again, under the current key: one stored as it was is cleared as it's sealed, its hint kept.
UPDATE webhooks.secrets
SET sealed_secret = @sealed_secret, secret_hint = coalesce(secret_hint, sqlc.narg(secret_hint)), secret = NULL
WHERE id = @id;

-- name: HasSecrets :one
SELECT EXISTS (SELECT 1 FROM webhooks.secrets);

-- name: DropRetiringSecrets :exec
-- A rotation's first step: a secret already on its way out stops at once, so at most two sign at a time.
DELETE FROM webhooks.secrets WHERE endpoint_id = @endpoint_id AND expires_at IS NOT NULL;

-- name: RetireCurrentSecret :one
-- A rotation's second: the current secret keeps signing until expires_at, beside the new one.
UPDATE webhooks.secrets SET expires_at = @expires_at::timestamptz
WHERE endpoint_id = @endpoint_id AND expires_at IS NULL
RETURNING *;

-- name: LiveSecrets :many
-- The secrets that sign an endpoint's deliveries now, or every listed endpoint's: the current one, and one being
-- retired until it expires. Newest first.
SELECT * FROM webhooks.secrets
WHERE endpoint_id = ANY(@endpoint_ids::uuid[]) AND (expires_at IS NULL OR expires_at > @now::timestamptz)
ORDER BY endpoint_id, id DESC;

-- name: CreateDelivery :one
INSERT INTO webhooks.deliveries (endpoint_id, event_id, event_type, payload, redelivery_of, next_attempt_at)
VALUES (@endpoint_id, @event_id, @event_type, @payload, sqlc.narg(redelivery_of), @next_attempt_at)
RETURNING *;

-- name: EndpointsFor :many
-- The workspace's active endpoints subscribed to an event type, the oldest first.
SELECT id FROM webhooks.endpoints WHERE active AND @event_type::text = ANY(event_types) ORDER BY id;

-- name: CreateEventDelivery :one
-- An event's delivery to an endpoint, unless it has one: then no row.
INSERT INTO webhooks.deliveries (endpoint_id, event_id, event_type, payload, next_attempt_at)
VALUES (@endpoint_id, @event_id, @event_type, @payload, @next_attempt_at)
ON CONFLICT (tenant_id, endpoint_id, event_id) WHERE redelivery_of IS NULL DO NOTHING
RETURNING *;

-- name: ListDeliveries :many
-- An endpoint's deliveries, newest first, a page after the cursor's.
SELECT * FROM webhooks.deliveries
WHERE endpoint_id = @endpoint_id AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: GetDelivery :one
SELECT * FROM webhooks.deliveries WHERE endpoint_id = @endpoint_id AND id = @id;

-- name: LastAttempts :many
-- Each listed delivery's latest attempt.
SELECT DISTINCT ON (delivery_id) * FROM webhooks.attempts
WHERE delivery_id = ANY(@delivery_ids::uuid[])
ORDER BY delivery_id, id DESC;

-- name: Attempts :many
-- A delivery's attempts, first to last.
SELECT * FROM webhooks.attempts WHERE delivery_id = @delivery_id ORDER BY id;

-- name: ExpireDeliveries :execrows
-- Removes up to row_limit of the transaction's workspace's deliveries made before cutoff, oldest first, their attempts
-- with them: retention's batch (retention.go), once it's asked for the workspace's legal holds.
DELETE FROM webhooks.deliveries
WHERE id IN (SELECT d.id FROM webhooks.deliveries d
             WHERE d.tenant_id = current_setting('app.tenant_id')::uuid AND d.created_at < @cutoff
             ORDER BY d.created_at LIMIT @row_limit);

-- name: HasEndpoints :one
-- Whether the transaction's workspace has a webhook: with none, it has no deliveries either (they go with their
-- webhook), and its retention job stops until it has one again.
SELECT EXISTS (SELECT 1 FROM webhooks.endpoints WHERE tenant_id = current_setting('app.tenant_id')::uuid);

-- name: FailPending :many
-- Ends an endpoint's pending deliveries as failed: it's been switched off, so they won't be sent. Their IDs, for
-- their jobs to be cancelled.
UPDATE webhooks.deliveries SET state = 'failed', next_attempt_at = NULL, updated_at = now()
WHERE endpoint_id = @endpoint_id AND state = 'pending'
RETURNING id;

-- name: DeliveryToSend :one
-- A delivery its job is sending, in its workspace, with where it goes.
SELECT sqlc.embed(d), e.url, e.active
FROM webhooks.deliveries d
JOIN webhooks.endpoints e ON e.tenant_id = d.tenant_id AND e.id = d.endpoint_id
WHERE d.id = @id;

-- name: CreateAttempt :one
INSERT INTO webhooks.attempts (delivery_id, attempted_at, request_headers, response_status, response_headers,
  response_body, response_body_truncated, duration_ms, outcome, error)
VALUES (@delivery_id, @attempted_at, @request_headers, sqlc.narg(response_status), sqlc.narg(response_headers),
  sqlc.narg(response_body), @response_body_truncated, @duration_ms, @outcome, sqlc.narg(error))
RETURNING *;

-- name: SettleDelivery :exec
-- Where a delivery stands after an attempt: pending with its next due, or done.
UPDATE webhooks.deliveries
SET state = @state, attempts = @attempts, next_attempt_at = sqlc.narg(next_attempt_at), updated_at = now()
WHERE id = @id;

-- A workspace's export (export.go): its webhooks, their deliveries and each delivery's attempts, a page at a time by
-- a keyset its indexes keep, in the transaction's workspace. Never a secret, nor the headers each attempt sent.

-- name: ExportEndpoints :many
SELECT id, url, description, active, event_types, created_by, created_at, updated_at, version FROM webhooks.endpoints
WHERE tenant_id = current_setting('app.tenant_id')::uuid
  AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: ExportDeliveries :many
SELECT id, endpoint_id, event_id, event_type, payload, redelivery_of, state, attempts, next_attempt_at, created_at,
  updated_at
FROM webhooks.deliveries
WHERE tenant_id = current_setting('app.tenant_id')::uuid
  AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: ExportAttempts :many
SELECT id, delivery_id, attempted_at, response_status, response_body, response_body_truncated, duration_ms, outcome,
  error
FROM webhooks.attempts
WHERE tenant_id = current_setting('app.tenant_id')::uuid
  AND (sqlc.narg(after_delivery)::uuid IS NULL
       OR (delivery_id, id) > (sqlc.narg(after_delivery)::uuid, sqlc.narg(after_id)::uuid))
ORDER BY delivery_id, id
LIMIT @row_limit;
