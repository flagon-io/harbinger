-- AI usage reaches billing's ledger (docs/engineering/assistant.md#what-it-costs): each metered call's cost is recorded
-- under the catalog's `ai` meter, through billing's client, by a job of the service's own (billing.go), one a call,
-- which retries until billing answers and then marks the call billed. A call is billable when it's metered (the
-- workspace's own work, never setup and help), priced (a model without a price is never billed as if it cost
-- nothing) and cost something.
--
-- The job is queued by a trigger on ai.usage, in the statement that records the call, as ai.monthly_costs is kept: so
-- no path, the code before this one's included while both run, can record a billable call and leave it unbilled. It
-- goes in the service's own queue (internal/jobs: ai.jobs, which migrate applies before these), one per call, keyed
-- by the call's ID, its payload the workspace's and the call's IDs alone. A runner without the kind leaves it waiting.
--
-- The calls recorded before this one are queued too, so the month's AI usage counts what was already used: read as
-- the owner, past row-level security for that statement alone, the policy forced again before the transaction ends.
--
-- Expand only: a nullable column and a trigger the code before this one never sees.

-- +goose Up
-- When billing's ledger recorded the call; null for one not yet, and for one never billed.
ALTER TABLE ai.usage ADD COLUMN billed_at timestamptz;

-- +goose StatementBegin
CREATE FUNCTION ai.bill_usage() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO ai.jobs (kind, key, payload)
  SELECT 'ai.usage_billing', id::text, jsonb_build_object('workspace_id', tenant_id, 'usage_id', id)
  FROM added
  WHERE metered AND priced AND cost_micros > 0 AND billed_at IS NULL
  ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER usage_billed AFTER INSERT ON ai.usage REFERENCING NEW TABLE AS added
  FOR EACH STATEMENT EXECUTE FUNCTION ai.bill_usage();

ALTER TABLE ai.usage NO FORCE ROW LEVEL SECURITY;
INSERT INTO ai.jobs (kind, key, payload)
SELECT 'ai.usage_billing', id::text, jsonb_build_object('workspace_id', tenant_id, 'usage_id', id)
FROM ai.usage
WHERE metered AND priced AND cost_micros > 0 AND billed_at IS NULL
ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
ALTER TABLE ai.usage FORCE ROW LEVEL SECURITY;
