-- The version a new grant accepts: an app's current one. A metadata-document client's moves with its document, back
-- to an earlier version too, which "the newest published" couldn't say, since a published version never changes.
--
-- Expand only: nothing reads it before this change's code.

-- +goose Up
ALTER TABLE apps.apps ADD COLUMN current_version_id uuid;
ALTER TABLE apps.apps ADD CONSTRAINT apps_current_version_id_fkey
  FOREIGN KEY (current_version_id) REFERENCES apps.app_versions (id);

UPDATE apps.apps SET current_version_id = '019b0a4e-0000-7000-8000-00000000a002'
WHERE id = '019b0a4e-0000-7000-8000-00000000a001';

-- +goose Down
ALTER TABLE apps.apps DROP COLUMN current_version_id;
