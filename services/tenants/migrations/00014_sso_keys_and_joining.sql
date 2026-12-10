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

-- +goose Up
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

-- +goose Down
DROP POLICY join_workspaces ON tenants.workspaces;
DROP POLICY join_domains ON tenants.domains;
DROP FUNCTION tenants.joinable(text);
ALTER TABLE tenants.domains DROP COLUMN joining_enabled;
DROP POLICY sso_keys ON tenants.sso_connections;
ALTER POLICY tenant_isolation ON tenants.sso_connections
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
DELETE FROM tenants.sso_connections WHERE client_auth <> 'client_secret';
UPDATE tenants.sso_connections
SET pending_issuer = NULL, pending_client_id = NULL, pending_client_secret = NULL
WHERE pending_client_auth = 'private_key_jwt';
ALTER TABLE tenants.sso_connections DROP CONSTRAINT sso_connections_pending_check;
ALTER TABLE tenants.sso_connections ADD CONSTRAINT sso_connections_pending_check CHECK (
  (pending_issuer IS NULL) = (pending_client_id IS NULL)
  AND (pending_issuer IS NULL) = (pending_client_secret IS NULL)
  AND (pending_issuer IS NULL OR pending_issuer ~ '^https://'));
ALTER TABLE tenants.sso_connections
  DROP CONSTRAINT sso_connections_signing_key_check,
  DROP CONSTRAINT sso_connections_credential_check,
  DROP CONSTRAINT sso_connections_client_auth_check,
  ALTER COLUMN client_secret SET NOT NULL,
  DROP COLUMN signing_key_id,
  DROP COLUMN signing_public_key,
  DROP COLUMN signing_key,
  DROP COLUMN pending_client_auth,
  DROP COLUMN client_auth;
