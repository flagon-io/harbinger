-- A webhook's signing secrets are sealed at rest (internal/secretbox, docs/engineering/secrets.md), so a copy of the
-- database can't sign a delivery: sealed_secret is the secret sealed under the install's key, its workspace's and its
-- own ID the associated data, and secret_hint enough of it to tell it apart (whsec_… and its last four characters).
--
-- Expand: the code before this one reads secret, so it stays, no longer required, and a row keeps one or the other.
-- What this code writes is sealed alone; what the code before wrote is sealed by its workspace's re-sealing job
-- (webhooks.reseal, weekly), which clears secret as it seals it. Each workspace with a secret gets its job here, and
-- each the code before gives a secret from now on gets it as that secret is written (the trigger), its first run an
-- hour on, once the code before has stopped. The contract, a deploy later, drops secret and the trigger
-- (docs/engineering/open-work.md).
--
-- Finding the workspaces with a secret already reads every workspace's secrets at once, which only the table's owner
-- can, and only while row-level security isn't forced on it: it's lifted for that one statement, within this
-- migration's transaction, and forced again before it commits.

-- +goose Up
ALTER TABLE webhooks.secrets
  ADD COLUMN sealed_secret bytea,
  ADD COLUMN secret_hint text,
  ALTER COLUMN secret DROP NOT NULL,
  ADD CONSTRAINT secrets_kept_check CHECK ((secret IS NULL) <> (sealed_secret IS NULL)),
  ADD CONSTRAINT secrets_hint_check CHECK (
    (sealed_secret IS NULL OR secret_hint IS NOT NULL) AND char_length(secret_hint) <= 16);

-- +goose StatementBegin
CREATE FUNCTION webhooks.reseal_unsealed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO webhooks.jobs (kind, key, payload, every, run_at)
  VALUES ('webhooks.reseal', NEW.tenant_id::text, jsonb_build_object('workspace_id', NEW.tenant_id),
    interval '7 days', now() + interval '1 hour')
  ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER reseal_unsealed AFTER INSERT ON webhooks.secrets
  FOR EACH ROW WHEN (NEW.sealed_secret IS NULL) EXECUTE FUNCTION webhooks.reseal_unsealed();

ALTER TABLE webhooks.secrets NO FORCE ROW LEVEL SECURITY;

INSERT INTO webhooks.jobs (kind, key, payload, every, run_at)
SELECT DISTINCT 'webhooks.reseal', tenant_id::text, jsonb_build_object('workspace_id', tenant_id), interval '7 days',
  now() + interval '1 hour'
FROM webhooks.secrets
ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;

ALTER TABLE webhooks.secrets FORCE ROW LEVEL SECURITY;

-- +goose Down
DROP TRIGGER reseal_unsealed ON webhooks.secrets;
DROP FUNCTION webhooks.reseal_unsealed();
DELETE FROM webhooks.jobs WHERE kind = 'webhooks.reseal';
ALTER TABLE webhooks.secrets
  DROP CONSTRAINT secrets_hint_check,
  DROP CONSTRAINT secrets_kept_check,
  DROP COLUMN secret_hint,
  DROP COLUMN sealed_secret;
