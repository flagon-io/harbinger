-- People, the codes that sign them in, and their sessions. None of it is tenant-owned: a person is one person across
-- every workspace they belong to (tenants keeps the memberships), so these tables have no tenant_id and no tenant
-- policy. Secrets are never stored: a code and a session token are kept as their SHA-256 hashes.

-- +goose Up
CREATE TABLE identity.users (
  id uuid NOT NULL DEFAULT uuidv7(),
  name text,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT users_pkey PRIMARY KEY (id),
  CONSTRAINT users_name_check CHECK (name IS NULL OR char_length(btrim(name)) BETWEEN 1 AND 100)
);

-- A person's addresses, like a code host's: several each, any of them signs them in, and each workspace they're in can
-- send to a different one. One is primary, where the account's own mail goes. An address is only here once its owner
-- has proven they read it (a code), and it belongs to one person at most, however it's cased.
CREATE TABLE identity.emails (
  id uuid NOT NULL DEFAULT uuidv7(),
  user_id uuid NOT NULL,
  -- As they typed it.
  email text NOT NULL,
  is_primary boolean NOT NULL DEFAULT false,
  verified_at timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT emails_pkey PRIMARY KEY (id),
  CONSTRAINT emails_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id) ON DELETE CASCADE,
  CONSTRAINT emails_email_check CHECK (char_length(email) BETWEEN 3 AND 254 AND email LIKE '%_@_%')
);

CREATE UNIQUE INDEX emails_email_key ON identity.emails (lower(email));
CREATE INDEX emails_user_id_idx ON identity.emails (user_id);
-- One primary address each.
CREATE UNIQUE INDEX emails_primary_key ON identity.emails (user_id) WHERE is_primary;

-- A one-time code sent by email: proves its reader controls the address. Short-lived, a few tries, used once.
CREATE TABLE identity.sign_in_codes (
  id uuid NOT NULL DEFAULT uuidv7(),
  email text NOT NULL,
  code_hash bytea NOT NULL,
  attempts integer NOT NULL DEFAULT 0,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT sign_in_codes_pkey PRIMARY KEY (id)
);

-- An address's codes, newest first: the one being tried, and how many were sent lately.
CREATE INDEX sign_in_codes_email_idx ON identity.sign_in_codes (lower(email), id);

-- A signed-in browser. The token itself is the caller's alone; this is its hash, how they signed in, and when it ends:
-- after a week unused, or a month at most, or when they sign out.
CREATE TABLE identity.sessions (
  id uuid NOT NULL DEFAULT uuidv7(),
  token_hash bytea NOT NULL,
  user_id uuid NOT NULL,
  method text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  CONSTRAINT sessions_pkey PRIMARY KEY (id),
  CONSTRAINT sessions_token_hash_key UNIQUE (token_hash),
  CONSTRAINT sessions_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id) ON DELETE CASCADE,
  CONSTRAINT sessions_method_check CHECK (method IN ('email_code'))
);

CREATE INDEX sessions_user_id_idx ON identity.sessions (user_id);

-- +goose Down
DROP TABLE identity.sessions;
DROP TABLE identity.sign_in_codes;
DROP TABLE identity.emails;
DROP TABLE identity.users;
