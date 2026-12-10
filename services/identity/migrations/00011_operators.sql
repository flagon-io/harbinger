-- An install's operators (docs/engineering/operators.md#operators): the people who run it, their sessions in its
-- console, and their confirmations of each action. Global, not tenant-owned: being an operator is a fact about a
-- person's account on this install, which no workspace grants, so these tables have no tenant_id and no tenant policy,
-- as sessions have none.
--
-- An operator session is signed in by a passkey alone, ends 15 minutes idle and 8 hours after it started, and its
-- token is kept only as its SHA-256 hash. A confirmation is a challenge bound to one action's digest, good once, for
-- two minutes.
--
-- Expand only: new tables, and a check that takes more purposes than the code before wrote.

-- +goose Up
CREATE TABLE identity.operators (
  user_id uuid NOT NULL,
  roles text[] NOT NULL,
  -- The operator who made them one, or null when the command did.
  granted_by uuid,
  reason text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  -- When they stop being one, on their own; null for never.
  expires_at timestamptz,
  CONSTRAINT operators_pkey PRIMARY KEY (user_id),
  CONSTRAINT operators_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id) ON DELETE CASCADE,
  CONSTRAINT operators_granted_by_fkey FOREIGN KEY (granted_by) REFERENCES identity.users (id) ON DELETE SET NULL,
  CONSTRAINT operators_roles_check CHECK (cardinality(roles) BETWEEN 1 AND 3 AND
                                          roles <@ ARRAY['support', 'billing', 'admin']::text[]),
  CONSTRAINT operators_reason_check CHECK (char_length(btrim(reason)) BETWEEN 1 AND 200)
);

CREATE TABLE identity.operator_sessions (
  id uuid NOT NULL DEFAULT uuidv7(),
  token_hash bytea NOT NULL,
  user_id uuid NOT NULL,
  -- The key it was signed in with.
  passkey_id uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz NOT NULL DEFAULT now(),
  -- 8 hours after it started, whatever happens.
  expires_at timestamptz NOT NULL,
  CONSTRAINT operator_sessions_pkey PRIMARY KEY (id),
  CONSTRAINT operator_sessions_token_hash_key UNIQUE (token_hash),
  CONSTRAINT operator_sessions_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id) ON DELETE CASCADE,
  CONSTRAINT operator_sessions_passkey_id_fkey FOREIGN KEY (passkey_id) REFERENCES identity.passkeys (id)
    ON DELETE SET NULL,
  CONSTRAINT operator_sessions_token_hash_check CHECK (octet_length(token_hash) = 32)
);

CREATE INDEX operator_sessions_user_id_idx ON identity.operator_sessions (user_id);

-- A challenge an operator's key signs to confirm one action, bound to its digest (method, path and canonical body).
CREATE TABLE identity.operator_confirmations (
  id uuid NOT NULL DEFAULT uuidv7(),
  operator_session_id uuid NOT NULL,
  digest bytea NOT NULL,
  session_data jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  CONSTRAINT operator_confirmations_pkey PRIMARY KEY (id),
  CONSTRAINT operator_confirmations_operator_session_id_fkey FOREIGN KEY (operator_session_id)
    REFERENCES identity.operator_sessions (id) ON DELETE CASCADE,
  CONSTRAINT operator_confirmations_digest_check CHECK (octet_length(digest) = 32)
);

CREATE INDEX operator_confirmations_expires_at_idx ON identity.operator_confirmations (expires_at);

-- Signing in to the console is a ceremony for whoever's key answers: no person until it does.
ALTER TABLE identity.passkey_ceremonies DROP CONSTRAINT passkey_ceremonies_purpose_check;
ALTER TABLE identity.passkey_ceremonies ADD CONSTRAINT passkey_ceremonies_purpose_check
  CHECK (purpose IN ('registration', 'operator_sign_in'));

-- +goose Down
ALTER TABLE identity.passkey_ceremonies DROP CONSTRAINT passkey_ceremonies_purpose_check;
ALTER TABLE identity.passkey_ceremonies ADD CONSTRAINT passkey_ceremonies_purpose_check
  CHECK (purpose IN ('registration'));
DROP TABLE identity.operator_confirmations;
DROP TABLE identity.operator_sessions;
DROP TABLE identity.operators;
