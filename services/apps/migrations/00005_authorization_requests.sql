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

-- +goose Up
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

-- +goose Down
DROP TABLE apps.authorization_codes;
DROP TABLE apps.authorization_requests;
