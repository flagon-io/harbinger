-- The security log (internal/securitylog): what happened to a person's account, and in a workspace. The platform's
-- own schema, not a service's: what it records comes from every service and belongs to none.
--
-- Each row holds who acted (a person, an app, later an installation), what they did, the IDs of what they did it to,
-- the request's ID, and a SHA-256 of the client's network: never an address, a token or personal data.
--
-- Append-only: each table has policies to read and to add its rows, and none to change or remove one, so under forced
-- row-level security an UPDATE or DELETE touches nothing.

-- +goose Up
CREATE TABLE securitylog.user_events (
  id uuid NOT NULL DEFAULT uuidv7(),
  user_id uuid NOT NULL DEFAULT current_setting('app.user_id')::uuid,
  action text NOT NULL,
  actor_user_id uuid,
  actor_app_id uuid,
  subjects jsonb NOT NULL DEFAULT '{}',
  request_id text NOT NULL DEFAULT '',
  client_network bytea,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT user_events_pkey PRIMARY KEY (id),
  CONSTRAINT user_events_action_check CHECK (action ~ '^[a-z][a-z_]*(\.[a-z][a-z_]*)+$'),
  CONSTRAINT user_events_subjects_check CHECK (jsonb_typeof(subjects) = 'object'),
  CONSTRAINT user_events_client_network_check CHECK (octet_length(client_network) = 32)
);

-- A person's log, newest first.
CREATE INDEX user_events_user_id_id_idx ON securitylog.user_events (user_id, id);

ALTER TABLE securitylog.user_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE securitylog.user_events FORCE ROW LEVEL SECURITY;

-- A person's alone, read and added as them (database.AsUser); with no person set, a query errors.
CREATE POLICY user_read ON securitylog.user_events FOR SELECT
  USING (user_id = current_setting('app.user_id')::uuid);
CREATE POLICY user_add ON securitylog.user_events FOR INSERT
  WITH CHECK (user_id = current_setting('app.user_id')::uuid);

CREATE TABLE securitylog.workspace_events (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  action text NOT NULL,
  actor_user_id uuid,
  actor_app_id uuid,
  subjects jsonb NOT NULL DEFAULT '{}',
  request_id text NOT NULL DEFAULT '',
  client_network bytea,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT workspace_events_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT workspace_events_action_check CHECK (action ~ '^[a-z][a-z_]*(\.[a-z][a-z_]*)+$'),
  CONSTRAINT workspace_events_subjects_check CHECK (jsonb_typeof(subjects) = 'object'),
  CONSTRAINT workspace_events_client_network_check CHECK (octet_length(client_network) = 32)
);

ALTER TABLE securitylog.workspace_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE securitylog.workspace_events FORCE ROW LEVEL SECURITY;

-- A workspace's alone, read and added in its tenant (database.InTenant).
CREATE POLICY tenant_read ON securitylog.workspace_events FOR SELECT
  USING (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_add ON securitylog.workspace_events FOR INSERT
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE securitylog.workspace_events;
DROP TABLE securitylog.user_events;
