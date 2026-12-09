-- A person's grants to clients (docs/engineering/apps.md#the-data-model), seen two ways, each under row-level
-- security:
--
--   authorizations           a person's grant: one live per person and client, its scopes, whether it reaches all
--                            their workspaces or those selected, and the app version they accepted. By user: no
--                            tenant_id, read as that person (database.AsUser), never from a workspace.
--   authorization_workspaces the workspaces a selected grant reaches, one row each, user_id and client_id repeated
--                            from the grant (and held to it), so a workspace's owners and admins see the grants
--                            reaching it (database.InTenant), and the person sees theirs (database.AsUser).
--
-- A grant only narrows: the edge still asks for the membership (auth.Workspaces), so a row naming a workspace its
-- person isn't in reaches nothing.

-- +goose Up
CREATE TABLE apps.authorizations (
  id uuid NOT NULL DEFAULT uuidv7(),
  user_id uuid NOT NULL DEFAULT current_setting('app.user_id')::uuid,
  client_id uuid NOT NULL,
  app_version_id uuid NOT NULL,
  scopes text[] NOT NULL,
  workspace_mode text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  last_used_at timestamptz,
  revoked_at timestamptz,
  CONSTRAINT authorizations_pkey PRIMARY KEY (id),
  -- What authorization_workspaces' rows are held to: their repeated user_id and client_id are the grant's.
  CONSTRAINT authorizations_id_user_id_client_id_key UNIQUE (id, user_id, client_id),
  CONSTRAINT authorizations_client_id_fkey FOREIGN KEY (client_id) REFERENCES apps.clients (id),
  CONSTRAINT authorizations_app_version_id_fkey FOREIGN KEY (app_version_id) REFERENCES apps.app_versions (id),
  CONSTRAINT authorizations_scopes_check CHECK (cardinality(scopes) > 0),
  CONSTRAINT authorizations_workspace_mode_check CHECK (workspace_mode IN ('all', 'selected'))
);

-- One live grant per person and client: asking for more grows it. A revoked one stays, for the record.
CREATE UNIQUE INDEX authorizations_user_id_client_id_key ON apps.authorizations (user_id, client_id)
  WHERE revoked_at IS NULL;

ALTER TABLE apps.authorizations ENABLE ROW LEVEL SECURITY;
ALTER TABLE apps.authorizations FORCE ROW LEVEL SECURITY;

-- A person's alone, read and written as them. With no person set, a query errors rather than seeing nothing.
CREATE POLICY user_isolation ON apps.authorizations
  USING (user_id = current_setting('app.user_id')::uuid)
  WITH CHECK (user_id = current_setting('app.user_id')::uuid);

CREATE TABLE apps.authorization_workspaces (
  tenant_id uuid NOT NULL,
  authorization_id uuid NOT NULL,
  user_id uuid NOT NULL,
  client_id uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT authorization_workspaces_pkey PRIMARY KEY (tenant_id, authorization_id),
  CONSTRAINT authorization_workspaces_authorization_fkey FOREIGN KEY (authorization_id, user_id, client_id)
    REFERENCES apps.authorizations (id, user_id, client_id) ON DELETE CASCADE
);

-- A person's grants' workspaces, across tenants: the one index here not led by tenant_id, since this lookup is by
-- person, as tenants.memberships' is.
CREATE INDEX authorization_workspaces_user_id_idx ON apps.authorization_workspaces (user_id, authorization_id);

-- The tenant a policy compares with: the transaction's, NULL when acting as a person across workspaces, and an error
-- when neither is set, so a query that forgets who it's for fails. A value, not a condition, so an index scan works
-- it out before reading a row.
-- +goose StatementBegin
CREATE FUNCTION apps.current_tenant() RETURNS uuid
LANGUAGE plpgsql STABLE AS $$
BEGIN
  IF coalesce(current_setting('app.tenant_id', true), '') <> '' THEN
    RETURN current_setting('app.tenant_id')::uuid;
  END IF;
  IF coalesce(current_setting('app.user_id', true), '') <> '' THEN
    RETURN NULL;
  END IF;
  RAISE EXCEPTION 'no tenant or user set: query in database.InTenant or database.AsUser'
    USING ERRCODE = 'insufficient_privilege';
END
$$;
-- +goose StatementEnd

ALTER TABLE apps.authorization_workspaces ENABLE ROW LEVEL SECURITY;
ALTER TABLE apps.authorization_workspaces FORCE ROW LEVEL SECURITY;

-- Seen, and removed, from its workspace or by its person; written by its person alone, as they grant: a workspace's
-- admins never add to a member's grant.
CREATE POLICY tenant_isolation ON apps.authorization_workspaces
  USING (tenant_id = apps.current_tenant()
         OR user_id = NULLIF(current_setting('app.user_id', true), '')::uuid)
  WITH CHECK (user_id = current_setting('app.user_id')::uuid);

-- +goose Down
DROP TABLE apps.authorization_workspaces;
DROP FUNCTION apps.current_tenant();
DROP TABLE apps.authorizations;
