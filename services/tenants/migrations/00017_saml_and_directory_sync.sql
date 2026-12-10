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

-- +goose Up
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

-- +goose Down
DROP TABLE tenants.scim_users;
DROP TABLE tenants.scim_tokens;
DROP TABLE tenants.sso_assertions;
ALTER TABLE tenants.sso_connections
  DROP CONSTRAINT sso_connections_pending_check,
  DROP CONSTRAINT sso_connections_settings_check,
  DROP CONSTRAINT sso_connections_issuer_check,
  DROP CONSTRAINT sso_connections_protocol_check;
DELETE FROM tenants.sso_connections WHERE protocol = 'saml';
ALTER TABLE tenants.sso_connections
  DROP COLUMN pending_saml_certificates,
  DROP COLUMN pending_saml_sso_url,
  DROP COLUMN pending_protocol,
  DROP COLUMN saml_certificates,
  DROP COLUMN saml_sso_url,
  DROP COLUMN protocol;
ALTER TABLE tenants.sso_connections
  ADD CONSTRAINT sso_connections_issuer_check CHECK (issuer ~ '^https://' AND char_length(issuer) <= 2048),
  ADD CONSTRAINT sso_connections_client_id_check CHECK (char_length(client_id) BETWEEN 1 AND 512),
  ADD CONSTRAINT sso_connections_pending_check CHECK (
    (pending_issuer IS NULL) = (pending_client_id IS NULL)
    AND (pending_issuer IS NOT NULL OR (pending_client_secret IS NULL AND pending_client_auth IS NULL))
    AND (pending_issuer IS NULL OR pending_issuer ~ '^https://')
    AND (pending_issuer IS NULL
         OR (coalesce(pending_client_auth, 'client_secret') = 'client_secret' AND pending_client_secret IS NOT NULL)
         OR (pending_client_auth = 'private_key_jwt' AND pending_client_secret IS NULL AND signing_key IS NOT NULL)));
