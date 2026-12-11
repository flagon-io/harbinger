-- Workflows and their runs (docs/engineering/workflows.md, services/workflows/README.md): when an event happens, or
-- a date on a record comes, check the conditions, then do the actions, in order, without code.
--
-- A workflow is versioned twice over: `version` is the record's, bumped by every write and its ETag; and each change
-- to what it does (its trigger, conditions and actions) is a new definition, numbered and kept in workflow_versions,
-- never changed, which every run pins. Workflows are soft-deleted and fed to offline clients by changed_xact
-- (internal/offline). A run is unique by its workflow and what started it (an event's ID, a timer's due time), so an
-- event read twice starts one run; its steps record each action's input, attempts, outcome and error.
--
-- A workflow acts as itself, owned by a member (owner_id), whose role bounds what it may do. A run carries its
-- causation, the workflows whose runs caused the event that started it, oldest first: what stops a workflow starting
-- on its own changes, and a chain of them at a depth.
--
-- Every table is the tenant's: tenant_id leads every index, and row-level security is enabled and forced.

-- +goose Up
CREATE TABLE workflows.workflows (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  -- active starts runs; paused starts none, and runs already started finish.
  status text NOT NULL DEFAULT 'active',
  -- What it does, as it stands: its trigger, conditions and actions; definition_version is its number in
  -- workflow_versions.
  definition jsonb NOT NULL,
  definition_version integer NOT NULL DEFAULT 1,
  -- The member who owns it: who last made it do something, or turned it on. It acts as itself, never as them, with
  -- a role no more than theirs when it acts.
  owner_id uuid NOT NULL,
  created_by uuid,
  updated_by uuid,
  version bigint NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  changed_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT workflows_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT workflows_name_check CHECK (char_length(name) BETWEEN 1 AND 200),
  CONSTRAINT workflows_description_check CHECK (char_length(description) <= 2000),
  CONSTRAINT workflows_status_check CHECK (status IN ('active', 'paused')),
  CONSTRAINT workflows_definition_check CHECK (jsonb_typeof(definition) = 'object'),
  CONSTRAINT workflows_definition_version_check CHECK (definition_version >= 1)
);

CREATE INDEX workflows_tenant_id_changed_idx ON workflows.workflows (tenant_id, changed_xact, id);

-- Every definition a workflow has had, numbered from 1: written once, never changed, so a run reads what it started
-- on, however the workflow changes while it runs.
CREATE TABLE workflows.workflow_versions (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  workflow_id uuid NOT NULL,
  version integer NOT NULL,
  definition jsonb NOT NULL,
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT workflow_versions_pkey PRIMARY KEY (tenant_id, workflow_id, version),
  CONSTRAINT workflow_versions_workflow_fkey FOREIGN KEY (tenant_id, workflow_id)
    REFERENCES workflows.workflows (tenant_id, id),
  CONSTRAINT workflow_versions_definition_check CHECK (jsonb_typeof(definition) = 'object')
);

-- The event types each live workflow listens for, rebuilt with every change to it: what the subscription reads for
-- an event, rather than every workflow's definition.
CREATE TABLE workflows.triggers (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  event_type text NOT NULL,
  workflow_id uuid NOT NULL,
  CONSTRAINT triggers_pkey PRIMARY KEY (tenant_id, event_type, workflow_id),
  CONSTRAINT triggers_workflow_fkey FOREIGN KEY (tenant_id, workflow_id) REFERENCES workflows.workflows (tenant_id, id)
);

CREATE INDEX triggers_tenant_id_workflow_id_idx ON workflows.triggers (tenant_id, workflow_id);

-- A date trigger's timer for one record (its subject): when it's due, and the document of the last event about the
-- record, which its run reads. Moved by each event that moves the date; a job fires it when it's due.
CREATE TABLE workflows.date_timers (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  workflow_id uuid NOT NULL,
  subject_id uuid NOT NULL,
  subject text NOT NULL,
  fires_at timestamptz NOT NULL,
  event_id uuid NOT NULL,
  event_type text NOT NULL,
  document jsonb NOT NULL,
  -- The workflows whose runs caused that event, oldest first: what its run carries on.
  causation uuid[] NOT NULL DEFAULT '{}',
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT date_timers_pkey PRIMARY KEY (tenant_id, workflow_id, subject_id),
  CONSTRAINT date_timers_workflow_fkey FOREIGN KEY (tenant_id, workflow_id)
    REFERENCES workflows.workflows (tenant_id, id),
  CONSTRAINT date_timers_document_check CHECK (jsonb_typeof(document) = 'object')
);

-- Runs: one firing of a workflow, pinned to the definition it started on. trigger_key is what started it (event:<id>,
-- or date:<subject>:<due time>), unique with the workflow, so nothing starts a run twice. position is the next action.
-- A run stopped as a loop (its workflow already in its causation) or for its depth never acts: it's kept, stopped,
-- with why.
CREATE TABLE workflows.runs (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  workflow_id uuid NOT NULL,
  workflow_version integer NOT NULL,
  trigger_key text NOT NULL,
  event_id uuid,
  event_type text NOT NULL,
  subject text NOT NULL,
  subject_id uuid NOT NULL,
  -- What the run's conditions and actions read: the event, less what's the platform's own.
  document jsonb NOT NULL,
  -- The workflows whose runs caused its event, oldest first; empty for a person's or the platform's.
  causation uuid[] NOT NULL DEFAULT '{}',
  status text NOT NULL DEFAULT 'queued',
  position integer NOT NULL DEFAULT 0,
  error text,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  finished_at timestamptz,
  CONSTRAINT runs_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT runs_trigger_key UNIQUE (tenant_id, workflow_id, trigger_key),
  CONSTRAINT runs_version_fkey FOREIGN KEY (tenant_id, workflow_id, workflow_version)
    REFERENCES workflows.workflow_versions (tenant_id, workflow_id, version),
  CONSTRAINT runs_trigger_key_check CHECK (char_length(trigger_key) BETWEEN 1 AND 200),
  CONSTRAINT runs_status_check CHECK (status IN ('queued', 'running', 'retrying', 'succeeded', 'failed',
    'stopped')),
  CONSTRAINT runs_document_check CHECK (jsonb_typeof(document) = 'object'),
  CONSTRAINT runs_causation_check CHECK (cardinality(causation) <= 10),
  CONSTRAINT runs_position_check CHECK (position >= 0),
  CONSTRAINT runs_error_check CHECK (char_length(error) <= 2000),
  CONSTRAINT runs_finished_check CHECK ((status IN ('succeeded', 'failed', 'stopped')) = (finished_at IS NOT NULL))
);

CREATE INDEX runs_tenant_id_workflow_id_idx ON workflows.runs (tenant_id, workflow_id, id);
CREATE INDEX runs_tenant_id_subject_idx ON workflows.runs (tenant_id, workflow_id, subject_id, created_at);
CREATE INDEX runs_tenant_id_finished_at_idx ON workflows.runs (tenant_id, finished_at);

-- Each action a run took, in order: its input as rendered, its attempts, and how it went.
CREATE TABLE workflows.run_steps (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  run_id uuid NOT NULL,
  position integer NOT NULL,
  id uuid NOT NULL DEFAULT uuidv7(),
  action text NOT NULL,
  status text NOT NULL,
  attempts integer NOT NULL DEFAULT 0,
  input jsonb NOT NULL DEFAULT '{}',
  output jsonb,
  error text,
  next_attempt_at timestamptz,
  started_at timestamptz NOT NULL DEFAULT now(),
  finished_at timestamptz,
  CONSTRAINT run_steps_pkey PRIMARY KEY (tenant_id, run_id, position),
  CONSTRAINT run_steps_id_key UNIQUE (tenant_id, id),
  CONSTRAINT run_steps_run_fkey FOREIGN KEY (tenant_id, run_id) REFERENCES workflows.runs (tenant_id, id)
    ON DELETE CASCADE,
  CONSTRAINT run_steps_status_check CHECK (status IN ('running', 'retrying', 'succeeded', 'failed')),
  CONSTRAINT run_steps_attempts_check CHECK (attempts >= 0),
  CONSTRAINT run_steps_error_check CHECK (char_length(error) <= 2000)
);

-- Idempotency keys (internal/idempotency): a write's key, claimed in the transaction of its write, and its answer.
CREATE TABLE workflows.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON workflows.idempotency_keys (tenant_id, created_at);

-- Every write moves a workflow's changed_xact to the writing transaction, so the changes feed finds it.
-- +goose StatementBegin
CREATE FUNCTION workflows.touch() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.changed_xact := pg_current_xact_id();
  NEW.updated_at := now();
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER workflows_touch BEFORE UPDATE ON workflows.workflows FOR EACH ROW EXECUTE FUNCTION workflows.touch();

-- A definition, once written, is what its runs read: never changed, whoever asks.
-- +goose StatementBegin
CREATE FUNCTION workflows.kept() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is written once, never changed', TG_TABLE_NAME;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER workflow_versions_kept BEFORE UPDATE ON workflows.workflow_versions
  FOR EACH ROW EXECUTE FUNCTION workflows.kept();

ALTER TABLE workflows.workflows ENABLE ROW LEVEL SECURITY;
ALTER TABLE workflows.workflows FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON workflows.workflows
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE workflows.workflow_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE workflows.workflow_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON workflows.workflow_versions
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE workflows.triggers ENABLE ROW LEVEL SECURITY;
ALTER TABLE workflows.triggers FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON workflows.triggers
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE workflows.date_timers ENABLE ROW LEVEL SECURITY;
ALTER TABLE workflows.date_timers FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON workflows.date_timers
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE workflows.runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE workflows.runs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON workflows.runs
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE workflows.run_steps ENABLE ROW LEVEL SECURITY;
ALTER TABLE workflows.run_steps FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON workflows.run_steps
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE workflows.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE workflows.idempotency_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON workflows.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
