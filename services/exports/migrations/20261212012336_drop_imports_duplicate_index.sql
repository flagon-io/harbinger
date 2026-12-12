-- A workspace's imports, the newest first, come from the primary key read backwards: (tenant_id, id DESC) held the
-- same keys again, and every read names its workspace, so it was an index to keep up and to plan around for nothing.

-- +goose Up
DROP INDEX IF EXISTS exports.imports_tenant_id_id_idx;
