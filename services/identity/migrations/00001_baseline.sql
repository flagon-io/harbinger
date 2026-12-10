-- The identity service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 00001_users_and_sessions.sql.
-- People, the codes that sign them in, and their sessions. None of it is tenant-owned: a person is one person across
-- every workspace they belong to (tenants keeps the memberships), so these tables have no tenant_id and no tenant
-- policy. Secrets are never stored: a code and a session token are kept as their SHA-256 hashes.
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

-- From 00002_passwords.sql.
-- Passwords, beside email codes. A password is never stored, only its Argon2id hash (a PHC string carrying its own
-- salt and parameters, so they can rise later without breaking the hashes already kept). Signing up with one sends a
-- code like any sign-in: the address is proven before the account exists, and the code carries the chosen password's
-- hash and name to it. Too many wrong passwords in a row lock the password, not the account: a code still signs in.
--
-- Expand only: the code before this one never reads the new columns or table, and writes only 'email_code'.
ALTER TABLE identity.sign_in_codes
  ADD COLUMN password_hash text,
  ADD COLUMN name text,
  ADD CONSTRAINT sign_in_codes_name_check CHECK (name IS NULL OR char_length(btrim(name)) BETWEEN 1 AND 100);

CREATE TABLE identity.passwords (
  user_id uuid NOT NULL,
  hash text NOT NULL,
  -- Wrong tries since the last right one, and until when it's locked once there are too many.
  failures integer NOT NULL DEFAULT 0,
  locked_until timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT passwords_pkey PRIMARY KEY (user_id),
  CONSTRAINT passwords_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id) ON DELETE CASCADE,
  CONSTRAINT passwords_hash_check CHECK (hash LIKE '$argon2id$%')
);

ALTER TABLE identity.sessions DROP CONSTRAINT sessions_method_check;
ALTER TABLE identity.sessions ADD CONSTRAINT sessions_method_check CHECK (method IN ('email_code', 'password'));

-- From 00003_client_limits.sql.
-- Limits by client, on top of those by address and account: how fast one network may try to sign in, and ask for
-- codes, whichever addresses it names. One row per limit and client network, holding when that client has its whole
-- allowance back (full_at; the generic cell rate algorithm's theoretical arrival time). A row whose full_at has passed
-- says nothing an absent one doesn't, so requests delete a few as they go, and the table holds only clients in their
-- window. The key is a SHA-256 hash of the limit's name and the client's network: no address is kept.
--
-- Expand only: the code before this one never reads the table.
CREATE TABLE identity.client_limits (
  key bytea NOT NULL,
  full_at timestamptz NOT NULL,
  CONSTRAINT client_limits_pkey PRIMARY KEY (key),
  CONSTRAINT client_limits_key_check CHECK (octet_length(key) = 32)
);

CREATE INDEX client_limits_full_at_idx ON identity.client_limits (full_at);

-- From 00004_idempotency_keys.sql.
-- Idempotency keys (internal/idempotency): a POST's key, claimed in the transaction of its write, and once it has
-- answered, its answer, for a retry with the same key to get again rather than run twice. Kept for 24 hours, cleared a
-- few at a time as keys are claimed. The key is a SHA-256 of the caller's scope and their key, and the fingerprint one
-- of their key and their request: neither the key nor a body (which may hold a password) is kept.
--
-- No tenant_id: what it guards belongs to no tenant yet. A service whose writes are a tenant's copies
-- services/example's instead, whose rows are under row-level security.
--
-- Expand only: the code before this one never reads the table.
CREATE TABLE identity.idempotency_keys (
  key bytea NOT NULL,
  fingerprint bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz,
  status smallint,
  headers jsonb,
  body bytea,
  CONSTRAINT idempotency_keys_pkey PRIMARY KEY (key),
  CONSTRAINT idempotency_keys_key_check CHECK (octet_length(key) = 32),
  CONSTRAINT idempotency_keys_fingerprint_check CHECK (octet_length(fingerprint) = 32)
);

CREATE INDEX idempotency_keys_created_at_idx ON identity.idempotency_keys (created_at);

-- From 00005_personal_access_tokens.sql.
-- Personal access tokens: what a person makes for a script or a tool to call the API as them, holding only the scopes
-- they chose (internal/scope). Like everything of identity's, a person's, not a tenant's: no tenant_id and no tenant
-- policy, and every query names the user it's for.
--
-- The token itself is shown once, when it's made, and never stored: this is its SHA-256 hash, as a session's is, and
-- its last four characters (token_hint), from its checksum, to tell it apart. Revoking one keeps its row, marked, so
-- a person's history of tokens outlives the tokens.
--
-- Expand only: the code before this one never reads the table.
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

-- From 00006_unverified_emails.sql.
-- Addresses a signed-in person has added and not yet proven they read: each waits here, with the code sent to it,
-- until the code is entered, when it moves to identity.emails under the same ID. identity.emails keeps holding only
-- proven addresses, so nothing that reads it (signing in by any address, the primary's mail) ever reaches one that
-- isn't: someone who added an address they don't control can't sign in by it, and its owner can still sign up with
-- it. Several people may be waiting on one address; the first to prove it has it, and the rest are cleared.
--
-- The code is kept only as its SHA-256 hash, bound to the address, like a sign-in code: 10 minutes, 5 tries.
--
-- Expand only: the code before this one never reads the table.
CREATE TABLE identity.unverified_emails (
  id uuid NOT NULL DEFAULT uuidv7(),
  user_id uuid NOT NULL,
  -- As they typed it.
  email text NOT NULL,
  code_hash bytea NOT NULL,
  attempts integer NOT NULL DEFAULT 0,
  code_expires_at timestamptz NOT NULL,
  -- When the newest code was sent: one a minute at most.
  code_sent_at timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT unverified_emails_pkey PRIMARY KEY (id),
  CONSTRAINT unverified_emails_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id) ON DELETE CASCADE,
  CONSTRAINT unverified_emails_email_check CHECK (char_length(email) BETWEEN 3 AND 254 AND email LIKE '%_@_%'),
  CONSTRAINT unverified_emails_code_hash_check CHECK (octet_length(code_hash) = 32)
);

-- A person adds an address once, however it's cased.
CREATE UNIQUE INDEX unverified_emails_user_id_email_key ON identity.unverified_emails (user_id, lower(email));
-- Everyone waiting on an address: cleared once someone proves it.
CREATE INDEX unverified_emails_email_idx ON identity.unverified_emails (lower(email));

-- From 00007_avatars.sql.
-- People's pictures. The file is in the bucket (internal/storage), under avatars/, where anyone may read it by its
-- key, which is the avatar's ID: this is what identity knows of it. A row starts as an upload, made when someone asks
-- to upload a picture (set_at null), and becomes their avatar once they set it, checked against what's in the bucket
-- (set_at). One avatar each; setting another, or none, removes the one before, row and file.
--
-- Expand only: the code before this one never reads the table, and identity.users is untouched, so its queries
-- (RETURNING *) read what they always have.
CREATE TABLE identity.avatars (
  id uuid NOT NULL DEFAULT uuidv7(),
  user_id uuid NOT NULL,
  -- Where the file is in the bucket: avatars/<id> and its type's extension.
  object_key text NOT NULL,
  content_type text NOT NULL,
  -- In bytes, as declared when the upload was asked for: the bucket's object must match it.
  size integer NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  -- When it became its person's avatar: null while it's only an upload.
  set_at timestamptz,
  CONSTRAINT avatars_pkey PRIMARY KEY (id),
  CONSTRAINT avatars_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id) ON DELETE CASCADE,
  CONSTRAINT avatars_object_key_key UNIQUE (object_key),
  CONSTRAINT avatars_object_key_check CHECK (object_key LIKE 'avatars/%'),
  CONSTRAINT avatars_content_type_check CHECK (content_type IN ('image/webp', 'image/png', 'image/jpeg')),
  CONSTRAINT avatars_size_check CHECK (size BETWEEN 1 AND 1048576)
);

-- One avatar each.
CREATE UNIQUE INDEX avatars_current_key ON identity.avatars (user_id) WHERE set_at IS NOT NULL;
-- A person's uploads, oldest first: those never set are cleared as new ones are asked for.
CREATE INDEX avatars_user_id_idx ON identity.avatars (user_id, id);

-- From 00008_notifications.sql.
-- Where and whether a person's notifications reach them (notifications.go): what identity sends for every service,
-- since only identity knows a person's addresses.
--
--   notification_settings     their default address for notifications, one of their proven addresses, or none: their
--                             primary. Removing the address puts them back on the primary.
--   notification_routes       a different proven address for what's about one workspace, by its ID (tenants' to know
--                             who's in it; this is only where they want its mail). Removing the address removes the
--                             route.
--   notification_preferences  whether a category of notification reaches them on a channel: a row only where they've
--                             said, so a new category starts as its catalog says. Email is the one channel today; a
--                             channel is a value here, so another is a new value, not a new table.
--
-- Security and account mail (codes, changes to how they sign in) never reads these: it goes to the address it's about,
-- or the primary, always. None of it is tenant-owned: it's a person's, across every workspace they're in.
--
-- Expand only: the code before this one never reads the new tables, and the new index on identity.emails only adds a
-- uniqueness its primary key already holds.
-- What a reference to one of a person's addresses is held to: the address must be theirs.
CREATE UNIQUE INDEX emails_id_user_id_key ON identity.emails (id, user_id);

CREATE TABLE identity.notification_settings (
  user_id uuid NOT NULL,
  -- Null: their primary address, whichever it is.
  email_id uuid,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT notification_settings_pkey PRIMARY KEY (user_id),
  CONSTRAINT notification_settings_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id)
    ON DELETE CASCADE,
  CONSTRAINT notification_settings_email_fkey FOREIGN KEY (email_id, user_id) REFERENCES identity.emails (id, user_id)
    ON DELETE SET NULL (email_id)
);

CREATE TABLE identity.notification_routes (
  user_id uuid NOT NULL,
  workspace_id uuid NOT NULL,
  email_id uuid NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT notification_routes_pkey PRIMARY KEY (user_id, workspace_id),
  CONSTRAINT notification_routes_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id) ON DELETE CASCADE,
  CONSTRAINT notification_routes_email_fkey FOREIGN KEY (email_id, user_id) REFERENCES identity.emails (id, user_id)
    ON DELETE CASCADE
);

CREATE TABLE identity.notification_preferences (
  user_id uuid NOT NULL,
  category text NOT NULL,
  channel text NOT NULL,
  enabled boolean NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT notification_preferences_pkey PRIMARY KEY (user_id, category, channel),
  CONSTRAINT notification_preferences_user_id_fkey FOREIGN KEY (user_id) REFERENCES identity.users (id)
    ON DELETE CASCADE,
  CONSTRAINT notification_preferences_category_check CHECK (category ~ '^[a-z][a-z_]*$'),
  CONSTRAINT notification_preferences_channel_check CHECK (channel IN ('email'))
);

-- From 00009_single_sign_on.sql.
-- Signing in through a workspace's single sign-on (docs/engineering/single-sign-on.md#signing-in): the sign-ins on
-- their way through the provider, the provider's identities linked to accounts, and sessions saying they came through
-- a workspace's single sign-on, or an owner's recovery code for it.
--
-- None of it is tenant-owned: a person is one person across every workspace (the workspace a row names is a column
-- like any other, its connection tenants'), so these tables have no tenant_id and no tenant policy, as sessions have
-- none.
--
-- Expand only: a new column with no default to fill, a check the code before already met, and new tables.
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

-- From 00010_passkeys.sql.
-- Passkeys and security keys (WebAuthn): a person's keys, and the ceremonies on their way to adding or using one. Not
-- tenant-owned: a person is one person across every workspace, so these, like sessions, have no tenant_id and no
-- tenant policy.
--
-- A key's private half never leaves its device: what's kept is its credential's ID and public key, as the WebAuthn
-- library records a credential, and nothing secret. A ceremony's challenge is random and good once, for five minutes.
--
-- Expand only: new tables.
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

-- From 00011_operators.sql.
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

-- From 00012_retention.sql.
-- Retention (internal/retention, docs/engineering/compliance.md#retention-and-legal-hold): sessions past their expiry
-- are removed by identity's daily retention job, oldest first, by this index, rather than kept for ever.
--
-- Expand only: an index the code before this one never needs.
CREATE INDEX sessions_expires_at_idx ON identity.sessions (expires_at);

-- From 20261210190340_locked_users.sql.
-- Locked accounts (docs/engineering/operators.md#a-person): an operator locks an account that's been taken over, or
-- is being abused, so nothing signs in to it and none of its credentials work until an admin unlocks it. Its sessions
-- are ended when it's locked; its tokens are kept, refused while it's locked.
--
-- Expand only: a nullable column the code before this one never reads or writes.
ALTER TABLE identity.users ADD COLUMN locked_at timestamptz;
