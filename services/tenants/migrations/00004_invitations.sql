-- What a team needs of a workspace (docs/engineering/workspaces.md): invitations to it, the limits on sending them,
-- the slugs it had, and the guarantee that it always has an owner.
--
-- An invitation is its workspace's, seen from it (app.tenant_id), or by the person invited, as themselves
-- (database.AsUser): by their account (app.user_id), or by one of their verified addresses (app.user_emails, which
-- tenants asks identity for and sets beside app.user_id). A workspace is now seen by someone it has invited too, so
-- the invitation can name it. Nothing else sees either.
--
-- Expand only: the code before this one reads none of the new tables, and the trigger holds it to what it already
-- does (it never leaves a workspace without an owner).

-- +goose Up
CREATE TABLE tenants.invitations (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  -- Who's invited: an address, as it was written, or an account; never both.
  email text,
  user_id uuid,
  role text NOT NULL,
  invited_by uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  -- When it was last sent: it works for seven days from then, and resending starts them over.
  sent_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL DEFAULT now() + interval '7 days',
  CONSTRAINT invitations_pkey PRIMARY KEY (id),
  CONSTRAINT invitations_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id) ON DELETE CASCADE,
  CONSTRAINT invitations_role_check CHECK (role IN ('owner', 'admin', 'member')),
  CONSTRAINT invitations_invitee_check CHECK ((email IS NULL) <> (user_id IS NULL)),
  CONSTRAINT invitations_email_check CHECK (email = btrim(email) AND char_length(email) BETWEEN 3 AND 254
                                            AND email LIKE '%_@_%')
);

-- One invitation to a workspace for an address, however it's cased, or for an account.
CREATE UNIQUE INDEX invitations_tenant_id_email_key ON tenants.invitations (tenant_id, lower(email));
CREATE UNIQUE INDEX invitations_tenant_id_user_id_key ON tenants.invitations (tenant_id, user_id);
-- A workspace's pending invitations, newest first.
CREATE INDEX invitations_tenant_id_id_idx ON tenants.invitations (tenant_id, id);
-- A person's, across workspaces: the two indexes here not led by tenant_id, since these lookups are by person.
CREATE INDEX invitations_user_id_idx ON tenants.invitations (user_id) WHERE user_id IS NOT NULL;
CREATE INDEX invitations_email_idx ON tenants.invitations (lower(email)) WHERE email IS NOT NULL;

ALTER TABLE tenants.invitations ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.invitations FORCE ROW LEVEL SECURITY;

-- Seen from its workspace, or by the person invited; written only from its workspace, except that the person invited
-- may delete it (declining).
CREATE POLICY tenant_isolation ON tenants.invitations
  USING (tenant_id = tenants.current_tenant()
         OR user_id = NULLIF(current_setting('app.user_id', true), '')::uuid
         OR lower(email) = ANY (coalesce(NULLIF(current_setting('app.user_emails', true), '')::text[], '{}')))
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER POLICY tenant_isolation ON tenants.workspaces
  USING (id = tenants.current_tenant()
         OR EXISTS (SELECT 1 FROM tenants.memberships m
                    WHERE m.tenant_id = workspaces.id
                      AND m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid)
         OR EXISTS (SELECT 1 FROM tenants.invitations i WHERE i.tenant_id = workspaces.id))
  WITH CHECK (id = current_setting('app.tenant_id')::uuid);

-- A workspace's members, by when they joined.
CREATE INDEX memberships_tenant_id_created_at_idx ON tenants.memberships (tenant_id, created_at, user_id);

-- Limits on sending invitations (docs/engineering/workspaces.md#invitations), by the generic cell rate algorithm, as
-- identity.client_limits counts: one row per limit and what it counts (a workspace, an address), holding when its
-- whole allowance is back. The key is a SHA-256 hash of the limit's name and what it counts: no address is kept. No
-- tenant_id: a limit on an address counts every workspace's invitations to it.
CREATE TABLE tenants.invitation_limits (
  key bytea NOT NULL,
  full_at timestamptz NOT NULL,
  CONSTRAINT invitation_limits_pkey PRIMARY KEY (key),
  CONSTRAINT invitation_limits_key_check CHECK (octet_length(key) = 32)
);

CREATE INDEX invitation_limits_full_at_idx ON tenants.invitation_limits (full_at);

-- The slugs a workspace had: for 90 days after a change, its members' old links still find it. Each person finds a
-- workspace by its slug among their own alone; held_slugs keeps the slug from every other workspace meanwhile.
CREATE TABLE tenants.slug_redirects (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  slug text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT slug_redirects_pkey PRIMARY KEY (tenant_id, slug),
  CONSTRAINT slug_redirects_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id)
    ON DELETE CASCADE
);

ALTER TABLE tenants.slug_redirects ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.slug_redirects FORCE ROW LEVEL SECURITY;

-- Seen from its workspace, or by its members; written only from its workspace.
CREATE POLICY tenant_isolation ON tenants.slug_redirects
  USING (tenant_id = tenants.current_tenant()
         OR EXISTS (SELECT 1 FROM tenants.memberships m
                    WHERE m.tenant_id = slug_redirects.tenant_id
                      AND m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid))
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A workspace always has an owner. The code takes the workspace's lock before changing its memberships, so two
-- owners stepping down at once take turns; this checks, as the transaction commits, that a workspace that still
-- exists (deleting one deletes its memberships too) has an owner left, so a path that forgets can't leave it with none.
-- It runs as the caller, under row-level security, so it sees what the transaction's workspace sees.
-- +goose StatementBegin
CREATE FUNCTION tenants.check_workspace_owner() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM tenants.workspaces w WHERE w.id = OLD.tenant_id)
     AND NOT EXISTS (SELECT 1 FROM tenants.memberships m WHERE m.tenant_id = OLD.tenant_id AND m.role = 'owner') THEN
    RAISE EXCEPTION 'a workspace keeps at least one owner'
      USING ERRCODE = 'check_violation', CONSTRAINT = 'memberships_owner_check';
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER memberships_owner_check
  AFTER UPDATE OF role OR DELETE ON tenants.memberships
  DEFERRABLE INITIALLY DEFERRED
  FOR EACH ROW WHEN (OLD.role = 'owner')
  EXECUTE FUNCTION tenants.check_workspace_owner();

-- +goose Down
DROP TRIGGER memberships_owner_check ON tenants.memberships;
DROP FUNCTION tenants.check_workspace_owner();
DROP TABLE tenants.slug_redirects;
DROP TABLE tenants.invitation_limits;
DROP INDEX tenants.memberships_tenant_id_created_at_idx;
ALTER POLICY tenant_isolation ON tenants.workspaces
  USING (id = tenants.current_tenant()
         OR EXISTS (SELECT 1 FROM tenants.memberships m
                    WHERE m.tenant_id = workspaces.id
                      AND m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid))
  WITH CHECK (id = current_setting('app.tenant_id')::uuid);
DROP TABLE tenants.invitations;
