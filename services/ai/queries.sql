-- name: GetPolicy :one
-- The tenant's one policy: row-level security leaves no other.
SELECT * FROM ai.policies;

-- name: SetPolicy :one
INSERT INTO ai.policies (assistant_enabled, updated_by) VALUES (@assistant_enabled, @updated_by)
ON CONFLICT (tenant_id) DO UPDATE SET assistant_enabled = EXCLUDED.assistant_enabled,
  updated_by = EXCLUDED.updated_by, updated_at = now()
RETURNING *;

-- Conversations (conversations.go). Every query names the person: a conversation is theirs alone, so another's, in
-- the same workspace, is as missing as another workspace's.

-- name: CreateConversation :one
-- A conversation, on the model it keeps for its whole life.
INSERT INTO ai.conversations (user_id, purpose, title, model) VALUES (@user_id, @purpose, @title, @model)
RETURNING *;

-- name: PinConversationModel :exec
-- Gives a conversation started before conversations kept their model the one it keeps from now on: only if it has
-- none.
UPDATE ai.conversations SET model = @model
WHERE id = @id AND user_id = @user_id AND model = '';

-- name: HasMessages :one
-- Whether the conversation has any message yet: its first is seeded with what setup decided.
SELECT EXISTS (SELECT 1 FROM ai.messages WHERE conversation_id = @conversation_id)::boolean AS has_messages;

-- name: Conversation :one
SELECT * FROM ai.conversations WHERE id = @id AND user_id = @user_id;

-- name: Conversations :many
-- The person's conversations, newest first, a page at a time: those after the cursor's (keyset pagination).
SELECT * FROM ai.conversations
WHERE user_id = @user_id AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: TouchConversation :exec
-- Marks the conversation used, and gives it a title from its first message if it has none.
UPDATE ai.conversations
SET updated_at = now(), title = CASE WHEN title = '' THEN @title ELSE title END
WHERE id = @id AND user_id = @user_id;

-- name: DeleteConversation :execrows
DELETE FROM ai.conversations WHERE id = @id AND user_id = @user_id;

-- name: AddMessage :one
INSERT INTO ai.messages (conversation_id, role, blocks, raw)
SELECT c.id, @role, @blocks, sqlc.narg(raw)::jsonb
FROM ai.conversations c WHERE c.id = @conversation_id AND c.user_id = @user_id
RETURNING *;

-- name: Messages :many
-- A conversation's messages, oldest first: the person's own conversation alone. At most the last @row_limit.
SELECT * FROM (
  SELECT m.* FROM ai.messages m
  JOIN ai.conversations c ON c.tenant_id = m.tenant_id AND c.id = m.conversation_id
  WHERE m.conversation_id = @conversation_id AND c.user_id = @user_id
  ORDER BY m.id DESC
  LIMIT @row_limit
) last ORDER BY id;

-- name: AddUsage :exec
INSERT INTO ai.usage (user_id, conversation_id, provider, model, prompt_version, input_tokens, output_tokens,
                      cache_read_tokens, cache_write_tokens, cost_micros, priced, metered)
VALUES (@user_id, @conversation_id, @provider, @model, @prompt_version, @input_tokens, @output_tokens,
        @cache_read_tokens, @cache_write_tokens, @cost_micros, @priced, @metered);

-- Billing a call (billing.go): read and marked in the workspace, by the call's ID.

-- name: UsageToBill :one
-- A call queued for billing, as it is now: gone once its workspace's purge removed it.
SELECT id, provider, model, input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, created_at, billed_at
FROM ai.usage WHERE id = @id;

-- name: MarkUsageBilled :exec
-- Billing's ledger recorded the call: once.
UPDATE ai.usage SET billed_at = now() WHERE id = @id AND billed_at IS NULL;

-- name: SetModelChoice :one
-- The owners' choice of model for the workspace's metered AI work; a new choice is one they've not been told about.
INSERT INTO ai.policies (model_choice, updated_by) VALUES (@model_choice, @updated_by)
ON CONFLICT (tenant_id) DO UPDATE SET model_choice = EXCLUDED.model_choice, model_noticed = '',
  updated_by = EXCLUDED.updated_by, updated_at = now()
RETURNING *;

-- name: NoticeModel :execrows
-- Records that the owners were told their chosen model is deprecated: once, unless they choose it again.
UPDATE ai.policies SET model_noticed = @model_choice
WHERE model_choice = @model_choice AND model_noticed <> @model_choice;

-- name: RetireModelChoice :execrows
-- Clears a retired model from the choice, so the workspace's plan's default applies: only if it's still the choice.
UPDATE ai.policies SET model_choice = '', model_noticed = '', updated_at = now()
WHERE model_choice = @model_choice;

-- name: ChargeLimit :one
-- One message against a limit, by the generic cell rate algorithm (limits.go); refused, no row.
WITH expired AS (
  DELETE FROM ai.limits
  WHERE key IN (SELECT e.key FROM ai.limits e
                WHERE e.full_at < now() AND e.key <> sqlc.arg(key)
                ORDER BY e.full_at LIMIT 10 FOR UPDATE SKIP LOCKED)
)
INSERT INTO ai.limits AS l (key, full_at)
VALUES (sqlc.arg(key), now() + make_interval(secs => sqlc.arg(interval_seconds)::float8))
ON CONFLICT (tenant_id, key) DO UPDATE
SET full_at = greatest(l.full_at, now()) + make_interval(secs => sqlc.arg(interval_seconds)::float8)
WHERE greatest(l.full_at, now()) + make_interval(secs => sqlc.arg(interval_seconds)::float8)
      <= now() + make_interval(secs => sqlc.arg(window_seconds)::float8)
RETURNING l.full_at;

-- name: LimitRetryAfter :one
-- How many seconds until a refused limit allows one more: at least 1.
SELECT greatest(1, ceil(extract(epoch FROM full_at - now())
                        + sqlc.arg(interval_seconds)::float8 - sqlc.arg(window_seconds)::float8))::integer
FROM ai.limits WHERE key = sqlc.arg(key);

-- Proposals (proposals.go): each in one of the person's conversations, so theirs alone.

-- name: AddProposal :one
INSERT INTO ai.proposals (conversation_id, call_id, kind, payload, summary)
SELECT c.id, @call_id, @kind, @payload, @summary
FROM ai.conversations c WHERE c.id = @conversation_id AND c.user_id = @user_id
RETURNING *;

-- name: Proposals :many
-- A conversation's proposals, oldest first: the person's own conversation alone.
SELECT p.* FROM ai.proposals p
JOIN ai.conversations c ON c.tenant_id = p.tenant_id AND c.id = p.conversation_id
WHERE p.conversation_id = @conversation_id AND c.user_id = @user_id
ORDER BY p.id;

-- name: Proposal :one
-- One of the person's proposals, locked while it's decided.
SELECT p.* FROM ai.proposals p
JOIN ai.conversations c ON c.tenant_id = p.tenant_id AND c.id = p.conversation_id
WHERE p.id = @id AND p.conversation_id = @conversation_id AND c.user_id = @user_id
FOR UPDATE OF p;

-- name: DecideProposal :one
UPDATE ai.proposals SET status = @status, decided_at = now(), outcome = sqlc.narg(outcome)
WHERE id = @id AND status = 'pending'
RETURNING *;

-- name: DeletePolicy :exec
-- The tenant's policy gone: it has the default again, as an import's undo leaves a workspace that never set one.
DELETE FROM ai.policies;

-- name: LastUsed :one
-- When the person last used the assistant in the workspace, in a conversation other than this one: the latest of
-- their others' last use, or the epoch for none.
SELECT coalesce(max(updated_at), 'epoch'::timestamptz)::timestamptz AS last_used FROM ai.conversations
WHERE user_id = @user_id AND id <> @conversation_id;

-- What the workspace's AI used and cost (usage.go): its own, read in the workspace as every tenant query is.

-- name: UsageByModel :many
-- The tenant's usage from @since until @until, by provider, model and whether it's metered: costing most first.
SELECT provider, model, metered, count(*)::bigint AS calls,
       coalesce(sum(input_tokens), 0)::bigint AS input_tokens, coalesce(sum(output_tokens), 0)::bigint AS output_tokens,
       coalesce(sum(cache_read_tokens), 0)::bigint AS cache_read_tokens,
       coalesce(sum(cache_write_tokens), 0)::bigint AS cache_write_tokens,
       coalesce(sum(cost_micros), 0)::bigint AS cost_micros, count(*) FILTER (WHERE NOT priced)::bigint AS unpriced_calls
FROM ai.usage
WHERE created_at >= @since AND created_at < @until
GROUP BY provider, model, metered
ORDER BY cost_micros DESC, calls DESC, provider, model, metered;

-- name: UsageByDay :many
-- The tenant's usage from @since until @until, by its day in UTC and whether it's metered.
SELECT date_trunc('day', created_at AT TIME ZONE 'UTC')::date AS day, metered, count(*)::bigint AS calls,
       coalesce(sum(cost_micros), 0)::bigint AS cost_micros
FROM ai.usage
WHERE created_at >= @since AND created_at < @until
GROUP BY 1, 2
ORDER BY 1, 2;

-- The install's AI costs by workspace (usage.go): ai.monthly_costs, the aggregate kept for the operators' console, the
-- one place the service reads across workspaces.

-- name: MonthlyCosts :many
-- The month's workspaces, costing most first, a page at a time: those after the cursor's (keyset pagination).
SELECT * FROM ai.monthly_costs
WHERE month = @month
  AND (sqlc.narg(after_cost)::bigint IS NULL
       OR cost_micros < sqlc.narg(after_cost)::bigint
       OR (cost_micros = sqlc.narg(after_cost)::bigint AND workspace_id > sqlc.narg(after_workspace)::uuid))
ORDER BY cost_micros DESC, workspace_id
LIMIT @row_limit;
