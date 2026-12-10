-- What a person acted through, and the operation they acted by (docs/engineering/assistant.md#actions): an entry made
-- by an action the assistant took for someone says so, and names the API operation it called.
--
-- Expand only: columns with defaults the code before this one never writes or reads.

-- +goose Up
-- 'assistant' when the assistant took the action for the person who acted; '' for anything else.
ALTER TABLE securitylog.user_events ADD COLUMN via text NOT NULL DEFAULT '',
  ADD CONSTRAINT user_events_via_check CHECK (via IN ('', 'assistant'));
ALTER TABLE securitylog.workspace_events ADD COLUMN via text NOT NULL DEFAULT '',
  ADD CONSTRAINT workspace_events_via_check CHECK (via IN ('', 'assistant'));

-- The API operation the action was, by its ID (create-webhook), where the entry records a call of one; '' for none.
ALTER TABLE securitylog.user_events ADD COLUMN operation text NOT NULL DEFAULT '',
  ADD CONSTRAINT user_events_operation_check CHECK (operation ~ '^([a-z][a-z0-9]*(-[a-z0-9]+)*)?$');
ALTER TABLE securitylog.workspace_events ADD COLUMN operation text NOT NULL DEFAULT '',
  ADD CONSTRAINT workspace_events_operation_check CHECK (operation ~ '^([a-z][a-z0-9]*(-[a-z0-9]+)*)?$');

-- +goose Down
ALTER TABLE securitylog.workspace_events DROP COLUMN operation;
ALTER TABLE securitylog.user_events DROP COLUMN operation;
ALTER TABLE securitylog.workspace_events DROP COLUMN via;
ALTER TABLE securitylog.user_events DROP COLUMN via;
