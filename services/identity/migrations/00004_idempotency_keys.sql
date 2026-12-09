-- Idempotency keys (internal/idempotency): a POST's key, claimed in the transaction of its write, and once it has
-- answered, its answer, for a retry with the same key to get again rather than run twice. Kept for 24 hours, cleared a
-- few at a time as keys are claimed. The key is a SHA-256 of the caller's scope and their key, and the fingerprint one
-- of their key and their request: neither the key nor a body (which may hold a password) is kept.
--
-- No tenant_id: what it guards belongs to no tenant yet. A service whose writes are a tenant's copies
-- services/example's instead, whose rows are under row-level security.
--
-- Expand only: the code before this one never reads the table.

-- +goose Up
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

-- +goose Down
DROP TABLE identity.idempotency_keys;
