-- The records service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 20261210190551_records.sql.
-- The records of a workspace's custom objects (docs/engineering/objects-and-fields.md): one table for every such
-- object, each row naming its object's key, its values in jsonb by field key, in their stored forms. Filterable and
-- unique values are kept in the typed index table, and dated ones by period, both platform components in this schema
-- (internal/fields); numbers come from internal/sequence's counters.
--
-- The directory is one row per record of the workspace's, of every object: what a reference is checked against, and
-- what names a record wherever it's shown. The records service writes its own records' rows in their transactions.
--
-- Every table is the tenant's, isolated as every tenant-owned table is.
CREATE TABLE records.records (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  object text NOT NULL,
  number text,
  fields jsonb NOT NULL DEFAULT '{}',
  version integer NOT NULL DEFAULT 1,
  -- Its place in its object's feed of changes: every write takes the object's next, under the counter's lock until it
  -- commits, so the feed's order is the order changes became visible, and a reader past one has seen all before it.
  change bigint NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  -- A person, or null for a workspace's own token.
  created_by uuid,
  updated_by uuid,
  -- In the trash since, null when it isn't: a tombstone in the feed of changes.
  deleted_at timestamptz,
  -- When the client says it made the latest change, for an app that worked offline: kept beside updated_at, the
  -- server's, which is the source of truth.
  client_recorded_at timestamptz,
  CONSTRAINT records_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT records_fields_check CHECK (jsonb_typeof(fields) = 'object' AND octet_length(fields::text) <= 262144),
  CONSTRAINT records_version_check CHECK (version >= 1)
);

-- An object's records, newest first.
CREATE INDEX records_tenant_id_object_id_idx ON records.records (tenant_id, object, id);
-- An object's feed of changes, upserts and tombstones alike.
CREATE UNIQUE INDEX records_tenant_id_object_change_idx ON records.records (tenant_id, object, change);
-- Numbers are unique per object in a workspace, trashed records keeping theirs.
CREATE UNIQUE INDEX records_tenant_id_object_number_idx ON records.records (tenant_id, object, number)
  WHERE number IS NOT NULL;

CREATE TABLE records.directory (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  object text NOT NULL,
  id uuid NOT NULL,
  -- What names it: its display field's value, as text.
  display_name text NOT NULL DEFAULT '',
  owner_id uuid,
  deleted boolean NOT NULL DEFAULT false,
  subject_version integer NOT NULL DEFAULT 1,
  CONSTRAINT directory_pkey PRIMARY KEY (tenant_id, object, id),
  CONSTRAINT directory_display_name_check CHECK (char_length(display_name) <= 200)
);

ALTER TABLE records.records ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.records FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON records.records
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE records.directory ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.directory FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON records.directory
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 20261210190552_idempotency_keys.sql.
-- Idempotency keys (internal/idempotency): a POST's key, claimed in the transaction of its write, and once it has
-- answered, its answer, for a retry with the same key to get again rather than run twice. Kept for 24 hours, cleared a
-- few at a time as keys are claimed. The key is a SHA-256 of the caller's scope and their key, and the fingerprint one
-- of their key and their request: neither the key nor a body is kept.
--
-- The tenant's rows, isolated as every tenant-owned table's are.
CREATE TABLE records.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON records.idempotency_keys (tenant_id, created_at);

ALTER TABLE records.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON records.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
