-- A workspace's configuration as versioned data (docs/engineering/objects-and-fields.md#configuration-is-versioned-data):
-- every definition it makes (a custom object, a field on any object) is a row in definitions, naming its current
-- version, and every version it ever had is a row in definition_versions, never changed. Each change set is one
-- revision, numbered from 1 in the workspace without a gap, under the lock of the workspace's row in heads.
--
-- Every table is the tenant's, isolated as every tenant-owned table is: tenant_id leading every index, row-level
-- security enabled and forced.

-- +goose Up
CREATE TABLE objects.heads (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  -- The workspace's latest revision's number, 0 before its first. Its row's lock serializes the workspace's changes.
  revision bigint NOT NULL DEFAULT 0,
  CONSTRAINT heads_pkey PRIMARY KEY (tenant_id),
  CONSTRAINT heads_revision_check CHECK (revision >= 0)
);

CREATE TABLE objects.revisions (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  number bigint NOT NULL,
  source text NOT NULL,
  message text NOT NULL DEFAULT '',
  -- A person, or null for a workspace's own token.
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT revisions_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT revisions_number_key UNIQUE (tenant_id, number),
  CONSTRAINT revisions_number_check CHECK (number >= 1),
  CONSTRAINT revisions_source_check CHECK (source IN ('change', 'import', 'revert', 'install', 'upgrade', 'uninstall')),
  CONSTRAINT revisions_message_check CHECK (char_length(message) <= 1000)
);

CREATE TABLE objects.definitions (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  kind text NOT NULL,
  -- custom.project for an object; custom.project.budget, or example.note.gate_code, for a field.
  key text NOT NULL,
  -- The object it is, or is a field of: custom.project for both of those.
  object text NOT NULL,
  -- workspace, or the configured app's key.
  owner text NOT NULL,
  version integer NOT NULL,
  archived boolean NOT NULL DEFAULT false,
  CONSTRAINT definitions_pkey PRIMARY KEY (tenant_id, kind, key),
  CONSTRAINT definitions_kind_check CHECK (kind IN ('object', 'field')),
  CONSTRAINT definitions_version_check CHECK (version >= 1),
  CONSTRAINT definitions_object_check CHECK (
    (kind = 'object' AND key = object) OR (kind = 'field' AND starts_with(key, object || '.')))
);

-- An object's definitions: itself and its fields.
CREATE INDEX definitions_tenant_id_object_idx ON objects.definitions (tenant_id, object);

CREATE TABLE objects.definition_versions (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  kind text NOT NULL,
  key text NOT NULL,
  version integer NOT NULL,
  -- The revision that made it, by number.
  revision bigint NOT NULL,
  action text NOT NULL,
  archived boolean NOT NULL,
  -- The definition, as the API shows it.
  spec jsonb NOT NULL,
  CONSTRAINT definition_versions_pkey PRIMARY KEY (tenant_id, kind, key, version),
  CONSTRAINT definition_versions_definition_fkey FOREIGN KEY (tenant_id, kind, key)
    REFERENCES objects.definitions (tenant_id, kind, key),
  CONSTRAINT definition_versions_revision_fkey FOREIGN KEY (tenant_id, revision)
    REFERENCES objects.revisions (tenant_id, number),
  CONSTRAINT definition_versions_action_check CHECK (action IN ('create', 'update', 'archive', 'restore')),
  CONSTRAINT definition_versions_spec_check CHECK (jsonb_typeof(spec) = 'object')
);

-- A revision's changes, and the set as of a revision.
CREATE INDEX definition_versions_tenant_id_revision_idx ON objects.definition_versions (tenant_id, revision);

-- What's written stays as it was: a revision and a version are history, and history only grows. Rows go only with
-- their workspace.
-- +goose StatementBegin
CREATE FUNCTION objects.refuse_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '%.% is history: its rows are never changed', TG_TABLE_SCHEMA, TG_TABLE_NAME
    USING ERRCODE = 'restrict_violation';
END
$$;
-- +goose StatementEnd

CREATE TRIGGER definition_versions_never_change BEFORE UPDATE ON objects.definition_versions
  FOR EACH ROW EXECUTE FUNCTION objects.refuse_change();
CREATE TRIGGER revisions_never_change BEFORE UPDATE ON objects.revisions
  FOR EACH ROW EXECUTE FUNCTION objects.refuse_change();

ALTER TABLE objects.heads ENABLE ROW LEVEL SECURITY;
ALTER TABLE objects.heads FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON objects.heads
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE objects.revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE objects.revisions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON objects.revisions
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE objects.definitions ENABLE ROW LEVEL SECURITY;
ALTER TABLE objects.definitions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON objects.definitions
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE objects.definition_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE objects.definition_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON objects.definition_versions
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE objects.definition_versions;
DROP TABLE objects.definitions;
DROP TABLE objects.revisions;
DROP TABLE objects.heads;
DROP FUNCTION objects.refuse_change();
