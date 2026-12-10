-- What an entry records beyond who acted and the IDs of what they did it to: names and values that say what changed,
-- such as an app's upgrade's versions and the scopes it added. Never personal data, a token or an address.
--
-- Expand only: a column with a constant default, which the code before this one never writes or reads.

-- +goose Up
ALTER TABLE securitylog.user_events
  ADD COLUMN details jsonb NOT NULL DEFAULT '{}',
  ADD CONSTRAINT user_events_details_check CHECK (jsonb_typeof(details) = 'object');
ALTER TABLE securitylog.workspace_events
  ADD COLUMN details jsonb NOT NULL DEFAULT '{}',
  ADD CONSTRAINT workspace_events_details_check CHECK (jsonb_typeof(details) = 'object');

-- +goose Down
ALTER TABLE securitylog.workspace_events DROP COLUMN details;
ALTER TABLE securitylog.user_events DROP COLUMN details;
