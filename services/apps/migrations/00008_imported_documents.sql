-- Whether a metadata-document client's record is a copy an operator imported (harbinger import-client-document),
-- not one we fetched: for a client whose host refuses our servers even on first contact. It stands in only while a
-- live fetch is refused or fails, with no time limit, and a live fetch that succeeds replaces it
-- (apps.md#importing-a-document).
--
-- Expand only: nothing reads it before this change's code, and its default is what every record so far is.

-- +goose Up
ALTER TABLE apps.clients ADD COLUMN metadata_imported boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE apps.clients DROP COLUMN metadata_imported;
