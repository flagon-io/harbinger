-- The example service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 00001_notes.sql.
-- Notes: a tenant's short texts. The shape every tenant-owned table has: a UUIDv7 key, tenant_id leading every index,
-- and row-level security enabled and forced, with the one policy matching tenant_id to the transaction's tenant.
CREATE TABLE example.notes (
  id uuid NOT NULL DEFAULT uuidv7(),
  -- The transaction's tenant (database.InTenant sets it); with none, the insert fails rather than guessing.
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  body text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT notes_pkey PRIMARY KEY (id),
  CONSTRAINT notes_body_check CHECK (char_length(body) BETWEEN 1 AND 10000)
);

-- Listing a tenant's notes, newest first: tenant_id leads.
CREATE INDEX notes_tenant_id_id_idx ON example.notes (tenant_id, id);

ALTER TABLE example.notes ENABLE ROW LEVEL SECURITY;
ALTER TABLE example.notes FORCE ROW LEVEL SECURITY;

-- No tenant set means NULL, which matches no row: a query without a tenant sees nothing and writes nothing.
CREATE POLICY tenant_isolation ON example.notes
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- From 00002_tenant_required.sql.
-- A query that forgets its tenant errors, rather than quietly seeing no rows: current_setting without missing_ok
-- errors where app.tenant_id was never set on the connection, and the cast to uuid errors where a past transaction's
-- SET LOCAL left it ''. A silent empty answer reads as "there are none", and a bug hides behind it; an error is found.
-- The code already sets a tenant for every query (database.InTenant), so this is safe beside it.
ALTER POLICY tenant_isolation ON example.notes
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 00003_idempotency_keys.sql.
-- Idempotency keys (internal/idempotency): a POST's key, claimed in the transaction of its write, and once it has
-- answered, its answer, for a retry with the same key to get again rather than run twice. Kept for 24 hours, cleared a
-- few at a time as keys are claimed. The key is a SHA-256 of the caller's scope and their key, and the fingerprint one
-- of their key and their request: neither the key nor a body is kept.
--
-- An answer is the tenant's data, so the rows are the tenant's, isolated as every tenant-owned table's are: tenant_id
-- leading every index, and row-level security enabled and forced. Copy this for a service whose writes are a
-- tenant's; one whose writes belong to no tenant yet (a sign-up, a new workspace) drops tenant_id and the policy, as
-- services/tenants' does. Either way the primary key is idempotency_keys_pkey, which a claim names.
--
-- Expand only: the code before this one never reads the table.
CREATE TABLE example.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON example.idempotency_keys (tenant_id, created_at);

ALTER TABLE example.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE example.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON example.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 20261210190548_custom_fields.sql.
-- A note's custom values (docs/engineering/objects-and-fields.md#where-values-live): the workspace's fields on
-- example.note, by key, in their stored forms, validated against their definitions on every write. Filterable and
-- unique ones are in the index table, and dated ones by period, both internal/fields' tables in this schema.
--
-- Expand only, safe beside the code before it: a constant default adds the column without rewriting the table, and
-- that code names its columns, so it never reads it and its inserts take the default.
ALTER TABLE example.notes ADD COLUMN custom_fields jsonb NOT NULL DEFAULT '{}';
ALTER TABLE example.notes ADD CONSTRAINT notes_custom_fields_check
  CHECK (jsonb_typeof(custom_fields) = 'object' AND octet_length(custom_fields::text) <= 262144) NOT VALID;
ALTER TABLE example.notes VALIDATE CONSTRAINT notes_custom_fields_check;
