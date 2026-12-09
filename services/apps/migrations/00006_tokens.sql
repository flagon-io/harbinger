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

-- +goose Up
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

-- +goose Down
ALTER TABLE apps.authorization_codes DROP COLUMN family_id;
DROP TABLE apps.refresh_tokens;
DROP TABLE apps.access_tokens;
DROP TABLE apps.token_families;
