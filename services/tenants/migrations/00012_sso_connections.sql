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

-- +goose Up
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

-- +goose Down
DROP POLICY sso_slug ON tenants.workspaces;
DROP POLICY sso_domain ON tenants.domains;
DROP TABLE tenants.sso_recovery_codes;
DROP TABLE tenants.sso_connections;
ALTER TABLE tenants.workspaces DROP COLUMN sso_required;
