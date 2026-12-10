-- Retention (internal/retention, docs/engineering/compliance.md#retention-and-legal-hold): a workspace's usage events
-- are removed once they're past their time (retention.UsageEvents: kept for the tax records' minimum, from the latest
-- a return they support may be filed) by a daily job of its own, billing.retention, in the service's queue
-- (billing.jobs, which internal/jobs' migrations make before this one), which asks tenants for the workspace's legal
-- holds first and removes nothing one covers. Recording usage makes the job (usage.go); for every workspace with usage
-- already, here. Its first turn is a random time in the next day, and the runner spreads its turns after that.
--
-- Expand only: jobs nothing before this one runs.

-- +goose Up
-- Every workspace with usage already, read as the owner past row-level security for this statement alone: the policy
-- is forced again before the transaction ends.
ALTER TABLE billing.usage_events NO FORCE ROW LEVEL SECURITY;
INSERT INTO billing.jobs (kind, key, payload, every, run_at)
SELECT DISTINCT ON (u.tenant_id) 'billing.retention', u.tenant_id::text,
       jsonb_build_object('workspace_id', u.tenant_id), interval '1 day', now() + random() * interval '1 day'
FROM billing.usage_events u
ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
ALTER TABLE billing.usage_events FORCE ROW LEVEL SECURITY;

-- +goose Down
DELETE FROM billing.jobs WHERE kind = 'billing.retention';
