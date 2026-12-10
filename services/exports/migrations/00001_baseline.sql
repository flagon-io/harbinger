-- The exports service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 00001_exports.sql.
-- A workspace's exports: each time an owner asks for everything the workspace holds, the archive the job builds
-- (build.go), where it stands, and where its archive is kept in the bucket until it expires.
--
--   queued    asked for, its job waiting
--   building  its job reading every part, kinds_done of kinds_total so far, rows_written rows
--   ready     its archive in the bucket at object_key, size_bytes long, downloadable until expires_at
--   failed    its job gave up: error says why, in words an owner reads
--   expired   past expires_at: its archive deleted, the row kept as the record that it was made
--
-- One is queued or building at a time per workspace (exports_building_key). Every row is the tenant's, isolated as
-- every tenant-owned table's is.
CREATE TABLE exports.exports (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  requested_by uuid NOT NULL,
  state text NOT NULL DEFAULT 'queued',
  kinds_done integer NOT NULL DEFAULT 0,
  kinds_total integer NOT NULL DEFAULT 0,
  rows_written bigint NOT NULL DEFAULT 0,
  object_key text,
  size_bytes bigint,
  error text,
  created_at timestamptz NOT NULL DEFAULT now(),
  started_at timestamptz,
  completed_at timestamptz,
  expires_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT exports_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT exports_state_check CHECK (state IN ('queued', 'building', 'ready', 'failed', 'expired')),
  CONSTRAINT exports_ready_check CHECK ((state = 'ready') = (object_key IS NOT NULL)
                                       AND (state = 'ready') = (size_bytes IS NOT NULL)),
  CONSTRAINT exports_expires_check CHECK ((state IN ('ready', 'expired')) = (expires_at IS NOT NULL)),
  CONSTRAINT exports_error_check CHECK ((state = 'failed') = (error IS NOT NULL) AND char_length(error) <= 500),
  CONSTRAINT exports_progress_check CHECK (kinds_done BETWEEN 0 AND kinds_total AND rows_written >= 0)
);

-- One export being made at a time in a workspace.
CREATE UNIQUE INDEX exports_building_key ON exports.exports (tenant_id) WHERE state IN ('queued', 'building');

ALTER TABLE exports.exports ENABLE ROW LEVEL SECURITY;
ALTER TABLE exports.exports FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON exports.exports
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Idempotency keys (internal/idempotency), the tenant's, as services/example's are.
CREATE TABLE exports.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON exports.idempotency_keys (tenant_id, created_at);

ALTER TABLE exports.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE exports.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON exports.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 00002_imports.sql.
-- A workspace's imports (docs/engineering/import-and-export.md#import): an export's archive, uploaded by an owner,
-- checked (a dry run of every row, writing nothing), then applied, and undone if need be. Every table is the
-- workspace's, seen and written only from it (app.tenant_id).
--
-- An import's state: uploading, its archive not yet uploaded; checking, its dry run under way; checked, its dry run
-- done, to review; applying; applied; undoing; undone; failed (error says why); discarded, by an owner or because its
-- archive expired before it was applied. Its position and line are how far its running phase has come, the kind and
-- the row in it, written with each page's results, so a phase run again picks up where it stopped.
--
-- import_kinds is each phase's summary, a kind a row: whether it's imported, and how many rows came to each outcome.
-- import_results is each phase's rows that come to something other than unchanged: the diff an owner reviews.
--
-- Expand only: the code before this one reads none of them.
CREATE TABLE exports.imports (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  requested_by uuid NOT NULL,
  state text NOT NULL DEFAULT 'uploading',
  object_key text NOT NULL,
  size_bytes bigint NOT NULL,
  -- The archive's own account of itself, from its manifest, once it's checked.
  source_workspace_id uuid,
  source_workspace_name text,
  source_export_id uuid,
  exported_at timestamptz,
  phase text,
  position integer NOT NULL DEFAULT 0,
  line bigint NOT NULL DEFAULT 0,
  error text,
  created_at timestamptz NOT NULL DEFAULT now(),
  checked_at timestamptz,
  apply_started_at timestamptz,
  applied_at timestamptz,
  undone_at timestamptz,
  expires_at timestamptz NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT imports_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT imports_state_check CHECK (state IN ('uploading', 'checking', 'checked', 'applying', 'applied',
    'undoing', 'undone', 'failed', 'discarded')),
  CONSTRAINT imports_phase_check CHECK (phase IN ('check', 'apply')),
  CONSTRAINT imports_size_bytes_check CHECK (size_bytes BETWEEN 1 AND 1073741824),
  CONSTRAINT imports_position_check CHECK (position >= 0 AND line >= 0),
  CONSTRAINT imports_error_check CHECK (char_length(error) <= 1000)
);

-- One import under way in a workspace at a time: from its upload until it's applied, failed or discarded.
CREATE UNIQUE INDEX imports_active_key ON exports.imports (tenant_id)
  WHERE state IN ('uploading', 'checking', 'checked', 'applying', 'undoing');
-- A workspace's imports, the newest first.
CREATE INDEX imports_tenant_id_id_idx ON exports.imports (tenant_id, id DESC);

CREATE TABLE exports.import_kinds (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  import_id uuid NOT NULL,
  phase text NOT NULL,
  position integer NOT NULL,
  part text NOT NULL,
  kind text NOT NULL,
  description text NOT NULL,
  imported boolean NOT NULL,
  note text NOT NULL,
  rows bigint NOT NULL,
  creates bigint NOT NULL DEFAULT 0,
  updates bigint NOT NULL DEFAULT 0,
  unchanged bigint NOT NULL DEFAULT 0,
  skips bigint NOT NULL DEFAULT 0,
  invalid bigint NOT NULL DEFAULT 0,
  CONSTRAINT import_kinds_pkey PRIMARY KEY (tenant_id, import_id, phase, position),
  CONSTRAINT import_kinds_import_id_fkey FOREIGN KEY (tenant_id, import_id)
    REFERENCES exports.imports (tenant_id, id) ON DELETE CASCADE
);

CREATE TABLE exports.import_results (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  import_id uuid NOT NULL,
  phase text NOT NULL,
  position integer NOT NULL,
  line bigint NOT NULL,
  source_id text NOT NULL,
  outcome text NOT NULL,
  target_id text,
  diff jsonb,
  message text,
  CONSTRAINT import_results_pkey PRIMARY KEY (tenant_id, import_id, phase, position, line),
  CONSTRAINT import_results_import_id_fkey FOREIGN KEY (tenant_id, import_id)
    REFERENCES exports.imports (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT import_results_outcome_check CHECK (outcome IN ('create', 'update', 'skip', 'invalid'))
);

ALTER TABLE exports.imports ENABLE ROW LEVEL SECURITY;
ALTER TABLE exports.imports FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON exports.imports
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE exports.import_kinds ENABLE ROW LEVEL SECURITY;
ALTER TABLE exports.import_kinds FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON exports.import_kinds
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE exports.import_results ENABLE ROW LEVEL SECURITY;
ALTER TABLE exports.import_results FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON exports.import_results
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
