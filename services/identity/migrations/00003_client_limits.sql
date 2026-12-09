-- Limits by client, on top of those by address and account: how fast one network may try to sign in, and ask for
-- codes, whichever addresses it names. One row per limit and client network, holding when that client has its whole
-- allowance back (full_at; the generic cell rate algorithm's theoretical arrival time). A row whose full_at has passed
-- says nothing an absent one doesn't, so requests delete a few as they go, and the table holds only clients in their
-- window. The key is a SHA-256 hash of the limit's name and the client's network: no address is kept.
--
-- Expand only: the code before this one never reads the table.

-- +goose Up
CREATE TABLE identity.client_limits (
  key bytea NOT NULL,
  full_at timestamptz NOT NULL,
  CONSTRAINT client_limits_pkey PRIMARY KEY (key),
  CONSTRAINT client_limits_key_check CHECK (octet_length(key) = 32)
);

CREATE INDEX client_limits_full_at_idx ON identity.client_limits (full_at);

-- +goose Down
DROP TABLE identity.client_limits;
