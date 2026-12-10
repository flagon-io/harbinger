-- The tenants service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 00001_workspaces.sql.
-- Workspaces, the tenants people see, and who belongs to each. A workspace's ID is its tenant's: every row it owns, in
-- any service, carries it as tenant_id.
--
-- A person can belong to several workspaces, so a membership is seen two ways, each under row-level security: from
-- its workspace (app.tenant_id, database.InTenant), and by its own member across workspaces (app.user_id,
-- database.AsUser), which is how someone lists the workspaces they can switch between. Nothing else sees one.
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

-- From 00002_tenant_required.sql.
-- A query that forgets who it's for errors, rather than quietly seeing no rows: a silent empty answer reads as "there
-- are none", and a bug hides behind it. Each policy still reads a membership or a workspace two ways, from its
-- workspace (app.tenant_id, database.InTenant) or by its member (app.user_id, database.AsUser), but the tenant it
-- compares with is now tenants.current_tenant(), which raises when neither is set. It's a value, not a condition, so
-- an index scan works it out before reading a row, and the policies stay usable by their indexes. A write still needs
-- the workspace's tenant: current_setting without missing_ok errors where it was never set on the connection, and the
-- cast to uuid errors where a past transaction's SET LOCAL left it ''. The code already sets one or the other for
-- every query, so this is safe beside it.
-- +goose StatementBegin
CREATE FUNCTION tenants.current_tenant() RETURNS uuid
LANGUAGE plpgsql STABLE AS $$
BEGIN
  IF coalesce(current_setting('app.tenant_id', true), '') <> '' THEN
    RETURN current_setting('app.tenant_id')::uuid;
  END IF;
  IF coalesce(current_setting('app.user_id', true), '') <> '' THEN
    RETURN NULL; -- acting as a person, across workspaces: their memberships decide
  END IF;
  RAISE EXCEPTION 'no tenant or user set: query in database.InTenant or database.AsUser'
    USING ERRCODE = 'insufficient_privilege';
END
$$;
-- +goose StatementEnd

ALTER POLICY tenant_isolation ON tenants.memberships
  USING (tenant_id = tenants.current_tenant()
         OR user_id = NULLIF(current_setting('app.user_id', true), '')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER POLICY tenant_isolation ON tenants.workspaces
  USING (id = tenants.current_tenant()
         OR EXISTS (SELECT 1 FROM tenants.memberships m
                    WHERE m.tenant_id = workspaces.id
                      AND m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid))
  WITH CHECK (id = current_setting('app.tenant_id')::uuid);

-- From 00003_idempotency_keys.sql.
-- Idempotency keys (internal/idempotency): a POST's key, claimed in the transaction of its write, and once it has
-- answered, its answer, for a retry with the same key to get again rather than run twice. Kept for 24 hours, cleared a
-- few at a time as keys are claimed. The key is a SHA-256 of the caller's scope and their key, and the fingerprint one
-- of their key and their request: neither the key nor a body (which may hold a password) is kept.
--
-- No tenant_id: what it guards belongs to no tenant yet. A service whose writes are a tenant's copies
-- services/example's instead, whose rows are under row-level security.
--
-- Expand only: the code before this one never reads the table.
CREATE TABLE tenants.idempotency_keys (
  key bytea NOT NULL,
  fingerprint bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz,
  status smallint,
  headers jsonb,
  body bytea,
  CONSTRAINT idempotency_keys_pkey PRIMARY KEY (key),
  CONSTRAINT idempotency_keys_key_check CHECK (octet_length(key) = 32),
  CONSTRAINT idempotency_keys_fingerprint_check CHECK (octet_length(fingerprint) = 32)
);

CREATE INDEX idempotency_keys_created_at_idx ON tenants.idempotency_keys (created_at);

-- From 00004_invitations.sql.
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

-- From 00005_held_slugs.sql.
-- The slugs held while they redirect: no other workspace may take one until held_until, so none receives the traffic
-- meant for the workspace that had it. Global, as a slug is: only the slug and when it's free, never whose it was, so
-- it holds nothing of any tenant's (who had it is slug_redirects', under row-level security).
CREATE TABLE tenants.held_slugs (
  slug text NOT NULL,
  held_until timestamptz NOT NULL,
  CONSTRAINT held_slugs_pkey PRIMARY KEY (slug)
);

CREATE INDEX held_slugs_held_until_idx ON tenants.held_slugs (held_until);

-- A workspace can't take a held slug, whatever path makes or renames it: refused as a taken slug is.
-- +goose StatementBegin
CREATE FUNCTION tenants.check_slug_held() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM tenants.held_slugs h WHERE h.slug = NEW.slug AND h.held_until > now()) THEN
    RAISE EXCEPTION 'the slug % is held', NEW.slug
      USING ERRCODE = 'unique_violation', CONSTRAINT = 'workspaces_slug_key';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER workspaces_slug_held_insert BEFORE INSERT ON tenants.workspaces
  FOR EACH ROW EXECUTE FUNCTION tenants.check_slug_held();
CREATE TRIGGER workspaces_slug_held_update BEFORE UPDATE OF slug ON tenants.workspaces
  FOR EACH ROW WHEN (OLD.slug IS DISTINCT FROM NEW.slug) EXECUTE FUNCTION tenants.check_slug_held();

-- From 00006_plans.sql.
-- A workspace's plan, where it stands with the payment provider, and an operator's grant: what its entitlements are
-- decided from (internal/entitlements). An installation without billing stores them all the same and gives every
-- workspace unlimited entitlements whatever they say, so turning billing on later finds every workspace on Free, and
-- nothing is lost either way.
--
-- Additions with constant defaults: no rewrite, and safe beside code that doesn't know them (its inserts take the
-- defaults).
ALTER TABLE tenants.workspaces
  ADD COLUMN plan text NOT NULL DEFAULT 'free',
  -- pending: Pay as you go chosen, its payment method not yet on file.
  ADD COLUMN plan_status text NOT NULL DEFAULT 'active',
  -- An operator's grant, without payment: Pay as you go's capacity, or unlimited. Never set by the workspace.
  ADD COLUMN complimentary text,
  ADD CONSTRAINT workspaces_plan_check CHECK (plan IN ('free', 'pay_as_you_go')),
  ADD CONSTRAINT workspaces_plan_status_check
    CHECK (plan_status = 'active' OR (plan_status = 'pending' AND plan = 'pay_as_you_go')),
  ADD CONSTRAINT workspaces_complimentary_check CHECK (complimentary IN ('pay_as_you_go', 'unlimited'));

-- From 00007_domains.sql.
-- The domains a workspace proves it owns (docs/engineering/workspaces.md#verified-domains): an owner adds one, publishes
-- the TXT record it's given, and verifies it. A domain may be added by any number of workspaces, each with its own
-- record, but verified by only one at a time.
--
-- Expand only: the code before this one reads neither table.
CREATE TABLE tenants.domains (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  -- Lowercased ASCII, as DNS compares it: an internationalized domain in its punycode (xn--) form.
  domain text NOT NULL,
  -- The value its TXT record must hold: random, and the workspace's own, so no other workspace's record proves it.
  token text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  -- When its record was found: null until then.
  verified_at timestamptz,
  CONSTRAINT domains_pkey PRIMARY KEY (id),
  CONSTRAINT domains_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id) ON DELETE CASCADE,
  CONSTRAINT domains_domain_check CHECK (char_length(domain) BETWEEN 4 AND 253
    AND domain ~ '^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$'),
  CONSTRAINT domains_token_check CHECK (token ~ '^[a-z2-7]{32}$')
);

-- One row a domain in a workspace; its domains, by name.
CREATE UNIQUE INDEX domains_tenant_id_domain_key ON tenants.domains (tenant_id, domain);

ALTER TABLE tenants.domains ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.domains FORCE ROW LEVEL SECURITY;

-- Seen and written only from its workspace.
CREATE POLICY tenant_isolation ON tenants.domains
  USING (tenant_id = tenants.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- The verified domains: one row a domain, so a second workspace can't verify one that's verified. Global, as a domain
-- is, and like held_slugs: only the domain, never whose it is (that's domains', under row-level security). Its rows
-- follow domains' alone, by the trigger below, so no path can verify a domain without claiming it, or remove a
-- verified one and leave it claimed.
CREATE TABLE tenants.claimed_domains (
  domain text NOT NULL,
  CONSTRAINT claimed_domains_pkey PRIMARY KEY (domain)
);

-- +goose StatementBegin
CREATE FUNCTION tenants.claim_domain() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP IN ('UPDATE', 'DELETE') AND OLD.verified_at IS NOT NULL THEN
    DELETE FROM tenants.claimed_domains WHERE domain = OLD.domain;
  END IF;
  IF TG_OP IN ('INSERT', 'UPDATE') AND NEW.verified_at IS NOT NULL THEN
    -- Another workspace's claim is a unique violation of claimed_domains_pkey: the caller says it's taken.
    INSERT INTO tenants.claimed_domains (domain) VALUES (NEW.domain);
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER domains_claim AFTER INSERT OR UPDATE OF domain, verified_at OR DELETE ON tenants.domains
  FOR EACH ROW EXECUTE FUNCTION tenants.claim_domain();

-- From 00008_teams.sql.
-- Teams (docs/engineering/workspaces.md#teams): a workspace's named groups of its members, each member of a team a
-- maintainer or a member of it. Both tables are the workspace's, seen and written only from it (app.tenant_id).
--
-- A team's member is a workspace member first: team_members references the membership, so removing someone from the
-- workspace removes them from its teams in the same statement, and nobody outside the workspace can be put in one.
--
-- Expand only: the code before this one reads neither table.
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

-- From 00009_domain_claims.sql.
-- Verified domains, hardened (docs/engineering/single-sign-on.md#verified-domains):
--
--   - A claim covers the domain's subtree: while one workspace has verified a domain, no other may verify it, a domain
--     under it, or one above it. Postgres refuses it, whatever the code does: the claim trigger takes a lock on each
--     of the domain's names of two labels or more (shortest first, so two claims never wait on each other in a
--     circle), then looks for a claim above or below it that isn't the claiming workspace's own.
--   - Each verified domain is checked again (its failed checks counted here, the schedule in jobs.jobs).
--   - A workspace that has proven it controls a domain's DNS (its own record found) may see the verified rows of other
--     workspaces whose domains overlap it, to check their records at once: app.proven_domain, set for that
--     transaction alone. It sees them only to read; writing stays its own workspace's.
--
-- Expand only: the new columns have defaults, and the trigger refuses only what the code before refused or never did.
ALTER TABLE tenants.domains
  -- When its record was last looked for, and how many looks in a row haven't found it since failing_since.
  ADD COLUMN checked_at timestamptz,
  ADD COLUMN failed_checks integer NOT NULL DEFAULT 0,
  ADD COLUMN failing_since timestamptz,
  ADD CONSTRAINT domains_failed_checks_check CHECK (failed_checks >= 0);

-- Whether one domain is the other, or under it: a.example.com and example.com overlap; example.com and
-- notexample.com don't.
-- +goose StatementBegin
CREATE FUNCTION tenants.domains_overlap(a text, b text) RETURNS boolean
LANGUAGE sql IMMUTABLE AS $$
  SELECT a = b OR right(a, char_length(b) + 1) = '.' || b OR right(b, char_length(a) + 1) = '.' || a
$$;
-- +goose StatementEnd

-- The claims under a domain, found by their reversed names' prefix.
CREATE INDEX claimed_domains_reversed_idx ON tenants.claimed_domains (reverse(domain) text_pattern_ops);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION tenants.claim_domain() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  labels text[];
  names text[] := '{}';
BEGIN
  IF TG_OP IN ('UPDATE', 'DELETE') AND OLD.verified_at IS NOT NULL THEN
    DELETE FROM tenants.claimed_domains WHERE domain = OLD.domain;
  END IF;
  IF TG_OP IN ('INSERT', 'UPDATE') AND NEW.verified_at IS NOT NULL THEN
    -- The domain's names of two labels or more, shortest first: example.com, then a.example.com.
    labels := string_to_array(NEW.domain, '.');
    FOR i IN REVERSE cardinality(labels) - 1 .. 1 LOOP
      names := names || array_to_string(labels[i:], '.');
    END LOOP;
    FOR i IN 1 .. cardinality(names) LOOP
      PERFORM pg_advisory_xact_lock(hashtextextended('tenants.claim:' || names[i], 0));
    END LOOP;
    -- A claim above it (one of its names) or below it, that isn't this workspace's own verified domain.
    IF EXISTS (SELECT 1 FROM tenants.claimed_domains c
               WHERE (c.domain = ANY (names[1:cardinality(names) - 1])
                      OR reverse(c.domain) LIKE reverse(NEW.domain) || '.%')
                 AND NOT EXISTS (SELECT 1 FROM tenants.domains d
                                 WHERE d.tenant_id = NEW.tenant_id AND d.domain = c.domain
                                   AND d.verified_at IS NOT NULL AND d.id <> NEW.id)) THEN
      RAISE EXCEPTION 'a domain overlapping % is verified by another workspace', NEW.domain
        USING ERRCODE = 'unique_violation', CONSTRAINT = 'claimed_domains_overlap';
    END IF;
    -- The domain itself, claimed by another: a unique violation of claimed_domains_pkey.
    INSERT INTO tenants.claimed_domains (domain) VALUES (NEW.domain);
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

-- Its own workspace's, to read and write; and, to read alone, another's verified domain overlapping the one the
-- transaction has proven (app.proven_domain).
ALTER POLICY tenant_isolation ON tenants.domains
  USING (tenant_id = tenants.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY proven_overlap ON tenants.domains FOR SELECT
  USING (verified_at IS NOT NULL
         AND tenants.domains_overlap(domain, NULLIF(current_setting('app.proven_domain', true), '')));

-- From 00010_workspace_access_tokens.sql.
-- A workspace's own access tokens (docs/engineering/workspaces.md#access-tokens): hbw_ tokens its owners and admins
-- make, acting as the workspace itself rather than as any person, kept as their hash, never the token.
--
-- A token is its workspace's row, listed, read and revoked from its workspace (app.tenant_id) alone. The edge finds
-- one by its hash before anyone knows whose it is, so it's also seen by whoever holds the token: a transaction that
-- sets app.token_hash, the token's SHA-256 in hex, sees the one row with that hash, whatever its workspace, and no
-- other. Knowing a hash means holding the token, so nothing can be listed or guessed that way. With neither set, a
-- query errors, as every tenant-owned table's does.
--
-- Expand only: the code before this one never reads the table.
CREATE TABLE tenants.workspace_access_tokens (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  name text NOT NULL,
  token_hash bytea NOT NULL,
  -- The token's last four characters (credential.Hint): part of its checksum, nothing of its secret.
  token_hint text NOT NULL,
  scopes text[] NOT NULL,
  -- Who made it, for the record alone: the token never acts as them, and outlives their membership.
  created_by uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  last_used_at timestamptz,
  revoked_at timestamptz,
  CONSTRAINT workspace_access_tokens_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT workspace_access_tokens_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id)
    ON DELETE CASCADE,
  CONSTRAINT workspace_access_tokens_token_hash_key UNIQUE (token_hash),
  CONSTRAINT workspace_access_tokens_token_hash_check CHECK (octet_length(token_hash) = 32),
  CONSTRAINT workspace_access_tokens_name_check CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 100),
  CONSTRAINT workspace_access_tokens_scopes_check CHECK (cardinality(scopes) BETWEEN 1 AND 50),
  -- Nobody's account ends a workspace's token, so it ends on its own: at most 366 days after it's made.
  CONSTRAINT workspace_access_tokens_expires_at_check
    CHECK (expires_at > created_at AND expires_at <= created_at + interval '366 days')
);

-- The edge's lookup, by hash, is unique above: the one index here not led by tenant_id, since it's how a token is
-- found before its workspace is known. A workspace's tokens, newest first, are its primary key.

ALTER TABLE tenants.workspace_access_tokens ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.workspace_access_tokens FORCE ROW LEVEL SECURITY;

-- Holding the token (app.token_hash set) sees its row alone; otherwise only the workspace's own, and with no tenant set
-- the query errors. Written only in its workspace's tenant.
CREATE POLICY tenant_isolation ON tenants.workspace_access_tokens
  USING (CASE WHEN coalesce(current_setting('app.token_hash', true), '') <> ''
              THEN token_hash = decode(current_setting('app.token_hash'), 'hex')
              ELSE tenant_id = current_setting('app.tenant_id')::uuid END)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 00011_workspace_access_tokens_without_expiry.sql.
-- A workspace access token may have no expiration (docs/engineering/workspaces.md#access-tokens): one made that way
-- has no expires_at and works until it's revoked. One with an expiration still ends at most 366 days after it's made.
--
-- Expand only: it relaxes a check, so whatever the code before this one writes is still allowed.
ALTER TABLE tenants.workspace_access_tokens ALTER COLUMN expires_at DROP NOT NULL;
ALTER TABLE tenants.workspace_access_tokens DROP CONSTRAINT workspace_access_tokens_expires_at_check;
ALTER TABLE tenants.workspace_access_tokens ADD CONSTRAINT workspace_access_tokens_expires_at_check
  CHECK (expires_at IS NULL OR (expires_at > created_at AND expires_at <= created_at + interval '366 days'));

-- From 00012_sso_connections.sql.
-- Single sign-on by OpenID Connect (docs/engineering/single-sign-on.md#single-sign-on): a workspace's one connection
-- to its identity provider, and its owners' recovery codes for when the provider fails them.
--
--   - The client secret is sealed (internal/secretbox), with the workspace's and the connection's IDs as associated
--     data, so a sealed value moved to another row doesn't open. Never stored in the clear, never answered.
--   - Requiring it is the workspace's (workspaces.sso_required), set only once a test has succeeded, and off with the
--     connection.
--   - Changing a required connection's settings keeps them pending until a test of them succeeds, so a mistyped
--     setting can't lock everyone out: the pending_ columns.
--   - Finding a workspace's single sign-on before anyone is signed in: a transaction naming an address's domain
--     (app.sso_domain) sees the verified domains it's at, or under, and naming a slug (app.sso_slug) sees that one
--     workspace's row. Reading alone, and only the rows named.
--
-- Expand only: new tables, and policies that let through only transactions setting what the code before never set.
CREATE TABLE tenants.sso_connections (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  issuer text NOT NULL,
  client_id text NOT NULL,
  client_secret bytea NOT NULL,
  pending_issuer text,
  pending_client_id text,
  pending_client_secret bytea,
  -- When an owner last signed in through it successfully, with the settings it has: changing them clears it.
  tested_at timestamptz,
  tested_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT sso_connections_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT sso_connections_tenant_id_key UNIQUE (tenant_id),
  CONSTRAINT sso_connections_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id)
    ON DELETE CASCADE,
  CONSTRAINT sso_connections_issuer_check CHECK (issuer ~ '^https://' AND char_length(issuer) <= 2048),
  CONSTRAINT sso_connections_client_id_check CHECK (char_length(client_id) BETWEEN 1 AND 512),
  CONSTRAINT sso_connections_pending_check CHECK (
    (pending_issuer IS NULL) = (pending_client_id IS NULL)
    AND (pending_issuer IS NULL) = (pending_client_secret IS NULL)
    AND (pending_issuer IS NULL OR pending_issuer ~ '^https://')),
  CONSTRAINT sso_connections_tested_check CHECK ((tested_at IS NULL) = (tested_by IS NULL))
);

-- Whether the workspace requires single sign-on of its members: on the workspace's row, so the edge's one question,
-- whether a person is a member (MemberWorkspace), answers it too, at no cost to every other workspace's requests.
ALTER TABLE tenants.workspaces ADD COLUMN sso_required boolean NOT NULL DEFAULT false;

ALTER TABLE tenants.sso_connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.sso_connections FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tenants.sso_connections
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- An owner's recovery codes, as their SHA-256 hashes, each good once.
CREATE TABLE tenants.sso_recovery_codes (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  user_id uuid NOT NULL,
  code_hash bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  used_at timestamptz,
  CONSTRAINT sso_recovery_codes_pkey PRIMARY KEY (tenant_id, user_id, code_hash),
  CONSTRAINT sso_recovery_codes_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id)
    ON DELETE CASCADE,
  CONSTRAINT sso_recovery_codes_code_hash_check CHECK (octet_length(code_hash) = 32)
);

ALTER TABLE tenants.sso_recovery_codes ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.sso_recovery_codes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tenants.sso_recovery_codes
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- The verified domain an address is at, or under, named by the transaction (app.sso_domain): at most one workspace's,
-- since a verified domain's tree is one workspace's.
CREATE POLICY sso_domain ON tenants.domains FOR SELECT
  USING (verified_at IS NOT NULL
         AND (domain = NULLIF(current_setting('app.sso_domain', true), '')
              OR right(NULLIF(current_setting('app.sso_domain', true), ''), char_length(domain) + 1) = '.' || domain));

-- The workspace with the slug the transaction names (app.sso_slug): its own sign-in link, /sso/<slug>.
CREATE POLICY sso_slug ON tenants.workspaces FOR SELECT
  USING (slug = NULLIF(current_setting('app.sso_slug', true), ''));

-- From 00013_workspace_tally.sql.
-- How many workspaces the install has, for single-workspace mode (WORKSPACE_MODE=single,
-- docs/engineering/workspaces.md#single-workspace-mode): there, making a workspace is refused once there's one. No
-- transaction sees every workspace (each is seen from itself, or by its members), so the install keeps its own count:
-- a row for every workspace made (+1) and every one deleted (-1), whose sum is how many there are. Install-wide, as
-- held_slugs is: a number, and when, never whose. Rows are only ever added, so making workspaces at once never waits on
-- a count; single-workspace mode takes a lock of its own before reading it.
--
-- Kept by triggers whatever the mode, so an install that turns single-workspace mode on later counts the workspaces it
-- already has, which the migration counts first. It counts as the owner, past row-level security for that statement
-- alone: the policy is forced again before the transaction ends.
--
-- Expand only: a new table, filled by triggers the code before this one never sees.
CREATE TABLE tenants.workspace_tally (
  id uuid NOT NULL DEFAULT uuidv7(),
  delta integer NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT workspace_tally_pkey PRIMARY KEY (id),
  CONSTRAINT workspace_tally_delta_check CHECK (delta <> 0)
);

-- +goose StatementBegin
CREATE FUNCTION tenants.tally_workspace() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO tenants.workspace_tally (delta) VALUES (CASE TG_OP WHEN 'INSERT' THEN 1 ELSE -1 END);
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER workspaces_tally AFTER INSERT OR DELETE ON tenants.workspaces
  FOR EACH ROW EXECUTE FUNCTION tenants.tally_workspace();

ALTER TABLE tenants.workspaces NO FORCE ROW LEVEL SECURITY;
INSERT INTO tenants.workspace_tally (delta) SELECT count(*) FROM tenants.workspaces HAVING count(*) > 0;
ALTER TABLE tenants.workspaces FORCE ROW LEVEL SECURITY;

-- From 00014_sso_keys_and_joining.sql.
-- Single sign-on without a stored secret, and joining at a verified domain (docs/engineering/single-sign-on.md).
--
--   - A connection proves itself to its provider by a client secret, or by a key of its own (private_key_jwt): an
--     RSA key made for the connection, its private half sealed (internal/secretbox, the workspace's and the
--     connection's IDs and the key's purpose as associated data), its public half kept as it is and published at the
--     connection's JWKS address. With a key, no client secret is kept: client_secret is null.
--   - Its JWKS address is public: a transaction naming the connection (app.sso_connection) sees that one row, to read
--     its public key. tenant_isolation moves to tenants.current_tenant(), as the other tables' have, so a transaction
--     acting as no one in particular (app.user_id) can ask without an error.
--   - A verified domain's owners may let anyone with a verified address at it join the workspace as a member, without
--     an invitation (joining_enabled): off until they turn it on, and only while the domain is verified. A transaction
--     naming a person's verified addresses' domains (app.join_domains) sees the verified domains open to them, and
--     their workspaces, and nothing else.
--
-- Expand only: new columns with defaults or none, checks the code before already meets, and policies that let through
-- only transactions setting what the code before never set.
ALTER TABLE tenants.sso_connections
  ADD COLUMN client_auth text NOT NULL DEFAULT 'client_secret',
  ADD COLUMN pending_client_auth text,
  ADD COLUMN signing_key bytea,
  ADD COLUMN signing_public_key bytea,
  ADD COLUMN signing_key_id text,
  ALTER COLUMN client_secret DROP NOT NULL,
  ADD CONSTRAINT sso_connections_client_auth_check CHECK (client_auth IN ('client_secret', 'private_key_jwt')
    AND (pending_client_auth IS NULL OR pending_client_auth IN ('client_secret', 'private_key_jwt'))),
  ADD CONSTRAINT sso_connections_credential_check CHECK (
    (client_auth = 'client_secret' AND client_secret IS NOT NULL)
    OR (client_auth = 'private_key_jwt' AND client_secret IS NULL AND signing_key IS NOT NULL)),
  ADD CONSTRAINT sso_connections_signing_key_check CHECK (
    (signing_key IS NULL) = (signing_public_key IS NULL) AND (signing_key IS NULL) = (signing_key_id IS NULL));
ALTER TABLE tenants.sso_connections DROP CONSTRAINT sso_connections_pending_check;
ALTER TABLE tenants.sso_connections ADD CONSTRAINT sso_connections_pending_check CHECK (
  (pending_issuer IS NULL) = (pending_client_id IS NULL)
  AND (pending_issuer IS NOT NULL OR (pending_client_secret IS NULL AND pending_client_auth IS NULL))
  AND (pending_issuer IS NULL OR pending_issuer ~ '^https://')
  AND (pending_issuer IS NULL
       OR (coalesce(pending_client_auth, 'client_secret') = 'client_secret' AND pending_client_secret IS NOT NULL)
       OR (pending_client_auth = 'private_key_jwt' AND pending_client_secret IS NULL AND signing_key IS NOT NULL)));

ALTER POLICY tenant_isolation ON tenants.sso_connections
  USING (tenant_id = tenants.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- The connection the transaction names (app.sso_connection): its JWKS address, /sso-connections/{id}/keys.
CREATE POLICY sso_keys ON tenants.sso_connections FOR SELECT
  USING (id = NULLIF(current_setting('app.sso_connection', true), '')::uuid);

ALTER TABLE tenants.domains ADD COLUMN joining_enabled boolean NOT NULL DEFAULT false;

-- Whether a domain is one of the addresses' domains (app.join_domains), or one they're under.
-- +goose StatementBegin
CREATE FUNCTION tenants.joinable(domain text) RETURNS boolean
LANGUAGE sql STABLE AS $$
  SELECT EXISTS (
    SELECT 1 FROM unnest(coalesce(NULLIF(current_setting('app.join_domains', true), '')::text[], '{}')) AS a(at)
    WHERE a.at = domain OR right(a.at, char_length(domain) + 1) = '.' || domain)
$$;
-- +goose StatementEnd

-- The verified domains open to joining that the named addresses are at, and their workspaces: read alone. Every
-- other transaction names none, and the setting's test settles it before a row is read.
CREATE POLICY join_domains ON tenants.domains FOR SELECT
  USING (NULLIF(current_setting('app.join_domains', true), '') IS NOT NULL
         AND joining_enabled AND verified_at IS NOT NULL AND tenants.joinable(domain));
CREATE POLICY join_workspaces ON tenants.workspaces FOR SELECT
  USING (NULLIF(current_setting('app.join_domains', true), '') IS NOT NULL
         AND EXISTS (SELECT 1 FROM tenants.domains d
                     WHERE d.tenant_id = workspaces.id AND d.joining_enabled AND d.verified_at IS NOT NULL
                       AND tenants.joinable(d.domain)));

-- From 00015_max_token_lifetime.sql.
-- A workspace's maximum token lifetime (docs/engineering/workspaces.md#maximum-token-lifetime): how long a token may
-- be made to work and still reach the workspace, its own access tokens and its members' personal access tokens and
-- apps' grants alike. Whole days, 1 to 366; null for none, as every workspace starts. Only its owners set it.
--
-- Expand only: a new nullable column, which the code before this one never reads.
ALTER TABLE tenants.workspaces ADD COLUMN max_token_lifetime interval;
ALTER TABLE tenants.workspaces ADD CONSTRAINT workspaces_max_token_lifetime_check
  CHECK (max_token_lifetime IS NULL OR (
    max_token_lifetime = make_interval(days => extract(day FROM max_token_lifetime)::int)
    AND max_token_lifetime BETWEEN interval '1 day' AND interval '366 days'));

-- From 00016_reseal_sso_secrets.sql.
-- Each workspace with a single sign-on connection has a re-sealing job (tenants.reseal, weekly, in the service's own
-- queue), which seals its client secrets and signing key again under the current ENCRYPTION_KEY key whatever another key sealed, so a
-- key rotated out can be dropped (docs/engineering/secrets.md). Saving a connection schedules it from now on; this
-- schedules it for the connections there already and, until the contract a deploy later drops the trigger, for one
-- the code before this one saves (docs/engineering/open-work.md).
--
-- Finding those workspaces reads every workspace's connection at once, which only the table's owner can, and only
-- while row-level security isn't forced on it: it's lifted for that one statement, within this migration's
-- transaction, and forced again before it commits.
--
-- Expand only: the code before this one never runs these jobs, and leaves them queued.
-- +goose StatementBegin
CREATE FUNCTION tenants.schedule_reseal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO tenants.jobs (kind, key, payload, every, run_at)
  VALUES ('tenants.reseal', NEW.tenant_id::text, jsonb_build_object('workspace_id', NEW.tenant_id),
    interval '7 days', now())
  ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER schedule_reseal AFTER INSERT ON tenants.sso_connections
  FOR EACH ROW EXECUTE FUNCTION tenants.schedule_reseal();

ALTER TABLE tenants.sso_connections NO FORCE ROW LEVEL SECURITY;

INSERT INTO tenants.jobs (kind, key, payload, every, run_at)
SELECT 'tenants.reseal', tenant_id::text, jsonb_build_object('workspace_id', tenant_id), interval '7 days', now()
FROM tenants.sso_connections
ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;

ALTER TABLE tenants.sso_connections FORCE ROW LEVEL SECURITY;

-- From 00017_saml_and_directory_sync.sql.
-- SAML 2.0 beside OpenID Connect as a single sign-on connection's protocol, and directory sync by SCIM 2.0
-- (docs/engineering/single-sign-on.md#saml and #directory-sync).
--
--   - A connection's protocol (oidc or saml). A SAML connection keeps the provider's entity ID in issuer, which is
--     what its assertions name as their Issuer, its single sign-on URL, and the certificates its signatures verify
--     with (PEM): public, so nothing is sealed. It has no client ID or secret: client_id is '' and client_secret empty.
--     Pending settings, on a required connection, carry their protocol too, so switching protocols waits for a test.
--   - The assertions a SAML connection has taken, by the provider's ID for each, until they'd have expired anyway: an
--     assertion is good once.
--   - A workspace's directory sync tokens, kept as their SHA-256 hashes, and the people its identity provider has
--     provisioned (scim_users): each linked to the account at their address, once there is one.
--
-- Expand only: new columns the code before never reads, checks every row the code before wrote still meets, and new
-- tables.
ALTER TABLE tenants.sso_connections
  ADD COLUMN protocol text NOT NULL DEFAULT 'oidc',
  ADD COLUMN saml_sso_url text,
  ADD COLUMN saml_certificates text,
  ADD COLUMN pending_protocol text,
  ADD COLUMN pending_saml_sso_url text,
  ADD COLUMN pending_saml_certificates text;

ALTER TABLE tenants.sso_connections
  DROP CONSTRAINT sso_connections_issuer_check,
  DROP CONSTRAINT sso_connections_client_id_check,
  DROP CONSTRAINT sso_connections_pending_check;

ALTER TABLE tenants.sso_connections
  ADD CONSTRAINT sso_connections_protocol_check CHECK (protocol IN ('oidc', 'saml')),
  ADD CONSTRAINT sso_connections_issuer_check
    CHECK (char_length(issuer) BETWEEN 1 AND 2048 AND (protocol = 'saml' OR issuer ~ '^https://')),
  ADD CONSTRAINT sso_connections_settings_check CHECK (CASE protocol
    WHEN 'oidc' THEN char_length(client_id) BETWEEN 1 AND 512
                     AND saml_sso_url IS NULL AND saml_certificates IS NULL
    ELSE client_id = '' AND client_auth = 'client_secret' AND octet_length(client_secret) = 0
         AND saml_sso_url ~ '^https://' AND char_length(saml_sso_url) <= 2048
         AND char_length(saml_certificates) BETWEEN 1 AND 32768 END),
  ADD CONSTRAINT sso_connections_pending_check CHECK (CASE
    WHEN pending_issuer IS NULL THEN pending_protocol IS NULL AND pending_client_id IS NULL
         AND pending_client_secret IS NULL AND pending_client_auth IS NULL
         AND pending_saml_sso_url IS NULL AND pending_saml_certificates IS NULL
    WHEN coalesce(pending_protocol, 'oidc') = 'oidc' THEN pending_issuer ~ '^https://'
         AND pending_client_id IS NOT NULL AND pending_saml_sso_url IS NULL AND pending_saml_certificates IS NULL
         AND ((coalesce(pending_client_auth, 'client_secret') = 'client_secret' AND pending_client_secret IS NOT NULL)
              OR (pending_client_auth = 'private_key_jwt' AND pending_client_secret IS NULL
                  AND signing_key IS NOT NULL))
    ELSE pending_protocol = 'saml' AND char_length(pending_issuer) <= 2048 AND pending_client_id IS NULL
         AND pending_client_auth IS NULL AND pending_client_secret IS NULL AND pending_saml_sso_url ~ '^https://'
         AND char_length(pending_saml_certificates) BETWEEN 1 AND 32768 END);

-- The SAML assertions taken, each good once: kept until the assertion would have expired, then dropped as others come.
CREATE TABLE tenants.sso_assertions (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  issuer text NOT NULL,
  assertion_id text NOT NULL,
  expires_at timestamptz NOT NULL,
  CONSTRAINT sso_assertions_pkey PRIMARY KEY (tenant_id, issuer, assertion_id),
  CONSTRAINT sso_assertions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id)
    ON DELETE CASCADE,
  CONSTRAINT sso_assertions_assertion_id_check CHECK (char_length(assertion_id) BETWEEN 1 AND 256)
);

CREATE INDEX sso_assertions_expires_at_idx ON tenants.sso_assertions (tenant_id, expires_at);

ALTER TABLE tenants.sso_assertions ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.sso_assertions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tenants.sso_assertions
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A workspace's directory sync tokens: what its identity provider sends as a bearer, found by hash in the workspace the
-- request's path names, so the lookup is the workspace's own, under its policy.
CREATE TABLE tenants.scim_tokens (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  name text NOT NULL,
  token_hash bytea NOT NULL,
  -- The token's last four characters (credential.Hint): part of its checksum, nothing of its secret.
  token_hint text NOT NULL,
  created_by uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_used_at timestamptz,
  CONSTRAINT scim_tokens_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT scim_tokens_token_hash_key UNIQUE (tenant_id, token_hash),
  CONSTRAINT scim_tokens_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id)
    ON DELETE CASCADE,
  CONSTRAINT scim_tokens_token_hash_check CHECK (octet_length(token_hash) = 32),
  CONSTRAINT scim_tokens_name_check CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 100)
);

ALTER TABLE tenants.scim_tokens ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.scim_tokens FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tenants.scim_tokens
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- The people a workspace's identity provider has provisioned, as it sent them: one each per user name and per address,
-- the address always at one of the workspace's verified domains when it was sent. user_id is the account at that
-- address once there is one; active, whether the provider has them in the workspace.
CREATE TABLE tenants.scim_users (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  user_name text NOT NULL,
  external_id text,
  email text NOT NULL,
  given_name text,
  family_name text,
  display_name text,
  active boolean NOT NULL DEFAULT true,
  user_id uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT scim_users_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT scim_users_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id)
    ON DELETE CASCADE,
  CONSTRAINT scim_users_user_name_check CHECK (char_length(user_name) BETWEEN 1 AND 256),
  CONSTRAINT scim_users_email_check CHECK (email = lower(email) AND char_length(email) BETWEEN 3 AND 254),
  CONSTRAINT scim_users_external_id_check CHECK (char_length(external_id) <= 256),
  CONSTRAINT scim_users_names_check
    CHECK (char_length(given_name) <= 256 AND char_length(family_name) <= 256 AND char_length(display_name) <= 256)
);

CREATE UNIQUE INDEX scim_users_user_name_key ON tenants.scim_users (tenant_id, lower(user_name));
CREATE UNIQUE INDEX scim_users_email_key ON tenants.scim_users (tenant_id, email);
CREATE UNIQUE INDEX scim_users_user_id_key ON tenants.scim_users (tenant_id, user_id) WHERE user_id IS NOT NULL;

ALTER TABLE tenants.scim_users ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.scim_users FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tenants.scim_users
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 00018_connection_tests.sql.
-- Every connection can be tested (docs/engineering/architecture.md#every-connection-can-be-tested):
--
--   - A single sign-on connection's last test, passed or failed, as the steps it checked: each step's name, whether it
--     passed, why and what to fix, in our words, never the provider's answer. Settings changing clears it.
--   - The short-lived credentials a directory sync test makes, to call the workspace's own SCIM endpoint as its
--     provider would: kept only as their hashes, for a minute, and only for reading.
--   - Each workspace's recent directory sync requests: when, what (the operation and the resource type), how it ended
--     and by which token. Never a name, an address or an attribute. The newest 50, from the last 30 days.
--
-- Expand only: a new column the code before never reads, and new tables.
ALTER TABLE tenants.sso_connections ADD COLUMN last_test jsonb;

CREATE TABLE tenants.scim_test_credentials (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  token_hash bytea NOT NULL,
  created_by uuid NOT NULL,
  expires_at timestamptz NOT NULL,
  CONSTRAINT scim_test_credentials_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT scim_test_credentials_token_hash_key UNIQUE (tenant_id, token_hash),
  CONSTRAINT scim_test_credentials_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id)
    ON DELETE CASCADE,
  CONSTRAINT scim_test_credentials_token_hash_check CHECK (octet_length(token_hash) = 32)
);

ALTER TABLE tenants.scim_test_credentials ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.scim_test_credentials FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tenants.scim_test_credentials
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A workspace's recent directory sync requests. token_id names the token that made one (no foreign key: a revoked
-- token's requests stay, saying so), null for a test's; test, whether Harbinger's own test made it.
CREATE TABLE tenants.scim_requests (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  received_at timestamptz NOT NULL DEFAULT now(),
  operation text NOT NULL,
  resource_type text NOT NULL,
  status integer NOT NULL,
  duration_ms integer NOT NULL,
  token_id uuid,
  test boolean NOT NULL DEFAULT false,
  CONSTRAINT scim_requests_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT scim_requests_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id)
    ON DELETE CASCADE,
  CONSTRAINT scim_requests_operation_check
    CHECK (operation IN ('create', 'replace', 'patch', 'deactivate', 'delete', 'list', 'get', 'other')),
  CONSTRAINT scim_requests_resource_type_check
    CHECK (resource_type IN ('User', 'Group', 'Schema', 'ResourceType', 'ServiceProviderConfig', 'Other')),
  CONSTRAINT scim_requests_status_check CHECK (status BETWEEN 100 AND 599),
  CONSTRAINT scim_requests_duration_ms_check CHECK (duration_ms >= 0),
  CONSTRAINT scim_requests_by_check CHECK (test = (token_id IS NULL))
);

CREATE INDEX scim_requests_received_at_idx ON tenants.scim_requests (tenant_id, received_at);

ALTER TABLE tenants.scim_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.scim_requests FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tenants.scim_requests
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 00019_legal_holds.sql.
-- Legal holds (docs/engineering/compliance.md#retention-and-legal-hold): a workspace's owners keep what a hold covers
-- past its retention, every kind it names or, naming none, everything the workspace keeps, until they release it. A
-- hold is never deleted, so the workspace keeps its record of what was held, by whom, why and until when; it goes only
-- with the workspace, which can't be deleted while a hold is in force: a trigger refuses it, whoever asks.
--
-- And each workspace's retention job (tenants.retention, in the service's queue): made with the workspace, by a
-- trigger, so every way a workspace is made has one; and for every workspace already made, here. Its first turn is a
-- random time in the next day, and the runner spreads its turns after that (jobs.Next).
--
-- Expand only: a new table, and triggers the code before this one never sees.
CREATE TABLE tenants.legal_holds (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  -- What it's for, as the workspace's owners name it: a matter, a request.
  name text NOT NULL,
  -- Why it's placed, in the owner's words.
  reason text NOT NULL,
  -- The kinds of kept data it holds (internal/retention); none is everything.
  kinds text[] NOT NULL DEFAULT '{}',
  placed_by uuid NOT NULL,
  placed_at timestamptz NOT NULL DEFAULT now(),
  released_by uuid,
  released_at timestamptz,
  CONSTRAINT legal_holds_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT legal_holds_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id) ON DELETE CASCADE,
  CONSTRAINT legal_holds_name_check CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 100),
  CONSTRAINT legal_holds_reason_check CHECK (reason = btrim(reason) AND char_length(reason) BETWEEN 1 AND 1000),
  CONSTRAINT legal_holds_kinds_check CHECK (cardinality(kinds) <= 20
    AND array_to_string(kinds, ',') ~ '^([a-z][a-z_]*[a-z](,[a-z][a-z_]*[a-z])*)?$'),
  CONSTRAINT legal_holds_released_check CHECK ((released_at IS NULL) = (released_by IS NULL)
    AND (released_at IS NULL OR released_at >= placed_at))
);

-- A workspace's holds in force: what retention asks for, before every batch it removes.
CREATE INDEX legal_holds_in_force_idx ON tenants.legal_holds (tenant_id, id) WHERE released_at IS NULL;

ALTER TABLE tenants.legal_holds ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.legal_holds FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON tenants.legal_holds
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A workspace with a hold in force isn't deleted: its owner, an account's deletion or anything else that asks gets
-- this error, by its constraint's name, and the workspace stays.
-- +goose StatementBegin
CREATE FUNCTION tenants.refuse_held_deletion() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM tenants.legal_holds h WHERE h.tenant_id = OLD.id AND h.released_at IS NULL) THEN
    RAISE EXCEPTION 'workspace % has a legal hold in force', OLD.id
      USING ERRCODE = 'restrict_violation', CONSTRAINT = 'workspaces_legal_hold';
  END IF;
  RETURN OLD;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER workspaces_legal_hold BEFORE DELETE ON tenants.workspaces
  FOR EACH ROW EXECUTE FUNCTION tenants.refuse_held_deletion();

-- +goose StatementBegin
CREATE FUNCTION tenants.schedule_retention() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO tenants.jobs (kind, key, payload, every, run_at)
  VALUES ('tenants.retention', NEW.id::text, jsonb_build_object('workspace_id', NEW.id), interval '1 day',
          now() + random() * interval '1 day')
  ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER workspaces_retention AFTER INSERT ON tenants.workspaces
  FOR EACH ROW EXECUTE FUNCTION tenants.schedule_retention();

-- Every workspace already made, read as the owner past row-level security for this statement alone: the policy is
-- forced again before the transaction ends.
ALTER TABLE tenants.workspaces NO FORCE ROW LEVEL SECURITY;
INSERT INTO tenants.jobs (kind, key, payload, every, run_at)
SELECT 'tenants.retention', w.id::text, jsonb_build_object('workspace_id', w.id), interval '1 day',
       now() + random() * interval '1 day'
FROM tenants.workspaces w
ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
ALTER TABLE tenants.workspaces FORCE ROW LEVEL SECURITY;

-- From 00020_team_versions.sql.
-- Teams are offline-ready (docs/engineering/architecture.md#offline-ready-writes). A team's version: 1 as it's made,
-- and one more with each change to it, so a client that worked offline knows whether the team it changed is still the
-- one it read, and an export says which of a team's versions it holds. Existing teams start at 1. Its create digest:
-- the create's fingerprint, so a create retried with its client-made ID is told apart from another naming the same ID;
-- none for a team made before.
ALTER TABLE tenants.teams ADD COLUMN version integer NOT NULL DEFAULT 1,
  ADD COLUMN create_digest bytea,
  ADD CONSTRAINT teams_version_check CHECK (version >= 1);

-- From 20261210190341_workspace_directory.sql.
-- The workspace directory (docs/engineering/operators.md#the-api): what finds a workspace for the operators' search,
-- and nothing more: its ID, slug and name, when it was made, and its verified domains. Global, as claimed_domains is,
-- since a workspace is seen only from itself or by its members, and the search reads across them: no other row of a
-- workspace's is read that way. Its rows follow workspaces' and domains' alone, by the triggers below, in the
-- transaction that makes, renames, re-addresses or deletes a workspace, or verifies or removes a domain, so no path can
-- change one and leave the directory behind.
--
-- The backfill reads as the owner, past row-level security for those statements alone: the policies are forced again
-- before the transaction ends.
--
-- Expand only: a new table, filled by triggers the code before this one never sees.
CREATE TABLE tenants.workspace_directory (
  id uuid NOT NULL,
  slug text NOT NULL,
  name text NOT NULL,
  created_at timestamptz NOT NULL,
  -- Its verified domains, by name.
  domains text[] NOT NULL DEFAULT '{}',
  CONSTRAINT workspace_directory_pkey PRIMARY KEY (id)
);

CREATE INDEX workspace_directory_slug_idx ON tenants.workspace_directory (slug);
CREATE INDEX workspace_directory_name_idx ON tenants.workspace_directory (lower(name) text_pattern_ops);
CREATE INDEX workspace_directory_domains_idx ON tenants.workspace_directory USING gin (domains);

-- +goose StatementBegin
CREATE FUNCTION tenants.list_workspace() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    DELETE FROM tenants.workspace_directory WHERE id = OLD.id;
  ELSE
    INSERT INTO tenants.workspace_directory (id, slug, name, created_at)
    VALUES (NEW.id, NEW.slug, NEW.name, NEW.created_at)
    ON CONFLICT (id) DO UPDATE SET slug = excluded.slug, name = excluded.name;
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER workspaces_directory AFTER INSERT OR UPDATE OF slug, name OR DELETE ON tenants.workspaces
  FOR EACH ROW EXECUTE FUNCTION tenants.list_workspace();

-- A workspace's verified domains, read again whenever one changes: from the workspace's own transaction, which sees
-- its domains.
-- +goose StatementBegin
CREATE FUNCTION tenants.list_workspace_domains() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  workspace uuid := CASE TG_OP WHEN 'DELETE' THEN OLD.tenant_id ELSE NEW.tenant_id END;
BEGIN
  UPDATE tenants.workspace_directory
  SET domains = coalesce((SELECT array_agg(d.domain ORDER BY d.domain) FROM tenants.domains d
                          WHERE d.tenant_id = workspace AND d.verified_at IS NOT NULL), '{}')
  WHERE id = workspace;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER domains_directory AFTER INSERT OR UPDATE OF domain, verified_at OR DELETE ON tenants.domains
  FOR EACH ROW EXECUTE FUNCTION tenants.list_workspace_domains();

ALTER TABLE tenants.workspaces NO FORCE ROW LEVEL SECURITY;
ALTER TABLE tenants.domains NO FORCE ROW LEVEL SECURITY;
INSERT INTO tenants.workspace_directory (id, slug, name, created_at, domains)
SELECT w.id, w.slug, w.name, w.created_at,
       coalesce((SELECT array_agg(d.domain ORDER BY d.domain) FROM tenants.domains d
                 WHERE d.tenant_id = w.id AND d.verified_at IS NOT NULL), '{}')
FROM tenants.workspaces w;
ALTER TABLE tenants.domains FORCE ROW LEVEL SECURITY;
ALTER TABLE tenants.workspaces FORCE ROW LEVEL SECURITY;

-- From 20261210190342_complimentary_grants.sql.
-- Complimentary grants (docs/engineering/operators.md#complimentary-capacity): capacity an install's operators give a
-- workspace without payment, each with a reason, who granted it (null for the command line), when it starts and when it
-- lapses (null: never), and when it ended, by an operator or by lapsing. A workspace has at most one standing grant:
-- making one ends the one before. The record of every grant is kept; nothing is deleted but with the workspace.
--
-- The workspace keeps its standing grant's kind (complimentary, as before) and now its end (complimentary_ends_at), so
-- what it's entitled to is read with the workspace, and a grant lapses at its end by the clock, whether or not the
-- lapse job has run yet. The job then ends the grant and moves the plan.
--
-- The backfill reads as the owner, past row-level security for those statements alone: the policies are forced again
-- before the transaction ends. Each workspace with a grant gets its row, with no end.
--
-- Expand only: a new table, and a nullable column the code before this one never reads; it reads complimentary as
-- before, which this keeps.
CREATE TABLE tenants.complimentary_grants (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  kind text NOT NULL,
  -- The operator's words for why: shown to operators, never to the workspace.
  reason text NOT NULL,
  -- The operator who granted it, or null when the command line did.
  granted_by uuid,
  starts_at timestamptz NOT NULL DEFAULT now(),
  -- When it lapses on its own; null for never.
  ends_at timestamptz,
  -- When it stopped standing: ended by an operator, replaced, or lapsed. Null while it stands.
  ended_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT complimentary_grants_pkey PRIMARY KEY (id),
  CONSTRAINT complimentary_grants_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id)
    ON DELETE CASCADE,
  CONSTRAINT complimentary_grants_kind_check CHECK (kind IN ('pay_as_you_go', 'unlimited')),
  CONSTRAINT complimentary_grants_reason_check CHECK (char_length(btrim(reason)) BETWEEN 1 AND 500),
  CONSTRAINT complimentary_grants_ends_at_check CHECK (ends_at IS NULL OR ends_at > starts_at)
);

-- A workspace's grants, newest first; at most one not ended.
CREATE INDEX complimentary_grants_tenant_id_id_idx ON tenants.complimentary_grants (tenant_id, id);
CREATE UNIQUE INDEX complimentary_grants_tenant_id_open_key ON tenants.complimentary_grants (tenant_id)
  WHERE ended_at IS NULL;

ALTER TABLE tenants.complimentary_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.complimentary_grants FORCE ROW LEVEL SECURITY;

-- Seen and written only from its workspace.
CREATE POLICY tenant_isolation ON tenants.complimentary_grants
  USING (tenant_id = tenants.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE tenants.workspaces ADD COLUMN complimentary_ends_at timestamptz;

ALTER TABLE tenants.workspaces NO FORCE ROW LEVEL SECURITY;
ALTER TABLE tenants.complimentary_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO tenants.complimentary_grants (tenant_id, kind, reason)
SELECT id, complimentary, 'Granted before grants kept a reason' FROM tenants.workspaces WHERE complimentary IS NOT NULL;
ALTER TABLE tenants.complimentary_grants FORCE ROW LEVEL SECURITY;
ALTER TABLE tenants.workspaces FORCE ROW LEVEL SECURITY;

-- From 20261210190415_workspace_purges.sql.
-- Each service's purge of a deleted workspace (internal/purge): a row for every service that holds workspaces' data,
-- made with the deletion, confirmed by the service once it's emptied the workspace out of its schema. The workspace is
-- gone, so it belongs to none: the platform's record that it's gone everywhere.
CREATE TABLE tenants.workspace_purges (
  workspace_id uuid NOT NULL,
  service      text NOT NULL,
  deleted_at   timestamptz NOT NULL DEFAULT now(),
  purged_at    timestamptz,
  CONSTRAINT workspace_purges_pkey PRIMARY KEY (workspace_id, service)
);

-- The deletions some service hasn't confirmed, oldest first.
CREATE INDEX workspace_purges_deleted_at_idx ON tenants.workspace_purges (deleted_at) WHERE purged_at IS NULL;

-- From 20261210190610_sample_data.sql.
-- A workspace can hold sample data: a seeded workspace filled with made-up records for trying the product
-- (internal/seed's Demo), which the app labels, so nobody mistakes it for a real business. Only seeding sets it.
--
-- Expand only: a new column with a default, which the code before never reads.
ALTER TABLE tenants.workspaces ADD COLUMN sample_data boolean NOT NULL DEFAULT false;
