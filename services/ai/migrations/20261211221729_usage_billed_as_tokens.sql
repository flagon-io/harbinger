-- AI usage reaches billing's ledger as tokens (docs/engineering/assistant.md#what-it-costs): each billable call is
-- recorded as what it used, one event a kind of token (input, output, cache read, cache write), its model a dimension,
-- and billing prices the tokens when it works a month out. A measurement, never money: prices change, and the same
-- tokens may be rated more than once.
--
-- The job doing it is a new kind, ai.usage_metering, so the code before this one, which records dollars, never runs
-- it: its runner leaves a kind it doesn't have waiting. The trigger queues the new kind from now on; the old kind's
-- jobs still waiting are removed; and every billable call is unbilled and queued again, since billing's migration of
-- the same day removed the dollars recorded for them. Read as the owner, past row-level security for those statements
-- alone, the policy forced again before the transaction ends.
--
-- Expand only: the trigger's function replaced, and jobs the code before this one never runs.

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ai.bill_usage() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO ai.jobs (kind, key, payload)
  SELECT 'ai.usage_metering', id::text, jsonb_build_object('workspace_id', tenant_id, 'usage_id', id)
  FROM added
  WHERE metered AND priced AND cost_micros > 0 AND billed_at IS NULL
  ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

DELETE FROM ai.jobs WHERE kind = 'ai.usage_billing' AND status IN ('queued', 'running');

ALTER TABLE ai.usage NO FORCE ROW LEVEL SECURITY;
UPDATE ai.usage SET billed_at = NULL WHERE billed_at IS NOT NULL;
INSERT INTO ai.jobs (kind, key, payload)
SELECT 'ai.usage_metering', id::text, jsonb_build_object('workspace_id', tenant_id, 'usage_id', id)
FROM ai.usage
WHERE metered AND priced AND cost_micros > 0
ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
ALTER TABLE ai.usage FORCE ROW LEVEL SECURITY;
