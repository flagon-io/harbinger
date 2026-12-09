-- Personal access tokens: what a person makes for a script or a tool to call the API as them, holding only the scopes
-- they chose (internal/scope). Like everything of identity's, a person's, not a tenant's: no tenant_id and no tenant
-- policy, and every query names the user it's for.
--
-- The token itself is shown once, when it's made, and never stored: this is its SHA-256 hash, as a session's is, and
-- its last four characters (token_hint), from its checksum, to tell it apart. Revoking one keeps its row, marked, so
-- a person's history of tokens outlives the tokens.
--
-- Expand only: the code before this one never reads the table.

-- +goose Up
CREATE TABLE identity.personal_access_tokens (
  id uuid NOT NULL DEFAULT uuidv7(),
  user_id uuid NOT NULL,
  name text NOT NULL,
  token_hash bytea NOT NULL,
  token_hint text NOT NULL,
  scopes text[] NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  -- None: it works until it's revoked.
  expires_at timestamptz,
  -- To the minute.
  last_used_at timestamptz,
  revoked_at timestamptz,
  CONSTRAINT personal_access_tokens_pkey PRIMARY KEY (id),
  CONSTRAINT personal_access_tokens_token_hash_key UNIQUE (token_hash),
  CONSTRAINT personal_access_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id) ON DELETE CASCADE,
  CONSTRAINT personal_access_tokens_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 100),
  CONSTRAINT personal_access_tokens_token_hash_check CHECK (octet_length(token_hash) = 32),
  CONSTRAINT personal_access_tokens_token_hint_check CHECK (token_hint ~ '^[0-9A-Za-z]{4}$'),
  CONSTRAINT personal_access_tokens_scopes_check CHECK (cardinality(scopes) >= 1),
  CONSTRAINT personal_access_tokens_expires_at_check CHECK (expires_at IS NULL OR expires_at > created_at)
);

-- A person's tokens that haven't been revoked, the newest first (a UUIDv7 sorts by when it was made): their list, a
-- page at a time, and the count of those still working, against the limit.
CREATE INDEX personal_access_tokens_user_id_idx ON identity.personal_access_tokens (user_id, id DESC)
  WHERE revoked_at IS NULL;

-- +goose Down
DROP TABLE identity.personal_access_tokens;
