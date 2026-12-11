-- Every query runs in a workspace's transaction (database.InTenant): none names a tenant. A deleted sender or template
-- is a tombstone, which every read but the changes feeds passes by.

-- name: GetSettings :one
SELECT window_start, window_end, time_zone, rate_per_minute, postal_address, version, updated_at
FROM messaging.settings;

-- name: LockSettings :one
-- The settings' version, their row locked for the write that follows; no row until the first change.
SELECT version FROM messaging.settings FOR UPDATE;

-- name: SaveSettings :one
INSERT INTO messaging.settings (window_start, window_end, time_zone, rate_per_minute, postal_address, updated_by)
VALUES (@window_start, @window_end, sqlc.narg(time_zone), @rate_per_minute, @postal_address, sqlc.narg(updated_by))
ON CONFLICT ON CONSTRAINT settings_pkey DO UPDATE
SET window_start = excluded.window_start, window_end = excluded.window_end, time_zone = excluded.time_zone,
    rate_per_minute = excluded.rate_per_minute, postal_address = excluded.postal_address,
    updated_by = excluded.updated_by, version = messaging.settings.version + 1, change_xid = pg_current_xact_id(),
    updated_at = now()
RETURNING window_start, window_end, time_zone, rate_per_minute, postal_address, version, updated_at;

-- name: CreateSender :one
-- A caller may name the sender's ID; one already taken writes nothing, and no row comes back.
INSERT INTO messaging.senders (id, channel, name, address, reply_to, is_default, registration, purposes, create_digest,
  created_by, updated_by)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), @channel, @name, @address, sqlc.narg(reply_to), @is_default,
  @registration, @purposes::text[], @create_digest, sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT ON CONSTRAINT senders_pkey DO NOTHING
RETURNING *;

-- name: GetSender :one
SELECT * FROM messaging.senders WHERE id = @id AND deleted_at IS NULL;

-- name: GetSenderAny :one
-- A sender as it is, deleted or not: for a create sent again, and a message naming one since removed.
SELECT * FROM messaging.senders WHERE id = @id;

-- name: DefaultSender :one
SELECT * FROM messaging.senders WHERE channel = @channel AND is_default AND deleted_at IS NULL;

-- name: SenderByAddress :one
SELECT * FROM messaging.senders WHERE channel = @channel AND address = @address AND deleted_at IS NULL;

-- name: LockSender :one
SELECT version FROM messaging.senders WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: ListSenders :many
SELECT * FROM messaging.senders
WHERE deleted_at IS NULL
  AND (sqlc.narg(channel)::text IS NULL OR channel = sqlc.narg(channel)::text)
  AND (sqlc.narg(after_id)::uuid IS NULL OR id > sqlc.narg(after_id)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: ClearDefaultSender :exec
-- The channel's default, given up for another.
UPDATE messaging.senders
SET is_default = false, version = version + 1, change_xid = pg_current_xact_id(), updated_at = now()
WHERE channel = @channel AND is_default AND deleted_at IS NULL AND id <> @keep;

-- name: UpdateSender :one
UPDATE messaging.senders
SET name = coalesce(sqlc.narg(name), name),
    reply_to = CASE WHEN @clear_reply_to::boolean THEN NULL ELSE coalesce(sqlc.narg(reply_to), reply_to) END,
    is_default = coalesce(sqlc.narg(is_default), is_default),
    purposes = coalesce(sqlc.narg(purposes)::text[], purposes),
    registration = coalesce(sqlc.narg(registration), registration),
    updated_by = sqlc.narg(updated_by),
    version = version + 1,
    change_xid = pg_current_xact_id(),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: DeleteSender :execrows
UPDATE messaging.senders
SET deleted_at = now(), is_default = false, version = version + 1, change_xid = pg_current_xact_id(),
    updated_by = sqlc.narg(updated_by), updated_at = now()
WHERE id = @id AND deleted_at IS NULL;

-- name: SenderChanges :many
SELECT * FROM messaging.senders
WHERE change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (change_xid, id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY change_xid, id
LIMIT @row_limit;

-- name: CreateTemplate :one
INSERT INTO messaging.templates (id, key, name, purpose, urgent, create_digest, created_by, updated_by)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), @key, @name, @purpose, @urgent, @create_digest,
  sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT ON CONSTRAINT templates_pkey DO NOTHING
RETURNING *;

-- name: AddTemplateVersion :one
INSERT INTO messaging.template_versions (template_id, number, email_subject, email_body, sms_body, created_by)
VALUES (@template_id, @number, @email_subject, @email_body, @sms_body, sqlc.narg(created_by))
RETURNING *;

-- name: GetTemplate :one
SELECT * FROM messaging.templates WHERE id = @id AND deleted_at IS NULL;

-- name: GetTemplateAny :one
SELECT * FROM messaging.templates WHERE id = @id;

-- name: TemplateByKey :one
SELECT * FROM messaging.templates WHERE key = @key AND deleted_at IS NULL;

-- name: LockTemplate :one
SELECT * FROM messaging.templates WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: GetTemplateVersion :one
SELECT * FROM messaging.template_versions WHERE template_id = @template_id AND number = @number;

-- name: TemplateVersions :many
-- A template's versions, newest first.
SELECT * FROM messaging.template_versions
WHERE template_id = @template_id
  AND (sqlc.narg(before)::integer IS NULL OR number < sqlc.narg(before)::integer)
ORDER BY number DESC
LIMIT @row_limit;

-- name: ListTemplates :many
SELECT * FROM messaging.templates
WHERE deleted_at IS NULL
  AND (sqlc.narg(purpose)::text IS NULL OR purpose = sqlc.narg(purpose)::text)
  AND (sqlc.narg(after_key)::text IS NULL OR key > sqlc.narg(after_key)::text)
ORDER BY key
LIMIT @row_limit;

-- name: UpdateTemplate :one
UPDATE messaging.templates
SET name = coalesce(sqlc.narg(name), name),
    urgent = coalesce(sqlc.narg(urgent), urgent),
    current_version = coalesce(sqlc.narg(current_version), current_version),
    updated_by = sqlc.narg(updated_by),
    version = version + 1,
    change_xid = pg_current_xact_id(),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: DeleteTemplate :execrows
UPDATE messaging.templates
SET deleted_at = now(), version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL;

-- name: TemplateChanges :many
SELECT * FROM messaging.templates
WHERE change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (change_xid, id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY change_xid, id
LIMIT @row_limit;

-- name: RecordConsent :one
INSERT INTO messaging.consents (id, address, channel, purpose, action, level, names_seller, method, source, evidence,
  contact_id, message_id, ip_address, ip_country, ip_region, ip_city, user_agent, recorded_by, create_digest,
  occurred_at)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), @address, @channel, @purpose, @action, sqlc.narg(level),
  @names_seller, @method, @source, @evidence, sqlc.narg(contact_id), sqlc.narg(message_id), sqlc.narg(ip_address),
  sqlc.narg(ip_country), sqlc.narg(ip_region), sqlc.narg(ip_city), sqlc.narg(user_agent), sqlc.narg(recorded_by), sqlc.narg(create_digest), coalesce(sqlc.narg(occurred_at)::timestamptz, now()))
ON CONFLICT ON CONSTRAINT consents_pkey DO NOTHING
RETURNING *;

-- name: GetConsent :one
SELECT * FROM messaging.consents WHERE id = @id;

-- name: CurrentConsent :one
-- The newest entry for an address, channel and purpose: what it has agreed to now.
SELECT * FROM messaging.consents
WHERE address = @address AND channel = @channel AND purpose = @purpose
ORDER BY occurred_at DESC, id DESC
LIMIT 1;

-- name: ListConsents :many
-- The ledger, newest first: an address's, a contact's, or the workspace's.
SELECT * FROM messaging.consents
WHERE (sqlc.narg(address)::text IS NULL OR address = sqlc.narg(address)::text)
  AND (sqlc.narg(contact_id)::uuid IS NULL OR contact_id = sqlc.narg(contact_id)::uuid)
  AND (sqlc.narg(before_id)::uuid IS NULL OR id < sqlc.narg(before_id)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: ConsentChanges :many
SELECT * FROM messaging.consents
WHERE change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (change_xid, id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY change_xid, id
LIMIT @row_limit;

-- name: Suppress :exec
-- An address suppressed on a channel, once: one already suppressed stays as it is.
INSERT INTO messaging.suppressions (address, channel, reason, message_id)
VALUES (@address, @channel, @reason, sqlc.narg(message_id))
ON CONFLICT (tenant_id, channel, address) WHERE lifted_at IS NULL DO NOTHING;

-- name: ActiveSuppression :one
SELECT * FROM messaging.suppressions WHERE address = @address AND channel = @channel AND lifted_at IS NULL;

-- name: CreateMessage :one
INSERT INTO messaging.messages (id, channel, purpose, urgent, sender_id, template_id, template_version, variables,
  to_address, contact_id, record_object, record_id, record_version, key, email_subject, body, segments, time_zone,
  region, not_before, expires_at, unsubscribe_hash, resend_of, create_digest, created_by)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), @channel, @purpose, @urgent, @sender_id, sqlc.narg(template_id),
  sqlc.narg(template_version), @variables, @to_address, sqlc.narg(contact_id), sqlc.narg(record_object),
  sqlc.narg(record_id), sqlc.narg(record_version), sqlc.narg(key), @email_subject, @body, sqlc.narg(segments),
  sqlc.narg(time_zone), sqlc.narg(region), coalesce(sqlc.narg(not_before)::timestamptz, now()), sqlc.narg(expires_at),
  sqlc.narg(unsubscribe_hash), sqlc.narg(resend_of), @create_digest, sqlc.narg(created_by))
ON CONFLICT DO NOTHING
RETURNING *;

-- name: GetMessage :one
SELECT * FROM messaging.messages WHERE id = @id;

-- name: MessageByKey :one
SELECT * FROM messaging.messages WHERE key = @key;

-- name: LockMessage :one
SELECT * FROM messaging.messages WHERE id = @id FOR UPDATE;

-- name: MessageByProviderID :one
SELECT * FROM messaging.messages WHERE provider_message_id = @provider_message_id FOR UPDATE;

-- name: MessageByUnsubscribe :one
SELECT * FROM messaging.messages WHERE unsubscribe_hash = @unsubscribe_hash;

-- name: ListMessages :many
-- Newest first: the workspace's, a contact's, a record's, by state or channel.
SELECT * FROM messaging.messages
WHERE (sqlc.narg(contact_id)::uuid IS NULL OR contact_id = sqlc.narg(contact_id)::uuid)
  AND (sqlc.narg(record_object)::text IS NULL
    OR (record_object = sqlc.narg(record_object)::text AND record_id = sqlc.narg(record_id)::text))
  AND (sqlc.narg(state)::text IS NULL OR state = sqlc.narg(state)::text)
  AND (sqlc.narg(channel)::text IS NULL OR channel = sqlc.narg(channel)::text)
  AND (sqlc.narg(before_id)::uuid IS NULL OR id < sqlc.narg(before_id)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: MessagesFor :many
-- Newest first, a contact's or any of several records': the timeline of a record and the people on it.
SELECT * FROM messaging.messages
WHERE ((sqlc.narg(contact_id)::uuid IS NOT NULL AND contact_id = sqlc.narg(contact_id)::uuid)
    OR (record_object = sqlc.narg(record_object)::text AND record_id = sqlc.narg(record_id)::text))
ORDER BY id DESC
LIMIT @row_limit;

-- name: SetMessageState :one
-- A message moved on: its state, why, when it may go and the outcome's fields, each left as it is when null.
UPDATE messaging.messages
SET state = @state,
    reason = sqlc.narg(reason),
    not_before = coalesce(sqlc.narg(not_before), not_before),
    attempts = attempts + @attempt::integer,
    provider = coalesce(sqlc.narg(provider), provider),
    provider_message_id = coalesce(sqlc.narg(provider_message_id), provider_message_id),
    error_code = sqlc.narg(error_code),
    decision = coalesce(sqlc.narg(decision), decision),
    sent_at = coalesce(sqlc.narg(sent_at), sent_at),
    delivered_at = coalesce(sqlc.narg(delivered_at), delivered_at),
    failed_at = coalesce(sqlc.narg(failed_at), failed_at),
    version = version + 1,
    change_xid = pg_current_xact_id(),
    updated_at = now()
WHERE id = @id
RETURNING *;

-- name: MessageChanges :many
SELECT * FROM messaging.messages
WHERE change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (change_xid, id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY change_xid, id
LIMIT @row_limit;

-- name: RecentAttempts :many
-- When an address was sent messages of a purpose since a time: what the rules' limits on attempts count.
SELECT sent_at::timestamptz AS sent_at FROM messaging.messages
WHERE to_address = @to_address AND purpose = @purpose AND sent_at >= @since::timestamptz AND id <> @id;

-- name: SentSince :one
-- How many messages the workspace has sent since a time: its rate.
SELECT count(*) FROM messaging.messages WHERE sent_at >= @since::timestamptz;

-- name: LogMessage :exec
INSERT INTO messaging.message_events (message_id, kind, reason, detail)
VALUES (@message_id, @kind, sqlc.narg(reason), @detail);

-- name: MessageLog :many
SELECT * FROM messaging.message_events WHERE message_id = @message_id ORDER BY id;

-- name: LatestTo :one
-- The newest message sent to an address on a channel: what a reply answers.
SELECT * FROM messaging.messages
WHERE to_address = @to_address AND channel = @channel AND sent_at IS NOT NULL
ORDER BY sent_at DESC, id DESC
LIMIT 1;

-- name: RecordInbound :one
INSERT INTO messaging.inbound_messages (sender_id, from_address, body, keyword, provider_message_id)
VALUES (sqlc.narg(sender_id), @from_address, @body, sqlc.narg(keyword), @provider_message_id)
ON CONFLICT (tenant_id, provider_message_id) DO NOTHING
RETURNING *;
