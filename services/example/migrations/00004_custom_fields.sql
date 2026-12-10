-- A note's custom values (docs/engineering/objects-and-fields.md#where-values-live): the workspace's fields on
-- example.note, by key, in their stored forms, validated against their definitions on every write. Filterable and
-- unique ones are in the index table, and dated ones by period, both internal/fields' tables in this schema.
--
-- Expand only, safe beside the code before it: a constant default adds the column without rewriting the table, and
-- that code names its columns, so it never reads it and its inserts take the default.

-- +goose Up
ALTER TABLE example.notes ADD COLUMN custom_fields jsonb NOT NULL DEFAULT '{}';
ALTER TABLE example.notes ADD CONSTRAINT notes_custom_fields_check
  CHECK (jsonb_typeof(custom_fields) = 'object' AND octet_length(custom_fields::text) <= 262144) NOT VALID;
ALTER TABLE example.notes VALIDATE CONSTRAINT notes_custom_fields_check;

-- +goose Down
ALTER TABLE example.notes DROP COLUMN custom_fields;
