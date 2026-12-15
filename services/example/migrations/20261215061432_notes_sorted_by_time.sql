-- Notes' list sorts and filters by when a note was made and last changed (internal/filter's created_at and
-- updated_at): an index for each, tenant_id leading, the ID last, as the list's keyset pages by (value, id).
--
-- Expand only, safe beside the code before it, which never reads them.

-- +goose Up
CREATE INDEX notes_tenant_id_created_at_id_idx ON example.notes (tenant_id, created_at, id);
CREATE INDEX notes_tenant_id_updated_at_id_idx ON example.notes (tenant_id, updated_at, id);

-- +goose Down
DROP INDEX example.notes_tenant_id_updated_at_id_idx;
DROP INDEX example.notes_tenant_id_created_at_id_idx;
