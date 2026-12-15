-- A custom object's list sorts and filters by when a record was made and last changed (internal/filter's created_at
-- and updated_at): an index for each, tenant_id and the object leading, the ID last, as the list's keyset pages by
-- (value, id) within one object's records.
--
-- Expand only, safe beside the code before it, which never reads them.

-- +goose Up
CREATE INDEX records_tenant_id_object_created_at_id_idx ON records.records (tenant_id, object, created_at, id);
CREATE INDEX records_tenant_id_object_updated_at_id_idx ON records.records (tenant_id, object, updated_at, id);

-- +goose Down
DROP INDEX records.records_tenant_id_object_updated_at_id_idx;
DROP INDEX records.records_tenant_id_object_created_at_id_idx;
