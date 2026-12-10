-- The apps service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 00001_registry.sql.
-- The registry: apps, their versions, and their OAuth clients with the redirect URIs each may use
-- (docs/engineering/apps.md#the-data-model). None is tenant-owned: an app is the same app in every workspace, and who
-- may use it is decided by grants and installations, which are.
CREATE TABLE apps.apps (
  id uuid NOT NULL DEFAULT uuidv7(),
  -- Its handle: the manifest's slug, and the prefix of the tools it adds (<slug>.<tool>).
  slug text NOT NULL,
  name text NOT NULL,
  -- Who owns it: the platform (our own clients), or a person or a workspace (phase 2's developer surface).
  owner_kind text NOT NULL,
  owner_id uuid,
  -- How it entered the registry: seeded by us, from a client's metadata document, or registered by its team.
  source text NOT NULL,
  -- Whether we've vetted who's behind it. Consent says so when we haven't, and skips nothing for it.
  verified boolean NOT NULL DEFAULT false,
  -- A suspended app's tokens stop working at once.
  status text NOT NULL DEFAULT 'active',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT apps_pkey PRIMARY KEY (id),
  CONSTRAINT apps_slug_key UNIQUE (slug),
  CONSTRAINT apps_slug_check CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$' AND slug NOT LIKE '%--%'),
  CONSTRAINT apps_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 100),
  CONSTRAINT apps_owner_check CHECK (owner_kind IN ('platform', 'user', 'workspace')
                                     AND (owner_kind = 'platform') = (owner_id IS NULL)),
  CONSTRAINT apps_source_check CHECK (source IN ('first_party', 'metadata_document', 'registered')),
  CONSTRAINT apps_status_check CHECK (status IN ('active', 'suspended'))
);

-- A version is one manifest (services/apps/internal/manifest). manifest_version and manifest_sha256 are the
-- manifest's own, set from it as it's written: its SHA-256 is of its canonical JSON (jsonb's text), so the same
-- manifest always has the same hash, however it was spelled.
CREATE TABLE apps.app_versions (
  id uuid NOT NULL DEFAULT uuidv7(),
  app_id uuid NOT NULL,
  version text NOT NULL,
  manifest jsonb NOT NULL,
  manifest_version integer NOT NULL,
  manifest_sha256 bytea NOT NULL,
  state text NOT NULL DEFAULT 'draft',
  created_at timestamptz NOT NULL DEFAULT now(),
  published_at timestamptz,
  CONSTRAINT app_versions_pkey PRIMARY KEY (id),
  CONSTRAINT app_versions_app_id_fkey FOREIGN KEY (app_id) REFERENCES apps.apps (id),
  CONSTRAINT app_versions_app_id_version_key UNIQUE (app_id, version),
  CONSTRAINT app_versions_version_check CHECK (version = manifest ->> 'version'),
  CONSTRAINT app_versions_manifest_sha256_check CHECK (octet_length(manifest_sha256) = 32),
  CONSTRAINT app_versions_state_check CHECK (state IN ('draft', 'published', 'retired')
                                             AND (state = 'draft') = (published_at IS NULL))
);

-- Once published, a version is what someone accepted: grants and installations record it. So nothing about it
-- changes but its retirement, and it's never deleted. A draft may change, or go, freely.
-- +goose StatementBegin
CREATE FUNCTION apps.app_versions_guard() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP <> 'INSERT' AND OLD.state <> 'draft' THEN
    IF TG_OP = 'DELETE' THEN
      RAISE EXCEPTION 'app version % is %: it''s never deleted', OLD.id, OLD.state
        USING ERRCODE = 'object_not_in_prerequisite_state';
    END IF;
    IF to_jsonb(NEW) - 'state' IS DISTINCT FROM to_jsonb(OLD) - 'state'
       OR NOT (NEW.state = 'retired' OR (OLD.state = 'published' AND NEW.state = 'published')) THEN
      RAISE EXCEPTION 'app version % is %: only its retirement can change', OLD.id, OLD.state
        USING ERRCODE = 'object_not_in_prerequisite_state';
    END IF;
    RETURN NEW;
  END IF;
  IF TG_OP = 'DELETE' THEN
    RETURN OLD;
  END IF;
  NEW.manifest_version := (NEW.manifest ->> 'manifest_version')::integer;
  NEW.manifest_sha256 := sha256(convert_to(NEW.manifest::text, 'UTF8'));
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER app_versions_guard BEFORE INSERT OR UPDATE OR DELETE ON apps.app_versions
  FOR EACH ROW EXECUTE FUNCTION apps.app_versions_guard();

-- An OAuth client of an app. client_id is what the client sends: one we generated or seeded, or, for a client known
-- from its metadata document, that document's URL, with when it was fetched and until when it's fresh.
CREATE TABLE apps.clients (
  id uuid NOT NULL DEFAULT uuidv7(),
  app_id uuid NOT NULL,
  client_id text NOT NULL,
  client_type text NOT NULL,
  token_endpoint_auth_method text NOT NULL,
  metadata_fetched_at timestamptz,
  metadata_expires_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT clients_pkey PRIMARY KEY (id),
  CONSTRAINT clients_app_id_fkey FOREIGN KEY (app_id) REFERENCES apps.apps (id),
  CONSTRAINT clients_client_id_key UNIQUE (client_id),
  CONSTRAINT clients_client_id_check CHECK (char_length(client_id) BETWEEN 1 AND 2048),
  -- A public client proves nothing at the token endpoint; a confidential one always does, never by a shared secret
  -- in the body.
  CONSTRAINT clients_auth_check CHECK (client_type IN ('public', 'confidential')
    AND token_endpoint_auth_method IN ('none', 'private_key_jwt', 'client_secret_basic')
    AND (client_type = 'public') = (token_endpoint_auth_method = 'none'))
);

CREATE INDEX clients_app_id_idx ON apps.clients (app_id);

-- A registered client's redirect URIs, matched exactly as strings, but for a loopback URI's port, which may be any
-- (OAuth 2.1 §2.3.1): an agent's local callback server takes whatever port is free. https, or http on loopback; no
-- wildcard, no fragment.
CREATE TABLE apps.redirect_uris (
  client_id uuid NOT NULL,
  uri text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT redirect_uris_pkey PRIMARY KEY (client_id, uri),
  CONSTRAINT redirect_uris_client_id_fkey FOREIGN KEY (client_id) REFERENCES apps.clients (id) ON DELETE CASCADE,
  CONSTRAINT redirect_uris_uri_check CHECK (
    char_length(uri) <= 2048 AND uri !~ '[*#[:space:]]' AND (uri ~ '^https://[^/?]+'
      OR uri ~ '^http://(127\.0\.0\.1|\[::1\]|localhost)(:[0-9]+)?(/|$)'))
);

-- From 00002_local_client.sql.
-- Our first pre-registered client (docs/engineering/apps.md#client-registration): for a tool on a person's own
-- computer, an AI agent or a script, that doesn't publish a Client ID Metadata Document. It's configured with the
-- client ID harbinger-local, and its local callback server takes any port on loopback. A client that publishes a
-- document uses that instead.
--
-- It's public: anything on the device can say it's this client, so it isn't verified, consent warns that its
-- redirects are loopback alone, and nothing is ever skipped for it. Its manifest names no scopes, so it may ask for
-- any an OAuth access token may hold. Its IDs are fixed, the same in every environment.
INSERT INTO apps.apps (id, slug, name, owner_kind, source, verified)
VALUES ('019b0a4e-0000-7000-8000-00000000a001', 'harbinger-local', 'Harbinger local client', 'platform',
        'first_party', false);

INSERT INTO apps.app_versions (id, app_id, version, manifest, state, published_at)
VALUES ('019b0a4e-0000-7000-8000-00000000a002', '019b0a4e-0000-7000-8000-00000000a001', '1',
        '{"manifest_version": 1, "slug": "harbinger-local", "name": "Harbinger local client", "version": "1",
          "description": "For a tool on your own computer, such as an AI agent or a script.",
          "oauth": {"redirect_uris": ["http://127.0.0.1/callback", "http://localhost/callback",
                                      "http://[::1]/callback"],
                    "token_endpoint_auth_method": "none"}}',
        'published', now());

INSERT INTO apps.clients (id, app_id, client_id, client_type, token_endpoint_auth_method)
VALUES ('019b0a4e-0000-7000-8000-00000000a003', '019b0a4e-0000-7000-8000-00000000a001', 'harbinger-local',
        'public', 'none');

INSERT INTO apps.redirect_uris (client_id, uri)
VALUES ('019b0a4e-0000-7000-8000-00000000a003', 'http://127.0.0.1/callback'),
       ('019b0a4e-0000-7000-8000-00000000a003', 'http://localhost/callback'),
       ('019b0a4e-0000-7000-8000-00000000a003', 'http://[::1]/callback');

-- From 00003_authorizations.sql.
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

-- From 00004_current_version.sql.
-- The version a new grant accepts: an app's current one. A metadata-document client's moves with its document, back
-- to an earlier version too, which "the newest published" couldn't say, since a published version never changes.
--
-- Expand only: nothing reads it before this change's code.
ALTER TABLE apps.apps ADD COLUMN current_version_id uuid;
ALTER TABLE apps.apps ADD CONSTRAINT apps_current_version_id_fkey
  FOREIGN KEY (current_version_id) REFERENCES apps.app_versions (id);

UPDATE apps.apps SET current_version_id = '019b0a4e-0000-7000-8000-00000000a002'
WHERE id = '019b0a4e-0000-7000-8000-00000000a001';

-- From 00005_authorization_requests.sql.
-- Consent in flight (docs/engineering/apps.md#the-flow):
--
--   authorization_requests  an authorization request checked and kept while its person decides, for 10 minutes: by
--                           user, read and taken only as them.
--   authorization_codes     a code a decision minted, kept as its hash, bound to its client, redirect URI, PKCE
--                           challenge, scopes and resource, for 60 seconds and one exchange. Not by user: the token
--                           endpoint finds it by its hash, before it knows who it's for.
--
-- A resource is named by what it is (api, the REST API; mcp, the MCP server), never its URL, which the public URL
-- decides.
CREATE TABLE apps.authorization_requests (
  id uuid NOT NULL DEFAULT uuidv7(),
  user_id uuid NOT NULL DEFAULT current_setting('app.user_id')::uuid,
  client_id uuid NOT NULL,
  app_version_id uuid NOT NULL,
  redirect_uri text NOT NULL,
  scopes text[] NOT NULL,
  resource text NOT NULL,
  state text,
  code_challenge text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL DEFAULT now() + interval '10 minutes',
  CONSTRAINT authorization_requests_pkey PRIMARY KEY (id),
  CONSTRAINT authorization_requests_client_id_fkey FOREIGN KEY (client_id) REFERENCES apps.clients (id),
  CONSTRAINT authorization_requests_app_version_id_fkey FOREIGN KEY (app_version_id)
    REFERENCES apps.app_versions (id),
  CONSTRAINT authorization_requests_resource_check CHECK (resource IN ('api', 'mcp')),
  CONSTRAINT authorization_requests_state_check CHECK (char_length(state) <= 1024),
  -- S256's challenge: base64url of a SHA-256, 43 characters.
  CONSTRAINT authorization_requests_code_challenge_check CHECK (code_challenge ~ '^[A-Za-z0-9_-]{43}$')
);

CREATE INDEX authorization_requests_user_id_idx ON apps.authorization_requests (user_id, expires_at);

ALTER TABLE apps.authorization_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE apps.authorization_requests FORCE ROW LEVEL SECURITY;

CREATE POLICY user_isolation ON apps.authorization_requests
  USING (user_id = current_setting('app.user_id')::uuid)
  WITH CHECK (user_id = current_setting('app.user_id')::uuid);

CREATE TABLE apps.authorization_codes (
  id uuid NOT NULL DEFAULT uuidv7(),
  code_hash bytea NOT NULL,
  authorization_id uuid NOT NULL,
  user_id uuid NOT NULL,
  client_id uuid NOT NULL,
  redirect_uri text NOT NULL,
  code_challenge text NOT NULL,
  scopes text[] NOT NULL,
  resource text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL DEFAULT now() + interval '60 seconds',
  used_at timestamptz,
  CONSTRAINT authorization_codes_pkey PRIMARY KEY (id),
  CONSTRAINT authorization_codes_code_hash_key UNIQUE (code_hash),
  CONSTRAINT authorization_codes_code_hash_check CHECK (octet_length(code_hash) = 32),
  CONSTRAINT authorization_codes_authorization_fkey FOREIGN KEY (authorization_id, user_id, client_id)
    REFERENCES apps.authorizations (id, user_id, client_id),
  CONSTRAINT authorization_codes_resource_check CHECK (resource IN ('api', 'mcp'))
);

CREATE INDEX authorization_codes_expires_at_idx ON apps.authorization_codes (expires_at);

-- From 00006_tokens.sql.
-- The tokens a code is exchanged for (docs/engineering/apps.md#tokens):
--
--   token_families  one code exchange's line of tokens, under a grant: every access and refresh token from it, and
--                   from each refresh after. Revoking it, as reusing a retired refresh token or replaying its code
--                   does, ends them all, and leaves the grant's other families alone.
--   access_tokens   an hba_ token, kept as its hash, with the scopes it was issued with, for an hour.
--   refresh_tokens  an hbr_ token, kept as its hash, until it's used (each use retires it for a new one) or 30 days
--                   pass unused.
--
-- None is by user: each is found by its hash, before anyone knows whose it is. The grant they're under is read as its
-- person (database.AsUser) once they do.
CREATE TABLE apps.token_families (
  id uuid NOT NULL DEFAULT uuidv7(),
  authorization_id uuid NOT NULL,
  user_id uuid NOT NULL,
  client_id uuid NOT NULL,
  resource text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  revoked_at timestamptz,
  CONSTRAINT token_families_pkey PRIMARY KEY (id),
  CONSTRAINT token_families_authorization_fkey FOREIGN KEY (authorization_id, user_id, client_id)
    REFERENCES apps.authorizations (id, user_id, client_id),
  CONSTRAINT token_families_resource_check CHECK (resource IN ('api', 'mcp'))
);

CREATE INDEX token_families_authorization_id_idx ON apps.token_families (authorization_id);

CREATE TABLE apps.access_tokens (
  id uuid NOT NULL DEFAULT uuidv7(),
  token_hash bytea NOT NULL,
  family_id uuid NOT NULL,
  scopes text[] NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL DEFAULT now() + interval '1 hour',
  CONSTRAINT access_tokens_pkey PRIMARY KEY (id),
  CONSTRAINT access_tokens_token_hash_key UNIQUE (token_hash),
  CONSTRAINT access_tokens_token_hash_check CHECK (octet_length(token_hash) = 32),
  CONSTRAINT access_tokens_family_id_fkey FOREIGN KEY (family_id) REFERENCES apps.token_families (id)
);

CREATE INDEX access_tokens_family_id_idx ON apps.access_tokens (family_id);

CREATE TABLE apps.refresh_tokens (
  id uuid NOT NULL DEFAULT uuidv7(),
  token_hash bytea NOT NULL,
  family_id uuid NOT NULL,
  scopes text[] NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  -- Every use retires it for a new one, so unused for 30 days is 30 days from its making.
  expires_at timestamptz NOT NULL DEFAULT now() + interval '30 days',
  used_at timestamptz,
  CONSTRAINT refresh_tokens_pkey PRIMARY KEY (id),
  CONSTRAINT refresh_tokens_token_hash_key UNIQUE (token_hash),
  CONSTRAINT refresh_tokens_token_hash_check CHECK (octet_length(token_hash) = 32),
  CONSTRAINT refresh_tokens_family_id_fkey FOREIGN KEY (family_id) REFERENCES apps.token_families (id)
);

CREATE INDEX refresh_tokens_family_id_idx ON apps.refresh_tokens (family_id);

-- The family a code's exchange began, so a second exchange revokes it (OAuth 2.1 §4.1.3).
ALTER TABLE apps.authorization_codes ADD COLUMN family_id uuid
  CONSTRAINT authorization_codes_family_id_fkey REFERENCES apps.token_families (id);

-- From 00007_metadata_attempts.sql.
-- When a metadata-document client's refresh last failed for a reason that says nothing about the client: its host
-- refused us or didn't answer. Its last good document stands in meanwhile, for a while (apps.md#fetching-a-document),
-- and its host is asked again no sooner than a minute later.
--
-- Expand only: nothing reads it before this change's code.
ALTER TABLE apps.clients ADD COLUMN metadata_attempted_at timestamptz;

-- From 00008_imported_documents.sql.
-- Whether a metadata-document client's record is a copy an operator imported (harbinger import-client-document),
-- not one we fetched: for a client whose host refuses our servers even on first contact. It stands in only while a
-- live fetch is refused or fails, with no time limit, and a live fetch that succeeds replaces it
-- (apps.md#importing-a-document).
--
-- Expand only: nothing reads it before this change's code, and its default is what every record so far is.
ALTER TABLE apps.clients ADD COLUMN metadata_imported boolean NOT NULL DEFAULT false;

-- From 00009_authorized_apps.sql.
-- A workspace's view of the grants reaching it (docs/engineering/apps.md#settings-and-admin-surfaces): its owners and
-- admins read the grants of its members that reach it, in its tenant (database.InTenant), and never another's.
--
--   selected  a grant reaches the workspace through its row in authorization_workspaces, which the workspace already
--             sees: the grant itself is now readable from there too.
--   all       a grant to every workspace has no rows: it reaches whichever its person is in. So the workspace reads the
--             all grants of its members, named for the transaction by app.member_ids, which the apps service sets
--             from tenants' answer (its client's roster), the same answer the edge trusts for a membership.
--
-- Reading a grant as a workspace needs no person set, so user_isolation's USING compares with apps.current_person(),
-- which is NULL in a tenant and errors when neither is set, as apps.current_tenant() does. Writing still needs the
-- person: WITH CHECK is unchanged.
--
-- Expand only: the code before this change reads grants as their person alone, which works the same.
-- +goose StatementBegin
CREATE FUNCTION apps.current_person() RETURNS uuid
LANGUAGE plpgsql STABLE AS $$
BEGIN
  IF coalesce(current_setting('app.user_id', true), '') <> '' THEN
    RETURN current_setting('app.user_id')::uuid;
  END IF;
  IF coalesce(current_setting('app.tenant_id', true), '') <> '' THEN
    RETURN NULL;
  END IF;
  RAISE EXCEPTION 'no tenant or user set: query in database.InTenant or database.AsUser'
    USING ERRCODE = 'insufficient_privilege';
END
$$;
-- +goose StatementEnd

-- The transaction's workspace's members, as tenants named them: none outside a tenant, or when none were named.
CREATE FUNCTION apps.current_members() RETURNS uuid[]
LANGUAGE sql STABLE AS $$
  SELECT CASE WHEN apps.current_tenant() IS NULL THEN '{}'::uuid[]
              ELSE coalesce(NULLIF(current_setting('app.member_ids', true), '')::uuid[], '{}'::uuid[]) END
$$;

ALTER POLICY user_isolation ON apps.authorizations USING (user_id = apps.current_person());

-- Read, never written, from a workspace: a live grant reaching it, by its row or, to every workspace, by its person
-- being a member.
CREATE POLICY workspace_view ON apps.authorizations FOR SELECT
  USING (revoked_at IS NULL AND apps.current_tenant() IS NOT NULL AND (
    EXISTS (SELECT 1 FROM apps.authorization_workspaces w
            WHERE w.authorization_id = authorizations.id AND w.tenant_id = apps.current_tenant())
    OR (workspace_mode = 'all' AND user_id = ANY (apps.current_members()))));

-- From 00010_registered_apps.sql.
-- Apps registered by their team (docs/engineering/apps.md#the-registry): a workspace owns one, never a person, says
-- where it may be installed, and changes it as a draft version, which publishing makes its current one. Its OAuth
-- client is confidential, and proves itself with a client secret (hbk_), two live at a time so one can rotate.
--
-- Expand only: the code before this one never writes a registered app, a deleted one or a secret.
ALTER TABLE apps.apps
  -- Where it may be installed: only on the workspace that owns it, or on any workspace.
  ADD COLUMN visibility text NOT NULL DEFAULT 'private',
  -- The person who registered it, as its security log entry names them.
  ADD COLUMN created_by uuid,
  ADD COLUMN deleted_at timestamptz,
  ADD CONSTRAINT apps_visibility_check CHECK (visibility IN ('private', 'public')),
  -- An app its team registers is a workspace's: it outlives whoever made it.
  ADD CONSTRAINT apps_registered_owner_check CHECK (source <> 'registered' OR owner_kind = 'workspace');

-- A deleted app keeps its row, and its slug, for good: its published versions are what grants and installations
-- accepted, and a slug freed would let someone else take the name people trusted.
ALTER TABLE apps.apps DROP CONSTRAINT apps_status_check;
ALTER TABLE apps.apps ADD CONSTRAINT apps_status_check CHECK (status IN ('active', 'suspended', 'deleted')
  AND (status = 'deleted') = (deleted_at IS NOT NULL));

-- An owner's apps, the newest first.
CREATE INDEX apps_owner_idx ON apps.apps (owner_kind, owner_id, id DESC) WHERE status <> 'deleted';

-- At most one draft an app: what its owner is changing, until they publish it.
CREATE UNIQUE INDEX app_versions_draft_key ON apps.app_versions (app_id) WHERE state = 'draft';

-- What an installation's version is held to: one of its app's.
ALTER TABLE apps.app_versions ADD CONSTRAINT app_versions_id_app_id_key UNIQUE (id, app_id);

-- A confidential client's secrets, kept as their SHA-256, with the last four characters as a hint. Never more than
-- two live (checked as one is made, the client's row locked): the one in use, and the one replacing it.
CREATE TABLE apps.client_secrets (
  id uuid NOT NULL DEFAULT uuidv7(),
  client_id uuid NOT NULL,
  secret_hash bytea NOT NULL,
  secret_hint text NOT NULL,
  created_by uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_used_at timestamptz,
  revoked_at timestamptz,
  CONSTRAINT client_secrets_pkey PRIMARY KEY (id),
  CONSTRAINT client_secrets_client_id_fkey FOREIGN KEY (client_id) REFERENCES apps.clients (id),
  CONSTRAINT client_secrets_secret_hash_key UNIQUE (secret_hash),
  CONSTRAINT client_secrets_secret_hash_check CHECK (octet_length(secret_hash) = 32)
);

CREATE INDEX client_secrets_client_id_idx ON apps.client_secrets (client_id, id DESC);

-- From 00011_installations.sql.
-- Installations (docs/engineering/apps.md#installable-apps): an app on a workspace, acting as itself, within the
-- installation scopes of the version an owner or admin accepted; and the requests waiting for one: a member asking
-- for an app to be installed, or a newer version asking for more than its installation accepted.
--
-- Both are a workspace's, isolated by row-level security as every tenant-owned table is. They're also seen by the app
-- they're of, acting as itself (app.app_id, set as a version is published, and later by the app's own credential), so
-- a new version reaches every installation it changes: never another app's, and never written outside its tenant.
-- The app a transaction acts as, or NULL: set with set_config('app.app_id', ..., true), never by a caller.
-- +goose StatementBegin
CREATE FUNCTION apps.acting_app() RETURNS uuid
LANGUAGE sql STABLE AS $$ SELECT NULLIF(current_setting('app.app_id', true), '')::uuid $$;
-- +goose StatementEnd

CREATE TABLE apps.installations (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  app_id uuid NOT NULL,
  -- The version accepted, and what it asked of the workspace then: its installation scopes and events.
  app_version_id uuid NOT NULL,
  scopes text[] NOT NULL,
  events text[] NOT NULL DEFAULT '{}',
  status text NOT NULL DEFAULT 'active',
  installed_by uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  suspended_at timestamptz,
  CONSTRAINT installations_pkey PRIMARY KEY (tenant_id, id),
  -- An app is installed on a workspace once.
  CONSTRAINT installations_tenant_id_app_id_key UNIQUE (tenant_id, app_id),
  CONSTRAINT installations_app_id_fkey FOREIGN KEY (app_id) REFERENCES apps.apps (id),
  CONSTRAINT installations_app_version_fkey FOREIGN KEY (app_version_id, app_id)
    REFERENCES apps.app_versions (id, app_id),
  CONSTRAINT installations_status_check CHECK (status IN ('active', 'suspended')
                                               AND (status = 'suspended') = (suspended_at IS NOT NULL))
);

CREATE INDEX installations_app_id_idx ON apps.installations (app_id, tenant_id);

ALTER TABLE apps.installations ENABLE ROW LEVEL SECURITY;
ALTER TABLE apps.installations FORCE ROW LEVEL SECURITY;

-- Seen in its tenant, or by its app acting as itself; written only in its tenant. With neither set, a query errors.
CREATE POLICY tenant_isolation ON apps.installations
  USING (CASE WHEN apps.acting_app() IS NOT NULL THEN app_id = apps.acting_app()
              ELSE tenant_id = current_setting('app.tenant_id')::uuid END)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TABLE apps.installation_requests (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  -- install: a member asks for the app; upgrade: a newer version of an installed one asks for more.
  kind text NOT NULL,
  app_id uuid NOT NULL,
  -- The version to accept: the app's current one when a member asked, the newer one for an upgrade.
  app_version_id uuid NOT NULL,
  installation_id uuid,
  -- The member who asked; NULL for an upgrade, which the app asks.
  requested_by uuid,
  status text NOT NULL DEFAULT 'pending',
  decided_by uuid,
  decided_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT installation_requests_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT installation_requests_app_version_fkey FOREIGN KEY (app_version_id, app_id)
    REFERENCES apps.app_versions (id, app_id),
  CONSTRAINT installation_requests_installation_fkey FOREIGN KEY (tenant_id, installation_id)
    REFERENCES apps.installations (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT installation_requests_kind_check CHECK (kind IN ('install', 'upgrade')
    AND (kind = 'upgrade') = (installation_id IS NOT NULL)
    AND (kind = 'install') = (requested_by IS NOT NULL)),
  CONSTRAINT installation_requests_status_check CHECK (status IN ('pending', 'approved', 'declined')
    AND (status = 'pending') = (decided_at IS NULL))
);

-- One pending request an app, of each kind: a member asking again finds theirs, and a newer version replaces an older
-- one's.
CREATE UNIQUE INDEX installation_requests_install_key ON apps.installation_requests (tenant_id, app_id)
  WHERE status = 'pending' AND kind = 'install';
CREATE UNIQUE INDEX installation_requests_upgrade_key ON apps.installation_requests (tenant_id, installation_id)
  WHERE status = 'pending' AND kind = 'upgrade';
CREATE INDEX installation_requests_tenant_id_id_idx ON apps.installation_requests (tenant_id, id DESC)
  WHERE status = 'pending';

ALTER TABLE apps.installation_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE apps.installation_requests FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON apps.installation_requests
  USING (CASE WHEN apps.acting_app() IS NOT NULL THEN app_id = apps.acting_app()
              ELSE tenant_id = current_setting('app.tenant_id')::uuid END)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Idempotency keys (internal/idempotency) for the service's creating POSTs. A key claimed in a workspace is that
-- workspace's row, under row-level security, as its answer is the workspace's data; one claimed outside any (an app a
-- person registers) has no tenant_id, and is seen only outside any. The key is already a hash of its caller's scope,
-- their workspace included, so the primary key needs no tenant_id.
CREATE TABLE apps.idempotency_keys (
  tenant_id uuid DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON apps.idempotency_keys (tenant_id, created_at);

ALTER TABLE apps.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE apps.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON apps.idempotency_keys
  USING (tenant_id IS NOT DISTINCT FROM NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id IS NOT DISTINCT FROM NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- From 00012_setup_plans.sql.
-- Setup plans (docs/engineering/assistant.md#the-plan): what a workspace chose to start with, from the official
-- catalog (catalog.go): bundles and apps, or the core alone; the answers it came from; who saved it, and whether
-- through the assistant or the form. One a workspace, replaced when it's saved again. Kept and shown: nothing here
-- installs anything.
CREATE TABLE apps.setup_plans (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  -- bundles: the bundles and apps chosen; core: none, the core alone.
  start text NOT NULL,
  -- Slugs of the official catalog's, checked as the plan is saved: the catalog is code, not a table.
  bundles text[] NOT NULL DEFAULT '{}',
  apps text[] NOT NULL DEFAULT '{}',
  -- The interview's answers, as the catalog's slugs and the person's own sentence.
  answers jsonb NOT NULL DEFAULT '{}',
  source text NOT NULL,
  saved_by uuid NOT NULL,
  saved_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT setup_plans_pkey PRIMARY KEY (tenant_id),
  CONSTRAINT setup_plans_start_check CHECK (start IN ('bundles', 'core')
                                            AND (start = 'core') = (cardinality(bundles) + cardinality(apps) = 0)),
  CONSTRAINT setup_plans_source_check CHECK (source IN ('assistant', 'form')),
  CONSTRAINT setup_plans_answers_check CHECK (jsonb_typeof(answers) = 'object')
);

ALTER TABLE apps.setup_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE apps.setup_plans FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON apps.setup_plans
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 00013_first_party_installations.sql.
-- Installing first-party apps (docs/engineering/marketplace.md#harbingers-own-apps): an installation says how it came,
-- and the configuration version it installed. An app installed because another requires it came as a requirement,
-- and removing it waits until nothing installed requires it. Its configuration is versioned data, which an
-- installation records the version of; until the objects and fields design applies one, recording it is all
-- installing does. A member's request says where they found the app, which its installation keeps once approved.
ALTER TABLE apps.installations
  -- marketplace: chosen from the workspace's Add apps; link: from the install link its owner shares; own_workspace:
  -- the workspace's own app; requirement: brought by another app installed with it.
  ADD COLUMN via text NOT NULL DEFAULT 'link',
  ADD COLUMN configuration_version integer,
  ADD CONSTRAINT installations_via_check CHECK (via IN ('marketplace', 'link', 'own_workspace', 'requirement')),
  ADD CONSTRAINT installations_configuration_version_check CHECK (configuration_version >= 1);

ALTER TABLE apps.installation_requests
  -- Where the member asking found the app: Add apps (marketplace), or its owner's install link.
  ADD COLUMN via text NOT NULL DEFAULT 'link',
  ADD CONSTRAINT installation_requests_via_check CHECK (via IN ('marketplace', 'link'));

-- An installation made before this one came by the link, or was its own workspace's: set across every workspace, as
-- the table's owner, with row-level security forced again before the migration ends.
ALTER TABLE apps.installations NO FORCE ROW LEVEL SECURITY;
UPDATE apps.installations i SET via = 'own_workspace'
FROM apps.apps a
WHERE a.id = i.app_id AND a.owner_kind = 'workspace' AND a.owner_id = i.tenant_id;
ALTER TABLE apps.installations FORCE ROW LEVEL SECURITY;

-- From 20261210192741_marketplace.sql.
-- The marketplace's catalog (docs/engineering/marketplace.md#listings): the install's categories, a listing for each
-- app the catalog shows, and the revisions a publisher submits for review.
--
-- Categories and listings are global, as apps.apps is: anyone browsing reads them, and nothing in them is a tenant's.
-- A revision is the publishing workspace's, under forced row-level security: what it submitted, and the review's
-- answer. A published revision is copied into its listing, so the catalog never reads a tenant's table.
CREATE TABLE apps.categories (
  slug text NOT NULL,
  name text NOT NULL,
  summary text NOT NULL,
  position integer NOT NULL,
  CONSTRAINT categories_pkey PRIMARY KEY (slug),
  CONSTRAINT categories_position_key UNIQUE (position)
);

-- The official catalog's areas (services/apps/catalog_data.go), which TestCategoriesAreTheAreas holds to. An operator
-- adds one with a migration of their own.
INSERT INTO apps.categories (slug, name, summary, position) VALUES
  ('sales', 'Sales', 'From the first conversation to the signed deal.', 1),
  ('service', 'Service', 'Help customers, and let them help themselves.', 2),
  ('marketing', 'Marketing', 'Reach the right people, and know who answered.', 3),
  ('commerce', 'Commerce and operations', 'What you sell, what you stock, what you''re owed.', 4),
  ('work', 'Work', 'Plans, tasks and the hours that go into them.', 5),
  ('people', 'People', 'The team itself: who''s here, who''s new, who''s away.', 6),
  ('finance', 'Finance', 'Money in, money out, and where it went.', 7),
  ('insight', 'Insight', 'Every app''s numbers, in one place.', 8),
  ('integrations', 'Integrations', 'Keep the tools you have, kept in step with Harbinger.', 9),
  ('platform', 'Platform', 'Shape it to your business, and build on it.', 10);

CREATE TABLE apps.listings (
  app_id uuid NOT NULL,
  -- unlisted until a revision is first published; delisted by its publisher; removed by the operator.
  state text NOT NULL DEFAULT 'unlisted',
  -- The published revision's words, copied as it's published; empty while unlisted.
  name text NOT NULL DEFAULT '',
  summary text NOT NULL DEFAULT '',
  description text NOT NULL DEFAULT '',
  -- Its categories' slugs, the primary first.
  categories text[] NOT NULL DEFAULT '{}',
  published_revision_id uuid,
  -- The revision waiting for the operator's review, if one is.
  in_review_revision_id uuid,
  -- When the operator featured it on the catalog's home, or NULL.
  featured_at timestamptz,
  -- How many workspaces have it installed, kept as installations are made and removed (apps.count_installations),
  -- never counted across tenants at read. The API shows it only as a bucket.
  installations integer NOT NULL DEFAULT 0,
  first_published_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  search tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('english', name), 'A') ||
    setweight(to_tsvector('english', summary), 'B') ||
    setweight(to_tsvector('english', description), 'C')) STORED,
  CONSTRAINT listings_pkey PRIMARY KEY (app_id),
  CONSTRAINT listings_app_id_fkey FOREIGN KEY (app_id) REFERENCES apps.apps (id),
  CONSTRAINT listings_state_check CHECK (state IN ('unlisted', 'published', 'delisted', 'removed')
                                         AND (state = 'unlisted') = (first_published_at IS NULL)),
  CONSTRAINT listings_installations_check CHECK (installations >= 0)
);

CREATE INDEX listings_search_idx ON apps.listings USING gin (search);
CREATE INDEX listings_categories_idx ON apps.listings USING gin (categories);
CREATE INDEX listings_in_review_idx ON apps.listings (updated_at) WHERE in_review_revision_id IS NOT NULL;

CREATE TABLE apps.listing_revisions (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  app_id uuid NOT NULL,
  -- in_review: submitted; changes_requested: sent back with reasons; published: what the catalog shows;
  -- superseded: published once, replaced by a later one.
  state text NOT NULL DEFAULT 'in_review',
  name text NOT NULL,
  summary text NOT NULL,
  description text NOT NULL,
  categories text[] NOT NULL,
  submitted_by uuid NOT NULL,
  -- The reviewer's reasons, which the publisher sees.
  reasons text NOT NULL DEFAULT '',
  decided_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT listing_revisions_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT listing_revisions_app_id_fkey FOREIGN KEY (app_id) REFERENCES apps.apps (id),
  CONSTRAINT listing_revisions_state_check CHECK (
    state IN ('in_review', 'changes_requested', 'published', 'superseded')
    AND (state = 'in_review') = (decided_at IS NULL)),
  CONSTRAINT listing_revisions_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 50),
  CONSTRAINT listing_revisions_summary_check CHECK (char_length(btrim(summary)) BETWEEN 1 AND 80),
  CONSTRAINT listing_revisions_description_check CHECK (char_length(description) <= 4000),
  CONSTRAINT listing_revisions_categories_check CHECK (cardinality(categories) BETWEEN 1 AND 3)
);

-- One revision in review an app at a time.
CREATE UNIQUE INDEX listing_revisions_in_review_key ON apps.listing_revisions (tenant_id, app_id)
  WHERE state = 'in_review';
CREATE INDEX listing_revisions_tenant_id_app_id_idx ON apps.listing_revisions (tenant_id, app_id, id DESC);

ALTER TABLE apps.listing_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE apps.listing_revisions FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON apps.listing_revisions
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A listing's installations, kept as each is made or removed, in the transaction that does it.
-- +goose StatementBegin
CREATE FUNCTION apps.count_installations() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    UPDATE apps.listings SET installations = installations + 1 WHERE app_id = NEW.app_id;
  ELSE
    UPDATE apps.listings SET installations = greatest(installations - 1, 0) WHERE app_id = OLD.app_id;
  END IF;
  RETURN NULL;
END $$;
-- +goose StatementEnd

CREATE TRIGGER installations_count AFTER INSERT OR DELETE ON apps.installations
  FOR EACH ROW EXECUTE FUNCTION apps.count_installations();
