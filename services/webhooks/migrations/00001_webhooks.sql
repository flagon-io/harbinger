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

-- +goose Up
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

-- +goose Down
DROP TABLE webhooks.queue;
DROP TABLE webhooks.attempts;
DROP TABLE webhooks.deliveries;
DROP TABLE webhooks.secrets;
DROP TABLE webhooks.endpoints;
