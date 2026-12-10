-- The webhooks service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 00001_webhooks.sql.
-- A workspace's own webhooks (services/webhooks/README.md): where its events go, the secrets that sign them, each
-- event's delivery to each, and every attempt at one. Every table here but the queue is the workspace's, isolated as
-- every tenant-owned table is: tenant_id leading every index, row-level security enabled and forced, and a policy
-- that errors with no tenant set.
--
--   endpoints  a URL a workspace's owners and admins added: https, what it's for, whether it's on, and the event
--              types it subscribes to (pings go to every one, asked for).
--   secrets    an endpoint's signing secrets: its current one, and, for a day after a rotation, the one before, so
--              each delivery carries a signature by each while a receiver moves to the new one.
--   deliveries an event sent to an endpoint: its ID (webhook-id, the same on every attempt), its type, its body exactly
--              as signed, where it stands (pending, succeeded, failed), how many attempts, and when the next is due.
--   attempts   each attempt at a delivery: the headers sent, the receiver's status, headers and body (cut at 4 KB),
--              how long it took, and what came of it.
--   queue      the deliveries due, across workspaces, for the worker (worker.go) to claim: a delivery's ID, its
--              workspace's and when it's due, nothing else. It's the platform's schedule, not a workspace's data, so
--              it has no tenant_id and no policy: the worker finds what's due here, then reads and writes the delivery
--              itself in its workspace's tenant (database.InTenant), under its policy.
--
-- Expand only: no code before this one reads these tables.
CREATE TABLE webhooks.endpoints (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  url text NOT NULL,
  description text NOT NULL DEFAULT '',
  active boolean NOT NULL DEFAULT true,
  event_types text[] NOT NULL DEFAULT '{}',
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT endpoints_pkey PRIMARY KEY (id),
  CONSTRAINT endpoints_url_check CHECK (url LIKE 'https://%' AND char_length(url) <= 2048),
  CONSTRAINT endpoints_description_check CHECK (char_length(description) <= 200)
);

-- A workspace's endpoints, oldest first; and what its secrets and deliveries are held to.
CREATE UNIQUE INDEX endpoints_tenant_id_id_key ON webhooks.endpoints (tenant_id, id);

CREATE TABLE webhooks.secrets (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  endpoint_id uuid NOT NULL,
  secret text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  -- When it stops signing: null for the current secret, a day after a rotation for the one it replaced.
  expires_at timestamptz,
  CONSTRAINT secrets_pkey PRIMARY KEY (id),
  CONSTRAINT secrets_endpoint_fkey FOREIGN KEY (tenant_id, endpoint_id)
    REFERENCES webhooks.endpoints (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT secrets_secret_check CHECK (secret LIKE 'whsec_%')
);

CREATE INDEX secrets_tenant_id_endpoint_id_idx ON webhooks.secrets (tenant_id, endpoint_id, id);

-- One current secret an endpoint.
CREATE UNIQUE INDEX secrets_tenant_id_endpoint_id_current_key ON webhooks.secrets (tenant_id, endpoint_id)
  WHERE expires_at IS NULL;

CREATE TABLE webhooks.deliveries (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  endpoint_id uuid NOT NULL,
  event_id uuid NOT NULL,
  event_type text NOT NULL,
  payload text NOT NULL,
  -- The delivery this one sends again, when someone asked for it.
  redelivery_of uuid,
  state text NOT NULL DEFAULT 'pending',
  attempts integer NOT NULL DEFAULT 0,
  next_attempt_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT deliveries_pkey PRIMARY KEY (id),
  CONSTRAINT deliveries_endpoint_fkey FOREIGN KEY (tenant_id, endpoint_id)
    REFERENCES webhooks.endpoints (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT deliveries_state_check CHECK (state IN ('pending', 'succeeded', 'failed')),
  CONSTRAINT deliveries_next_attempt_at_check CHECK ((state = 'pending') = (next_attempt_at IS NOT NULL))
);

-- An endpoint's deliveries, newest first; a workspace's, oldest first, to clear those past keeping.
CREATE UNIQUE INDEX deliveries_tenant_id_id_key ON webhooks.deliveries (tenant_id, id);
CREATE INDEX deliveries_tenant_id_endpoint_id_id_idx ON webhooks.deliveries (tenant_id, endpoint_id, id);
CREATE INDEX deliveries_tenant_id_created_at_idx ON webhooks.deliveries (tenant_id, created_at);

CREATE TABLE webhooks.attempts (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  delivery_id uuid NOT NULL,
  attempted_at timestamptz NOT NULL,
  request_headers jsonb NOT NULL,
  response_status integer,
  response_headers jsonb,
  response_body text,
  response_body_truncated boolean NOT NULL DEFAULT false,
  duration_ms integer NOT NULL,
  outcome text NOT NULL,
  error text,
  CONSTRAINT attempts_pkey PRIMARY KEY (id),
  CONSTRAINT attempts_delivery_fkey FOREIGN KEY (tenant_id, delivery_id)
    REFERENCES webhooks.deliveries (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT attempts_outcome_check CHECK (outcome IN ('succeeded', 'failed'))
);

CREATE INDEX attempts_tenant_id_delivery_id_id_idx ON webhooks.attempts (tenant_id, delivery_id, id);

CREATE TABLE webhooks.queue (
  delivery_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  due_at timestamptz NOT NULL,
  CONSTRAINT queue_pkey PRIMARY KEY (delivery_id),
  CONSTRAINT queue_delivery_fkey FOREIGN KEY (delivery_id) REFERENCES webhooks.deliveries (id) ON DELETE CASCADE
);

-- What's due first.
CREATE INDEX queue_due_at_idx ON webhooks.queue (due_at);

ALTER TABLE webhooks.endpoints ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhooks.endpoints FORCE ROW LEVEL SECURITY;
ALTER TABLE webhooks.secrets ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhooks.secrets FORCE ROW LEVEL SECURITY;
ALTER TABLE webhooks.deliveries ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhooks.deliveries FORCE ROW LEVEL SECURITY;
ALTER TABLE webhooks.attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhooks.attempts FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON webhooks.endpoints
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON webhooks.secrets
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON webhooks.deliveries
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON webhooks.attempts
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 00002_idempotency_keys.sql.
-- Idempotency keys (internal/idempotency): a POST's key, claimed in the transaction of its write, and once it has
-- answered, its answer, for a retry with the same key to get again rather than run twice. Kept for 24 hours, cleared a
-- few at a time as keys are claimed. The key is a SHA-256 of the caller's scope and their key, and the fingerprint one
-- of their key and their request: neither the key nor a body is kept.
--
-- An answer is the tenant's data, so the rows are the tenant's, isolated as every tenant-owned table's are: tenant_id
-- leading every index, and row-level security enabled and forced: a webhook, its pings and its redeliveries are the
-- workspace's, as services/example's notes are. The primary key is idempotency_keys_pkey, which a claim names.
--
-- Expand only: the code before this one never reads the table.
CREATE TABLE webhooks.idempotency_keys (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  key bytea NOT NULL,
  fingerprint bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz,
  status smallint,
  headers jsonb,
  body bytea,
  CONSTRAINT idempotency_keys_pkey PRIMARY KEY (tenant_id, key),
  CONSTRAINT idempotency_keys_key_check CHECK (octet_length(key) = 32),
  CONSTRAINT idempotency_keys_fingerprint_check CHECK (octet_length(fingerprint) = 32)
);

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON webhooks.idempotency_keys (tenant_id, created_at);

ALTER TABLE webhooks.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhooks.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON webhooks.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 00003_deliveries_on_jobs.sql.
-- Delivery runs on the platform's job runner (internal/jobs, docs/engineering/architecture.md#background-jobs): each
-- delivery due is a one-off job, webhooks.deliver, in the service's own queue (webhooks.jobs, which internal/jobs'
-- migrations make before this one), keyed by the delivery's ID, its payload the delivery's and its workspace's IDs.
--
-- Expand: the code before this one, which may still run beside it, puts deliveries on webhooks.queue and claims them
-- from there. What's on it moves into webhooks.jobs, and what that code puts on it from now on goes there instead (the
-- trigger, which keeps nothing in webhooks.queue), so no delivery waits on a queue nothing reads. The contract, a deploy
-- later, drops the trigger, its function and webhooks.queue (docs/engineering/open-work.md).
-- +goose StatementBegin
CREATE FUNCTION webhooks.queue_to_jobs() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO webhooks.jobs (kind, key, payload, run_at)
  VALUES ('webhooks.deliver', NEW.delivery_id::text,
    jsonb_build_object('workspace_id', NEW.workspace_id, 'delivery_id', NEW.delivery_id), NEW.due_at)
  ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER queue_to_jobs BEFORE INSERT ON webhooks.queue
  FOR EACH ROW EXECUTE FUNCTION webhooks.queue_to_jobs();

INSERT INTO webhooks.jobs (kind, key, payload, run_at)
SELECT 'webhooks.deliver', delivery_id::text,
  jsonb_build_object('workspace_id', workspace_id, 'delivery_id', delivery_id), due_at
FROM webhooks.queue
ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;

DELETE FROM webhooks.queue;

-- From 00004_sealed_secrets.sql.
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

-- From 00005_retention.sql.
-- Retention (internal/retention, docs/engineering/compliance.md#retention-and-legal-hold): a workspace's deliveries,
-- and their attempts, are removed 30 days after they're made by a daily job of its own, webhooks.retention, which asks
-- tenants for the workspace's legal holds first and removes nothing one covers. The job is made with the workspace's
-- first webhook, by a trigger, so every way one is made has it; and for every workspace with a webhook already, here.
-- Its first turn is a random time in the next day, and the runner spreads its turns after that (jobs.Next).
--
-- Expand: the code before this one clears deliveries past 30 days as each new one is made, never asking for holds;
-- running beside this one, it clears what this one would, a day sooner at most, until it's gone a deploy later.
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

-- From 00006_endpoint_versions.sql.
-- Webhooks are offline-ready (docs/engineering/architecture.md#offline-ready-writes). A webhook's version: 1 as it's
-- made, and one more with each change to it, so a client that worked offline knows whether the webhook it changed is
-- still the one it read, and an export says which of its versions it holds. Existing webhooks start at 1. Its create
-- digest: the add's fingerprint, so an add retried with its client-made ID is told apart from another naming the same
-- ID; none for a webhook added before.
--
-- A webhook's ID is unique in its workspace, as every other tenant-owned row's is, rather than across them: a client
-- may name the ID of what it creates (offline, or an import keeping its source's), and an ID another workspace holds
-- is then no concern of this one's, and never told. The workspace and ID's unique index, which deliveries and secrets
-- already reference, becomes the primary key.
ALTER TABLE webhooks.endpoints ADD COLUMN version integer NOT NULL DEFAULT 1,
  ADD COLUMN create_digest bytea,
  ADD CONSTRAINT endpoints_version_check CHECK (version >= 1);
ALTER TABLE webhooks.endpoints DROP CONSTRAINT endpoints_pkey;
ALTER TABLE webhooks.endpoints ADD CONSTRAINT endpoints_pkey PRIMARY KEY USING INDEX endpoints_tenant_id_id_key;

-- From 20261210190414_event_deliveries.sql.
-- An event is delivered to an endpoint once, however often its subscription applies it: a redelivery, asked for, is
-- another row beside it.
CREATE UNIQUE INDEX deliveries_tenant_id_endpoint_id_event_id_key ON webhooks.deliveries (tenant_id, endpoint_id, event_id)
  WHERE redelivery_of IS NULL;
