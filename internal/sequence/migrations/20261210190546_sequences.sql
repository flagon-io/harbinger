-- The counters records' numbers are taken from (internal/sequence), in the service's own schema: this file runs in each
-- schema that keeps them, with that schema as its search path. One row per series: an object's, or an object's in one
-- period when its format names the year or the month. next is the number the series gives out next.

-- +goose Up
CREATE TABLE sequences (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  key text NOT NULL,
  next bigint NOT NULL DEFAULT 1,
  CONSTRAINT sequences_pkey PRIMARY KEY (tenant_id, key),
  CONSTRAINT sequences_key_check CHECK (char_length(key) BETWEEN 1 AND 200),
  CONSTRAINT sequences_next_check CHECK (next >= 1)
);

ALTER TABLE sequences ENABLE ROW LEVEL SECURITY;
ALTER TABLE sequences FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sequences
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE sequences;
