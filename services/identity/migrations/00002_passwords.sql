-- Passwords, beside email codes. A password is never stored, only its Argon2id hash (a PHC string carrying its own
-- salt and parameters, so they can rise later without breaking the hashes already kept). Signing up with one sends a
-- code like any sign-in: the address is proven before the account exists, and the code carries the chosen password's
-- hash and name to it. Too many wrong passwords in a row lock the password, not the account: a code still signs in.
--
-- Expand only: the code before this one never reads the new columns or table, and writes only 'email_code'.

-- +goose Up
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

-- +goose Down
ALTER TABLE identity.sessions DROP CONSTRAINT sessions_method_check;
ALTER TABLE identity.sessions ADD CONSTRAINT sessions_method_check CHECK (method IN ('email_code'));
DROP TABLE identity.passwords;
ALTER TABLE identity.sign_in_codes DROP CONSTRAINT sign_in_codes_name_check, DROP COLUMN name, DROP COLUMN password_hash;
