-- Two more of an application record's snapshot: the job it was applied at, by reference only (a field service job,
-- beside or instead of an agreements visit), and where at the place it was applied (the perimeter, the kitchen), as
-- precisely as a jurisdiction asks for, to return to the spot. A jurisdiction may require either.
--
-- Expand only: the code before this one never reads them, and records keep being appended, never changed.

-- +goose Up
ALTER TABLE applicationrecords.records
  ADD COLUMN job_id uuid,
  ADD COLUMN location text NOT NULL DEFAULT '',
  ADD CONSTRAINT records_location_check CHECK (char_length(location) <= 500);

-- The office's list narrows records by who applied them and what was applied, newest first, and finds a job's.
CREATE INDEX records_tenant_id_applicator_id_idx ON applicationrecords.records (tenant_id, applicator_id, id)
  WHERE applicator_id IS NOT NULL;
CREATE INDEX records_tenant_id_product_item_id_idx ON applicationrecords.records (tenant_id, product_item_id, id)
  WHERE product_item_id IS NOT NULL;
CREATE INDEX records_tenant_id_job_id_idx ON applicationrecords.records (tenant_id, job_id, id)
  WHERE job_id IS NOT NULL;
