-- Teams (docs/engineering/workspaces.md#teams): a workspace's named groups of its members, each member of a team a
-- maintainer or a member of it. Both tables are the workspace's, seen and written only from it (app.tenant_id).
--
-- A team's member is a workspace member first: team_members references the membership, so removing someone from the
-- workspace removes them from its teams in the same statement, and nobody outside the workspace can be put in one.
--
-- Expand only: the code before this one reads neither table.

-- +goose Up
CREATE TABLE tenants.teams (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  -- Its address in the workspace: /<workspace>/teams/<slug>. Unique in the workspace, not across them.
  slug text NOT NULL,
  name text NOT NULL,
  description text,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT teams_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT teams_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id) ON DELETE CASCADE,
  CONSTRAINT teams_slug_check CHECK (char_length(slug) BETWEEN 1 AND 100 AND slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
  CONSTRAINT teams_name_check CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 100),
  CONSTRAINT teams_description_check CHECK (char_length(description) BETWEEN 1 AND 500)
);

CREATE UNIQUE INDEX teams_tenant_id_slug_key ON tenants.teams (tenant_id, slug);
-- A workspace's teams, by name.
CREATE INDEX teams_tenant_id_name_idx ON tenants.teams (tenant_id, lower(name), id);

ALTER TABLE tenants.teams ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.teams FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON tenants.teams
  USING (tenant_id = tenants.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TABLE tenants.team_members (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  team_id uuid NOT NULL,
  user_id uuid NOT NULL,
  role text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT team_members_pkey PRIMARY KEY (tenant_id, team_id, user_id),
  CONSTRAINT team_members_tenant_id_team_id_fkey FOREIGN KEY (tenant_id, team_id)
    REFERENCES tenants.teams (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT team_members_tenant_id_user_id_fkey FOREIGN KEY (tenant_id, user_id)
    REFERENCES tenants.memberships (tenant_id, user_id) ON DELETE CASCADE,
  CONSTRAINT team_members_role_check CHECK (role IN ('maintainer', 'member'))
);

-- A member's teams, and what removing them from the workspace cascades through.
CREATE INDEX team_members_tenant_id_user_id_idx ON tenants.team_members (tenant_id, user_id);
-- A team's members, by when they were added.
CREATE INDEX team_members_tenant_id_team_id_created_at_idx
  ON tenants.team_members (tenant_id, team_id, created_at, user_id);

ALTER TABLE tenants.team_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.team_members FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON tenants.team_members
  USING (tenant_id = tenants.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE tenants.team_members;
DROP TABLE tenants.teams;
