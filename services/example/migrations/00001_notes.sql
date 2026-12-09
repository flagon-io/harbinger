-- Notes: a tenant's short texts. The shape every tenant-owned table has: a UUIDv7 key, tenant_id leading every index,
-- and row-level security enabled and forced, with the one policy matching tenant_id to the transaction's tenant.

-- +goose Up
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

-- +goose Down
DROP TABLE example.notes;
