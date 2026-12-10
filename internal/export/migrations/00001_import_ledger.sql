-- A service's import ledger (internal/export): what imports did to the service's part of each workspace, in the
-- service's own schema. This file runs in each schema that keeps one, with that schema as its search path.
--
-- import_map is which of the workspace's objects each imported row became, by its kind and its ID in the archive it
-- came from: a row imported again, by any import, finds its object, so importing is idempotent. import_changes is what
-- each import (batch) created or updated, in order, with what an update replaced and the row's result: a page sent
-- again answers as the first time, and undoing an import reverts them, newest first. import_plans is what a dry run
-- would create, so the rest of its rows resolve references to those objects as the import itself will.
--
-- Every table is the workspace's, seen and written only from it (app.tenant_id).

-- +goose Up
CREATE TABLE import_map (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  kind text NOT NULL,
  source_id text NOT NULL,
  target_id text NOT NULL,
  -- The import that made the object.
  batch_id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT import_map_pkey PRIMARY KEY (tenant_id, kind, source_id),
  CONSTRAINT import_map_source_id_check CHECK (char_length(source_id) BETWEEN 1 AND 200),
  CONSTRAINT import_map_target_id_check CHECK (char_length(target_id) BETWEEN 1 AND 200)
);

-- What an import made, to forget when it's undone.
CREATE INDEX import_map_tenant_id_batch_id_idx ON import_map (tenant_id, batch_id, kind);

CREATE TABLE import_changes (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  batch_id uuid NOT NULL,
  kind text NOT NULL,
  source_id text NOT NULL,
  seq bigint GENERATED ALWAYS AS IDENTITY,
  target_id text NOT NULL,
  action text NOT NULL,
  -- What an update replaced, as the kind's importer reads it back to revert it; null for a create.
  before jsonb,
  -- The row's result, as the import answered it: the same answer for the same row sent again.
  result jsonb NOT NULL,
  reverted_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT import_changes_pkey PRIMARY KEY (tenant_id, batch_id, kind, source_id),
  CONSTRAINT import_changes_action_check CHECK (action IN ('create', 'update'))
);

-- An import's changes, newest first, to undo them.
CREATE INDEX import_changes_tenant_id_batch_id_seq_idx ON import_changes (tenant_id, batch_id, kind, seq);

CREATE TABLE import_plans (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  batch_id uuid NOT NULL,
  kind text NOT NULL,
  source_id text NOT NULL,
  target_id text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT import_plans_pkey PRIMARY KEY (tenant_id, batch_id, kind, source_id)
);

ALTER TABLE import_map ENABLE ROW LEVEL SECURITY;
ALTER TABLE import_map FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON import_map
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE import_changes ENABLE ROW LEVEL SECURITY;
ALTER TABLE import_changes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON import_changes
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE import_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE import_plans FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON import_plans
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE import_plans;
DROP TABLE import_changes;
DROP TABLE import_map;
