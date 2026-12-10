-- Signing in through a workspace's single sign-on (docs/engineering/single-sign-on.md#signing-in): the sign-ins on
-- their way through the provider, the provider's identities linked to accounts, and sessions saying they came through
-- a workspace's single sign-on, or an owner's recovery code for it.
--
-- None of it is tenant-owned: a person is one person across every workspace (the workspace a row names is a column
-- like any other, its connection tenants'), so these tables have no tenant_id and no tenant policy, as sessions have
-- none.
--
-- Expand only: a new column with no default to fill, a check the code before already met, and new tables.

-- +goose Up
ALTER TABLE identity.sessions ADD COLUMN sign_in_workspace_id uuid;
ALTER TABLE identity.sessions DROP CONSTRAINT sessions_method_check;
ALTER TABLE identity.sessions ADD CONSTRAINT sessions_method_check
  CHECK (method IN ('email_code', 'password', 'sso', 'recovery_code'));
ALTER TABLE identity.sessions ADD CONSTRAINT sessions_sign_in_workspace_check
  CHECK ((sign_in_workspace_id IS NOT NULL) = (method IN ('sso', 'recovery_code')));

-- A sign-in on its way through the provider: kept 10 minutes, used once. The state and the browser's binding are kept
-- as their SHA-256 hashes; the nonce and the PKCE verifier as they are, since the callback sends them on.
CREATE TABLE identity.sso_requests (
  id uuid NOT NULL DEFAULT uuidv7(),
  state_hash bytea NOT NULL,
  binding_hash bytea NOT NULL,
  nonce text NOT NULL,
  code_verifier text NOT NULL,
  workspace_id uuid NOT NULL,
  connection_id uuid NOT NULL,
  -- The connection's settings as they were (tenants' updated_at, in microseconds): changed meanwhile, it starts again.
  settings_version bigint NOT NULL,
  -- The owner testing the connection, or null for a sign-in.
  tester_id uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  CONSTRAINT sso_requests_pkey PRIMARY KEY (id),
  CONSTRAINT sso_requests_state_hash_key UNIQUE (state_hash),
  CONSTRAINT sso_requests_tester_id_fkey FOREIGN KEY (tester_id) REFERENCES identity.users (id) ON DELETE CASCADE,
  CONSTRAINT sso_requests_hashes_check CHECK (octet_length(state_hash) = 32 AND octet_length(binding_hash) = 32)
);

CREATE INDEX sso_requests_expires_at_idx ON identity.sso_requests (expires_at);

-- A provider's identity linked to an account: by the workspace whose connection proved it, the issuer and the
-- subject, one account each, whatever the address says later.
CREATE TABLE identity.external_identities (
  id uuid NOT NULL DEFAULT uuidv7(),
  user_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  connection_id uuid NOT NULL,
  issuer text NOT NULL,
  subject text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_signed_in_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT external_identities_pkey PRIMARY KEY (id),
  CONSTRAINT external_identities_subject_key UNIQUE (workspace_id, issuer, subject),
  CONSTRAINT external_identities_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id) ON DELETE CASCADE
);

CREATE INDEX external_identities_user_id_idx ON identity.external_identities (user_id);

-- +goose Down
DROP TABLE identity.external_identities;
DROP TABLE identity.sso_requests;
ALTER TABLE identity.sessions DROP CONSTRAINT sessions_sign_in_workspace_check;
ALTER TABLE identity.sessions DROP CONSTRAINT sessions_method_check;
ALTER TABLE identity.sessions ADD CONSTRAINT sessions_method_check CHECK (method IN ('email_code', 'password'));
ALTER TABLE identity.sessions DROP COLUMN sign_in_workspace_id;
