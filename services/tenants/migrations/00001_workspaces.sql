-- Workspaces, the tenants people see, and who belongs to each. A workspace's ID is its tenant's: every row it owns, in
-- any service, carries it as tenant_id.
--
-- A person can belong to several workspaces, so a membership is seen two ways, each under row-level security: from
-- its workspace (app.tenant_id, database.InTenant), and by its own member across workspaces (app.user_id,
-- database.AsUser), which is how someone lists the workspaces they can switch between. Nothing else sees one.

-- +goose Up
CREATE TABLE tenants.workspaces (
  id uuid NOT NULL,
  -- Its address: /<slug> in www, /workspaces/<slug> in the API, and one day <slug>.useharbinger.com, so a DNS label.
  slug text NOT NULL,
  name text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT workspaces_pkey PRIMARY KEY (id),
  CONSTRAINT workspaces_slug_key UNIQUE (slug),
  CONSTRAINT workspaces_slug_check CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$' AND slug NOT LIKE '%--%'),
  CONSTRAINT workspaces_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 100)
);

CREATE TABLE tenants.memberships (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  user_id uuid NOT NULL,
  role text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT memberships_pkey PRIMARY KEY (tenant_id, user_id),
  CONSTRAINT memberships_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id) ON DELETE CASCADE,
  CONSTRAINT memberships_role_check CHECK (role IN ('owner', 'admin', 'member'))
);

-- A person's workspaces, across tenants: the one index here not led by tenant_id, since this lookup is by person.
CREATE INDEX memberships_user_id_idx ON tenants.memberships (user_id);

ALTER TABLE tenants.memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.memberships FORCE ROW LEVEL SECURITY;

-- Seen from its workspace, or by its member; written only from its workspace.
CREATE POLICY tenant_isolation ON tenants.memberships
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
         OR user_id = NULLIF(current_setting('app.user_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE tenants.workspaces ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.workspaces FORCE ROW LEVEL SECURITY;

-- A workspace is seen from itself, or by its members; created and changed only from itself.
CREATE POLICY tenant_isolation ON tenants.workspaces
  USING (id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
         OR EXISTS (SELECT 1 FROM tenants.memberships m
                    WHERE m.tenant_id = workspaces.id
                      AND m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid))
  WITH CHECK (id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE tenants.memberships;
DROP TABLE tenants.workspaces;
