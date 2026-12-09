-- When a metadata-document client's refresh last failed for a reason that says nothing about the client: its host
-- refused us or didn't answer. Its last good document stands in meanwhile, for a while (apps.md#fetching-a-document),
-- and its host is asked again no sooner than a minute later.
--
-- Expand only: nothing reads it before this change's code.

-- +goose Up
ALTER TABLE apps.clients ADD COLUMN metadata_attempted_at timestamptz;

-- +goose Down
ALTER TABLE apps.clients DROP COLUMN metadata_attempted_at;
