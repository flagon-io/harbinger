-- Passkeys and security keys (WebAuthn): a person's keys, and the ceremonies on their way to adding or using one. Not
-- tenant-owned: a person is one person across every workspace, so these, like sessions, have no tenant_id and no
-- tenant policy.
--
-- A key's private half never leaves its device: what's kept is its credential's ID and public key, as the WebAuthn
-- library records a credential, and nothing secret. A ceremony's challenge is random and good once, for five minutes.
--
-- Expand only: new tables.

-- +goose Up
CREATE TABLE identity.passkeys (
  id uuid NOT NULL DEFAULT uuidv7(),
  user_id uuid NOT NULL,
  -- The authenticator's own ID for it, which it sends back each time it's used.
  credential_id bytea NOT NULL,
  -- The credential as the WebAuthn library records it: its public key, its counter, its flags and its transports.
  credential jsonb NOT NULL,
  name text NOT NULL,
  -- Whether it can be synced between a person's devices (a passkey), or lives on one device alone (a security key).
  backup_eligible boolean NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_used_at timestamptz,
  CONSTRAINT passkeys_pkey PRIMARY KEY (id),
  CONSTRAINT passkeys_credential_id_key UNIQUE (credential_id),
  CONSTRAINT passkeys_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id) ON DELETE CASCADE,
  CONSTRAINT passkeys_name_check CHECK (char_length(btrim(name)) BETWEEN 1 AND 64),
  CONSTRAINT passkeys_credential_check CHECK (jsonb_typeof(credential) = 'object')
);

CREATE INDEX passkeys_user_id_idx ON identity.passkeys (user_id, id);

-- A ceremony waiting for the authenticator's answer: adding a key (registration), for its person; signing with one,
-- for whoever's key answers. Its session data holds the challenge the answer must sign, and is used once.
CREATE TABLE identity.passkey_ceremonies (
  id uuid NOT NULL DEFAULT uuidv7(),
  purpose text NOT NULL,
  user_id uuid,
  session_data jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  CONSTRAINT passkey_ceremonies_pkey PRIMARY KEY (id),
  CONSTRAINT passkey_ceremonies_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id) ON DELETE CASCADE,
  CONSTRAINT passkey_ceremonies_purpose_check CHECK (purpose IN ('registration')),
  CONSTRAINT passkey_ceremonies_user_check CHECK (purpose <> 'registration' OR user_id IS NOT NULL)
);

CREATE INDEX passkey_ceremonies_expires_at_idx ON identity.passkey_ceremonies (expires_at);

-- +goose Down
DROP TABLE identity.passkey_ceremonies;
DROP TABLE identity.passkeys;
