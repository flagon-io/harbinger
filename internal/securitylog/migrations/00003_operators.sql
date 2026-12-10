-- Operators of the install (docs/engineering/operators.md#the-record): a new kind of actor in the people's and the
-- workspaces' logs, and the operator log, what every operator did and read.
--
-- Expand only: a nullable column the code before this one never writes or reads, and a new table.

-- +goose Up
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

-- +goose Down
DROP TABLE securitylog.operator_events;
ALTER TABLE securitylog.workspace_events DROP COLUMN actor_operator_id;
ALTER TABLE securitylog.user_events DROP COLUMN actor_operator_id;
