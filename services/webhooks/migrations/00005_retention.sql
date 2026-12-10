-- Retention (internal/retention, docs/engineering/compliance.md#retention-and-legal-hold): a workspace's deliveries,
-- and their attempts, are removed 30 days after they're made by a daily job of its own, webhooks.retention, which asks
-- tenants for the workspace's legal holds first and removes nothing one covers. The job is made with the workspace's
-- first webhook, by a trigger, so every way one is made has it; and for every workspace with a webhook already, here.
-- Its first turn is a random time in the next day, and the runner spreads its turns after that (jobs.Next).
--
-- Expand: the code before this one clears deliveries past 30 days as each new one is made, never asking for holds;
-- running beside this one, it clears what this one would, a day sooner at most, until it's gone a deploy later.

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION webhooks.schedule_retention() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO webhooks.jobs (kind, key, payload, every, run_at)
  VALUES ('webhooks.retention', NEW.tenant_id::text, jsonb_build_object('workspace_id', NEW.tenant_id),
          interval '1 day', now() + random() * interval '1 day')
  ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER endpoints_retention AFTER INSERT ON webhooks.endpoints
  FOR EACH ROW EXECUTE FUNCTION webhooks.schedule_retention();

-- Every workspace with a webhook already, read as the owner past row-level security for this statement alone: the
-- policy is forced again before the transaction ends.
ALTER TABLE webhooks.endpoints NO FORCE ROW LEVEL SECURITY;
INSERT INTO webhooks.jobs (kind, key, payload, every, run_at)
SELECT DISTINCT ON (e.tenant_id) 'webhooks.retention', e.tenant_id::text,
       jsonb_build_object('workspace_id', e.tenant_id), interval '1 day', now() + random() * interval '1 day'
FROM webhooks.endpoints e
ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
ALTER TABLE webhooks.endpoints FORCE ROW LEVEL SECURITY;

-- +goose Down
DELETE FROM webhooks.jobs WHERE kind = 'webhooks.retention';
DROP TRIGGER endpoints_retention ON webhooks.endpoints;
DROP FUNCTION webhooks.schedule_retention();
