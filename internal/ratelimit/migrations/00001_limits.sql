-- The API's general rate limit (internal/ratelimit): every operation, counted per signed-in user, else per client
-- network. One row per caller, holding when they have their whole allowance back (full_at; the generic cell rate
-- algorithm's theoretical arrival time). A row whose full_at has passed says nothing an absent one doesn't, so
-- requests delete a few as they go, and the table holds only callers within their window. The key is a SHA-256 hash
-- of the policy and the caller: no user ID or address is kept.
--
-- The platform's own schema, not a service's: it counts requests to every service alike, and keeps nothing any
-- service owns. Expand only: the code before this one never reads the table.

-- +goose Up
CREATE TABLE ratelimit.limits (
  key bytea NOT NULL,
  full_at timestamptz NOT NULL,
  CONSTRAINT limits_pkey PRIMARY KEY (key),
  CONSTRAINT limits_key_check CHECK (octet_length(key) = 32)
);

CREATE INDEX limits_full_at_idx ON ratelimit.limits (full_at);

-- +goose Down
DROP TABLE ratelimit.limits;
