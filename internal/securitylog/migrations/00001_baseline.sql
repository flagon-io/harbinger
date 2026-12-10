-- The platform's securitylog's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 00001_events.sql.
-- The security log (internal/securitylog): what happened to a person's account, and in a workspace. The platform's
-- own schema, not a service's: what it records comes from every service and belongs to none.
--
-- Each row holds who acted (a person, an app, later an installation), what they did, the IDs of what they did it to,
-- the request's ID, and a SHA-256 of the client's network: never an address, a token or personal data.
--
-- Append-only: each table has policies to read and to add its rows, and none to change or remove one, so under forced
-- row-level security an UPDATE or DELETE touches nothing.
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

-- From 00002_workspace_access_token_actor.sql.
-- Who acted, when it's no person: a workspace's own access token (tenants.workspace_access_tokens), acting as the
-- workspace itself. An entry names it by ID, as it names a person or an app, never by its name or the token; whoever
-- reads the log asks tenants for its name.
--
-- Expand only: a nullable column the code before this one never writes or reads.
ALTER TABLE securitylog.user_events ADD COLUMN actor_workspace_access_token_id uuid;
ALTER TABLE securitylog.workspace_events ADD COLUMN actor_workspace_access_token_id uuid;

-- From 00003_operators.sql.
-- Operators of the install (docs/engineering/operators.md#the-record): a new kind of actor in the people's and the
-- workspaces' logs, and the operator log, what every operator did and read.
--
-- Expand only: a nullable column the code before this one never writes or reads, and a new table.
-- Who acted, when it's an operator of the install: their account, apart from actor_user_id, which is someone acting
-- as themselves or as a workspace's member. An entry names an operator by ID; whoever reads the log names them.
ALTER TABLE securitylog.user_events ADD COLUMN actor_operator_id uuid;
ALTER TABLE securitylog.workspace_events ADD COLUMN actor_operator_id uuid;

-- The operator log: global, as operators are the install's, not a workspace's. Append-only: its policies let a row be
-- added and read, never changed or removed. It holds IDs, the reason's kind and the operator's words for it, never
-- what was searched for or shown.
CREATE TABLE securitylog.operator_events (
  id uuid NOT NULL DEFAULT uuidv7(),
  -- Who: the operator's account, or null for the command line.
  operator_id uuid,
  action text NOT NULL,
  subjects jsonb NOT NULL DEFAULT '{}',
  reason_kind text NOT NULL DEFAULT '',
  reason text NOT NULL DEFAULT '',
  approval_id uuid,
  access_id uuid,
  request_id text NOT NULL DEFAULT '',
  client_network bytea,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT operator_events_pkey PRIMARY KEY (id),
  CONSTRAINT operator_events_action_check CHECK (action ~ '^[a-z][a-z_]*(\.[a-z][a-z_]*)+$'),
  CONSTRAINT operator_events_subjects_check CHECK (jsonb_typeof(subjects) = 'object'),
  CONSTRAINT operator_events_reason_kind_check CHECK (reason_kind ~ '^([a-z][a-z_]*)?$'),
  CONSTRAINT operator_events_reason_check CHECK (char_length(reason) <= 500),
  CONSTRAINT operator_events_client_network_check CHECK (octet_length(client_network) = 32)
);

-- One operator's, newest first.
CREATE INDEX operator_events_operator_id_id_idx ON securitylog.operator_events (operator_id, id);

ALTER TABLE securitylog.operator_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE securitylog.operator_events FORCE ROW LEVEL SECURITY;

-- Read and added by the install's own code alone, which checks the operator's roles before it reads; never changed
-- or removed by anyone.
CREATE POLICY operator_read ON securitylog.operator_events FOR SELECT USING (true);
CREATE POLICY operator_add ON securitylog.operator_events FOR INSERT WITH CHECK (true);

-- From 00004_retention.sql.
-- Retention (internal/retention, docs/engineering/compliance.md#retention-and-legal-hold): a person's and a
-- workspace's log entries are removed once they're past 90 days, the audit history every plan includes, unless a
-- legal hold keeps the workspace's. Still never changed: each table gains a policy to remove a row, and that policy
-- itself refuses one younger than 90 days, whoever asks, so no code (a bug, an app's) can cut the history short. The
-- operator log has none: it's kept.
--
-- Expand only: a policy the code before this one never uses.
CREATE POLICY user_expire ON securitylog.user_events FOR DELETE
  USING (user_id = current_setting('app.user_id')::uuid AND created_at < now() - interval '90 days');
CREATE POLICY tenant_expire ON securitylog.workspace_events FOR DELETE
  USING (tenant_id = current_setting('app.tenant_id')::uuid AND created_at < now() - interval '90 days');

-- From 20261210190425_via.sql.
-- What a person acted through, and the operation they acted by (docs/engineering/assistant.md#actions): an entry made
-- by an action the assistant took for someone says so, and names the API operation it called.
--
-- Expand only: columns with defaults the code before this one never writes or reads.
-- 'assistant' when the assistant took the action for the person who acted; '' for anything else.
ALTER TABLE securitylog.user_events ADD COLUMN via text NOT NULL DEFAULT '',
  ADD CONSTRAINT user_events_via_check CHECK (via IN ('', 'assistant'));
ALTER TABLE securitylog.workspace_events ADD COLUMN via text NOT NULL DEFAULT '',
  ADD CONSTRAINT workspace_events_via_check CHECK (via IN ('', 'assistant'));

-- The API operation the action was, by its ID (create-webhook), where the entry records a call of one; '' for none.
ALTER TABLE securitylog.user_events ADD COLUMN operation text NOT NULL DEFAULT '',
  ADD CONSTRAINT user_events_operation_check CHECK (operation ~ '^([a-z][a-z0-9]*(-[a-z0-9]+)*)?$');
ALTER TABLE securitylog.workspace_events ADD COLUMN operation text NOT NULL DEFAULT '',
  ADD CONSTRAINT workspace_events_operation_check CHECK (operation ~ '^([a-z][a-z0-9]*(-[a-z0-9]+)*)?$');

-- From 20261210190426_details.sql.
-- What an entry records beyond who acted and the IDs of what they did it to: names and values that say what changed,
-- such as an app's upgrade's versions and the scopes it added. Never personal data, a token or an address.
--
-- Expand only: a column with a constant default, which the code before this one never writes or reads.
ALTER TABLE securitylog.user_events
  ADD COLUMN details jsonb NOT NULL DEFAULT '{}',
  ADD CONSTRAINT user_events_details_check CHECK (jsonb_typeof(details) = 'object');
ALTER TABLE securitylog.workspace_events
  ADD COLUMN details jsonb NOT NULL DEFAULT '{}',
  ADD CONSTRAINT workspace_events_details_check CHECK (jsonb_typeof(details) = 'object');
