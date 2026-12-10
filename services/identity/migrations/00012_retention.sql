-- Retention (internal/retention, docs/engineering/compliance.md#retention-and-legal-hold): sessions past their expiry
-- are removed by identity's daily retention job, oldest first, by this index, rather than kept for ever.
--
-- Expand only: an index the code before this one never needs.

-- +goose Up
CREATE INDEX sessions_expires_at_idx ON identity.sessions (expires_at);

-- +goose Down
DROP INDEX identity.sessions_expires_at_idx;
