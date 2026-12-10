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

-- +goose Up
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

-- +goose Down
DROP TABLE tenants.workspace_access_tokens;
