-- A workspace's own roles (docs/engineering/permissions.md#roles): each a key, a name and a description, and versions of
-- what it grants, each immutable once published. A member with one holds its published version's grants; editing makes
-- a draft, the one version not yet published, and publishing it changes what everyone with the role may do.
--
-- A membership's role stays its role's key: a built-in role's, as before, or a custom one's, which role_id then names,
-- so deleting a role members hold is refused by the database too.
--
-- Expand only: the code before this one reads neither table, and writes only built-in roles, which the new check keeps
-- taking.

-- +goose Up
CREATE TABLE tenants.roles (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  -- Fixed once made: memberships name it. Never a built-in role's, nor one kept for a built-in role to come.
  key text NOT NULL,
  name text NOT NULL,
  description text,
  -- The version members get, or null until it's first published.
  published_version integer,
  -- The record's version, one more with each change to it: its ETag.
  version integer NOT NULL DEFAULT 1,
  -- What it was made with, for a client's retry of its create by the role's ID (httpapi.CreateDigest).
  create_digest bytea,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT roles_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT roles_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id) ON DELETE CASCADE,
  CONSTRAINT roles_key_check CHECK (key ~ '^[a-z][a-z0-9]*(-[a-z0-9]+)*$' AND char_length(key) <= 40
    AND key NOT IN ('owner', 'admin', 'member', 'billing', 'guest', 'custom')),
  CONSTRAINT roles_name_check CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 100),
  CONSTRAINT roles_description_check CHECK (char_length(description) BETWEEN 1 AND 500)
);

CREATE UNIQUE INDEX roles_tenant_id_key_key ON tenants.roles (tenant_id, key);

ALTER TABLE tenants.roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.roles FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON tenants.roles
  USING (tenant_id = tenants.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A role's versions: what each grants, [{"permission": "crm.deal:read", "reach": "team"}], and when it was published,
-- and by whom; the one not yet published, at most one and always the latest, is the draft.
CREATE TABLE tenants.role_versions (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  role_id uuid NOT NULL,
  version integer NOT NULL,
  grants jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  published_at timestamptz,
  published_by uuid,
  CONSTRAINT role_versions_pkey PRIMARY KEY (tenant_id, role_id, version),
  CONSTRAINT role_versions_tenant_id_role_id_fkey FOREIGN KEY (tenant_id, role_id)
    REFERENCES tenants.roles (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT role_versions_version_check CHECK (version >= 1),
  CONSTRAINT role_versions_grants_check CHECK (jsonb_typeof(grants) = 'array')
);

ALTER TABLE tenants.role_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.role_versions FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON tenants.role_versions
  USING (tenant_id = tenants.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- The new constraints check every tenant's memberships against the roles, as the owner past row-level security for
-- these statements alone: the policies are forced again before the transaction ends.
ALTER TABLE tenants.memberships NO FORCE ROW LEVEL SECURITY;
ALTER TABLE tenants.roles NO FORCE ROW LEVEL SECURITY;
ALTER TABLE tenants.memberships ADD COLUMN role_id uuid;
ALTER TABLE tenants.memberships ADD CONSTRAINT memberships_tenant_id_role_id_fkey FOREIGN KEY (tenant_id, role_id)
  REFERENCES tenants.roles (tenant_id, id) ON DELETE RESTRICT;
ALTER TABLE tenants.memberships DROP CONSTRAINT memberships_role_check;
ALTER TABLE tenants.memberships ADD CONSTRAINT memberships_role_check CHECK (
  (role_id IS NULL AND role IN ('owner', 'admin', 'member'))
  OR (role_id IS NOT NULL AND role NOT IN ('owner', 'admin', 'member')));
ALTER TABLE tenants.memberships FORCE ROW LEVEL SECURITY;
ALTER TABLE tenants.roles FORCE ROW LEVEL SECURITY;

-- Who holds a role: what deleting it counts, and what the foreign key checks.
CREATE INDEX memberships_tenant_id_role_id_idx ON tenants.memberships (tenant_id, role_id) WHERE role_id IS NOT NULL;
