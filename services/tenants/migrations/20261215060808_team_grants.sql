-- Team grants and teams within teams (docs/engineering/permissions.md#teams): a team grants permissions, each at a
-- reach, as a role does, and a member holds what their role and every team they're in grant, and those teams' parents.
--
-- A team may have a parent. team_ancestors is the closure of that tree: a row for every team and each team above it,
-- itself included at depth 0, so "every team above" and "every team below" are each one indexed read. The code writes
-- it beside each parent change, under the workspace's teams lock; a trigger writes each new team's own row, whatever
-- makes the team. A depth past 8 is refused here too.
--
-- Expand only: the code before this one reads none of it, and makes teams without a parent, which the trigger keeps
-- closed.

-- +goose Up
-- The parent's constraint checks every tenant's teams, as the owner past row-level security for this statement alone:
-- the policy is forced again before the transaction ends.
ALTER TABLE tenants.teams NO FORCE ROW LEVEL SECURITY;
ALTER TABLE tenants.teams ADD COLUMN parent_id uuid;
ALTER TABLE tenants.teams ADD CONSTRAINT teams_tenant_id_parent_id_fkey FOREIGN KEY (tenant_id, parent_id)
  REFERENCES tenants.teams (tenant_id, id);
ALTER TABLE tenants.teams ADD CONSTRAINT teams_parent_id_check CHECK (parent_id <> id);
ALTER TABLE tenants.teams FORCE ROW LEVEL SECURITY;

-- A team's teams: what deleting it moves to its parent, and what the foreign key checks.
CREATE INDEX teams_tenant_id_parent_id_idx ON tenants.teams (tenant_id, parent_id) WHERE parent_id IS NOT NULL;

-- What a team grants: each permission once, at its reach. A permission without an object is granted at all.
CREATE TABLE tenants.team_grants (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  team_id uuid NOT NULL,
  permission text NOT NULL,
  reach text NOT NULL,
  CONSTRAINT team_grants_pkey PRIMARY KEY (tenant_id, team_id, permission),
  CONSTRAINT team_grants_tenant_id_team_id_fkey FOREIGN KEY (tenant_id, team_id)
    REFERENCES tenants.teams (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT team_grants_reach_check CHECK (reach IN ('own', 'team', 'all'))
);

ALTER TABLE tenants.team_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.team_grants FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON tenants.team_grants
  USING (tenant_id = tenants.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Every team and each team above it, itself at depth 0: the closure of the teams' tree.
CREATE TABLE tenants.team_ancestors (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  team_id uuid NOT NULL,
  ancestor_id uuid NOT NULL,
  depth smallint NOT NULL,
  CONSTRAINT team_ancestors_pkey PRIMARY KEY (tenant_id, team_id, ancestor_id),
  CONSTRAINT team_ancestors_tenant_id_team_id_fkey FOREIGN KEY (tenant_id, team_id)
    REFERENCES tenants.teams (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT team_ancestors_tenant_id_ancestor_id_fkey FOREIGN KEY (tenant_id, ancestor_id)
    REFERENCES tenants.teams (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT team_ancestors_depth_check CHECK (depth BETWEEN 0 AND 8),
  CONSTRAINT team_ancestors_self_check CHECK ((depth = 0) = (team_id = ancestor_id))
);

-- Every team below a team: whose members its grants reach, and whose records its members reach.
CREATE INDEX team_ancestors_tenant_id_ancestor_id_idx ON tenants.team_ancestors (tenant_id, ancestor_id, team_id);

ALTER TABLE tenants.team_ancestors ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.team_ancestors FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON tenants.team_ancestors
  USING (tenant_id = tenants.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Every team made is in the closure, as its own ancestor, however it's made (created, imported).
-- +goose StatementBegin
CREATE FUNCTION tenants.team_closure_self() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO tenants.team_ancestors (tenant_id, team_id, ancestor_id, depth)
  VALUES (NEW.tenant_id, NEW.id, NEW.id, 0);
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER teams_closure_self AFTER INSERT ON tenants.teams
  FOR EACH ROW EXECUTE FUNCTION tenants.team_closure_self();

-- The teams already made, each its own ancestor, as the owner past row-level security for this statement alone.
ALTER TABLE tenants.teams NO FORCE ROW LEVEL SECURITY;
ALTER TABLE tenants.team_ancestors NO FORCE ROW LEVEL SECURITY;
INSERT INTO tenants.team_ancestors (tenant_id, team_id, ancestor_id, depth)
SELECT tenant_id, id, id, 0 FROM tenants.teams;
ALTER TABLE tenants.teams FORCE ROW LEVEL SECURITY;
ALTER TABLE tenants.team_ancestors FORCE ROW LEVEL SECURITY;
