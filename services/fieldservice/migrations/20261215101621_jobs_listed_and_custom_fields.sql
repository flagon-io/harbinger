-- Jobs list through internal/filter (docs/engineering/filters.md), and take a workspace's own fields.
--
-- A job's custom values are kept on its row, in their stored forms, as every app keeps them
-- (docs/engineering/objects-and-fields.md#how-a-service-defines-its-objects); its filterable ones are in the index
-- table and its dated ones by period, internal/fields' tables in this schema (Components). And the list sorts by its
-- filterable fields with the ID last, keyset paging by (value, id): an index for each sort that hadn't one, tenant_id
-- leading, over the jobs out of the trash, as the list's base condition reads them. Status, customer and created_at
-- have theirs already.
--
-- Expand only, safe beside the code before it, which never reads the column or the indexes.

-- +goose Up
ALTER TABLE fieldservice.work_jobs ADD COLUMN custom_fields jsonb NOT NULL DEFAULT '{}';
ALTER TABLE fieldservice.work_jobs ADD CONSTRAINT work_jobs_custom_fields_check
  CHECK (jsonb_typeof(custom_fields) = 'object' AND octet_length(custom_fields::text) <= 262144) NOT VALID;
ALTER TABLE fieldservice.work_jobs VALIDATE CONSTRAINT work_jobs_custom_fields_check;

CREATE INDEX work_jobs_tenant_id_updated_at_id_idx ON fieldservice.work_jobs (tenant_id, updated_at, id)
  WHERE deleted_at IS NULL;
CREATE INDEX work_jobs_tenant_id_summary_id_idx ON fieldservice.work_jobs (tenant_id, summary, id)
  WHERE deleted_at IS NULL;
CREATE INDEX work_jobs_tenant_id_priority_id_idx ON fieldservice.work_jobs (tenant_id, priority, id)
  WHERE deleted_at IS NULL;

-- +goose Down
DROP INDEX fieldservice.work_jobs_tenant_id_priority_id_idx;
DROP INDEX fieldservice.work_jobs_tenant_id_summary_id_idx;
DROP INDEX fieldservice.work_jobs_tenant_id_updated_at_id_idx;
ALTER TABLE fieldservice.work_jobs DROP CONSTRAINT work_jobs_custom_fields_check;
ALTER TABLE fieldservice.work_jobs DROP COLUMN custom_fields;
