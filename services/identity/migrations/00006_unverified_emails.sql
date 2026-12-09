-- Addresses a signed-in person has added and not yet proven they read: each waits here, with the code sent to it,
-- until the code is entered, when it moves to identity.emails under the same ID. identity.emails keeps holding only
-- proven addresses, so nothing that reads it (signing in by any address, the primary's mail) ever reaches one that
-- isn't: someone who added an address they don't control can't sign in by it, and its owner can still sign up with
-- it. Several people may be waiting on one address; the first to prove it has it, and the rest are cleared.
--
-- The code is kept only as its SHA-256 hash, bound to the address, like a sign-in code: 10 minutes, 5 tries.
--
-- Expand only: the code before this one never reads the table.

-- +goose Up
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

-- +goose Down
DROP TABLE identity.unverified_emails;
