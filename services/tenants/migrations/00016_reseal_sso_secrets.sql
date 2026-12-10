-- Each workspace with a single sign-on connection has a re-sealing job (tenants.reseal, weekly, in the service's own
-- queue), which seals its client secrets and signing key again under the current ENCRYPTION_KEY key whatever another key sealed, so a
-- key rotated out can be dropped (docs/engineering/secrets.md). Saving a connection schedules it from now on; this
-- schedules it for the connections there already and, until the contract a deploy later drops the trigger, for one
-- the code before this one saves (docs/engineering/open-work.md).
--
-- Finding those workspaces reads every workspace's connection at once, which only the table's owner can, and only
-- while row-level security isn't forced on it: it's lifted for that one statement, within this migration's
-- transaction, and forced again before it commits.
--
-- Expand only: the code before this one never runs these jobs, and leaves them queued.

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION tenants.schedule_reseal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO tenants.jobs (kind, key, payload, every, run_at)
  VALUES ('tenants.reseal', NEW.tenant_id::text, jsonb_build_object('workspace_id', NEW.tenant_id),
    interval '7 days', now())
  ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER schedule_reseal AFTER INSERT ON tenants.sso_connections
  FOR EACH ROW EXECUTE FUNCTION tenants.schedule_reseal();

ALTER TABLE tenants.sso_connections NO FORCE ROW LEVEL SECURITY;

INSERT INTO tenants.jobs (kind, key, payload, every, run_at)
SELECT 'tenants.reseal', tenant_id::text, jsonb_build_object('workspace_id', tenant_id), interval '7 days', now()
FROM tenants.sso_connections
ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;

ALTER TABLE tenants.sso_connections FORCE ROW LEVEL SECURITY;

-- +goose Down
DROP TRIGGER schedule_reseal ON tenants.sso_connections;
DROP FUNCTION tenants.schedule_reseal();
DELETE FROM tenants.jobs WHERE kind = 'tenants.reseal';
