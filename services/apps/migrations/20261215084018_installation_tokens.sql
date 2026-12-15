-- Installation tokens (docs/engineering/apps.md#installable-apps): hbi_ tokens an installed app mints for itself, at
-- the token endpoint with its client secret, acting as the app in the one workspace it's installed on, with the
-- installation's scopes it asked for, for an hour. Kept as their hash, never the token.
--
-- A token is its installation's, in its workspace's tenant: written there, as its app (app.app_id) found the
-- installation, and gone with it when it's uninstalled. The edge finds one by its hash before anyone knows whose it is,
-- so it's also seen by whoever holds the token: a transaction that sets app.token_hash, the token's SHA-256 in hex,
-- sees the one row with that hash, whatever its workspace, and no other, as a workspace access token is found. With
-- neither set, a query errors, as every tenant-owned table's does.
--
-- Expand only: the code before this one never reads the table.

-- +goose Up
CREATE TABLE apps.installation_tokens (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  installation_id uuid NOT NULL,
  token_hash bytea NOT NULL,
  -- What it may ask: the installation's scopes it was minted with, never more.
  scopes text[] NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL DEFAULT now() + interval '1 hour',
  CONSTRAINT installation_tokens_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT installation_tokens_installation_fkey FOREIGN KEY (tenant_id, installation_id)
    REFERENCES apps.installations (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT installation_tokens_token_hash_key UNIQUE (token_hash),
  CONSTRAINT installation_tokens_token_hash_check CHECK (octet_length(token_hash) = 32),
  CONSTRAINT installation_tokens_scopes_check CHECK (cardinality(scopes) BETWEEN 1 AND 50),
  -- An hour at most, and never refreshed: the app mints another.
  CONSTRAINT installation_tokens_expires_at_check
    CHECK (expires_at > created_at AND expires_at <= created_at + interval '1 hour')
);

-- The edge's lookup, by hash, is unique above: the one index here not led by tenant_id, since it's how a token is
-- found before its workspace is known. An installation's tokens, for sweeping its expired ones as it mints another:
CREATE INDEX installation_tokens_installation_idx ON apps.installation_tokens (tenant_id, installation_id, expires_at);

ALTER TABLE apps.installation_tokens ENABLE ROW LEVEL SECURITY;
ALTER TABLE apps.installation_tokens FORCE ROW LEVEL SECURITY;

-- Holding the token (app.token_hash set) sees its row alone; otherwise only the workspace's own, and with no tenant set
-- the query errors. Written only in its workspace's tenant.
CREATE POLICY tenant_isolation ON apps.installation_tokens
  USING (CASE WHEN coalesce(current_setting('app.token_hash', true), '') <> ''
              THEN token_hash = decode(current_setting('app.token_hash'), 'hex')
              ELSE tenant_id = current_setting('app.tenant_id')::uuid END)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
