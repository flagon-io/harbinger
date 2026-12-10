-- The tables a service keeps for its objects' fields (internal/fields), in the service's own schema: this file runs in
-- each schema that keeps them, with that schema as its search path, so they go wherever the service's data goes.
--
-- field_values is the typed index of filterable and unique custom values: one row per value (a multi-select's one
-- per option), written in the record's own transaction, so a list filters and sorts by a custom field through an
-- index led by tenant_id, with no index made at runtime. text_value holds the first 200 characters, for sorting and
-- prefixes; value_hash the whole value's SHA-256, for equality and uniqueness.
--
-- field_periods is effective-dated fields' values, bitemporal: each period by the days it holds (valid_during,
-- closed-open, unbounded where it has no start or end) and by when it was believed (recorded_during, open while it
-- still is). A change never edits a period's value: it closes the rows it replaces and inserts their replacements.

-- +goose Up
CREATE TABLE field_values (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  object text NOT NULL,
  field text NOT NULL,
  record_id uuid NOT NULL,
  text_value text,
  number_value numeric,
  time_value timestamptz,
  value_hash bytea NOT NULL,
  unique_value boolean NOT NULL DEFAULT false,
  CONSTRAINT field_values_text_value_check CHECK (char_length(text_value) <= 200),
  CONSTRAINT field_values_value_hash_check CHECK (octet_length(value_hash) = 32)
);

CREATE INDEX field_values_text_idx ON field_values (tenant_id, object, field, text_value, record_id);
CREATE INDEX field_values_number_idx ON field_values (tenant_id, object, field, number_value, record_id)
  WHERE number_value IS NOT NULL;
CREATE INDEX field_values_time_idx ON field_values (tenant_id, object, field, time_value, record_id)
  WHERE time_value IS NOT NULL;
CREATE INDEX field_values_hash_idx ON field_values (tenant_id, object, field, value_hash);
CREATE INDEX field_values_record_idx ON field_values (tenant_id, object, record_id, field);
CREATE UNIQUE INDEX field_values_unique_idx ON field_values (tenant_id, object, field, value_hash) WHERE unique_value;

ALTER TABLE field_values ENABLE ROW LEVEL SECURITY;
ALTER TABLE field_values FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON field_values
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TABLE field_periods (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  object text NOT NULL,
  record_id uuid NOT NULL,
  field text NOT NULL,
  valid_during daterange NOT NULL,
  recorded_during tstzrange NOT NULL DEFAULT tstzrange(now(), NULL),
  value jsonb,
  kind text NOT NULL,
  recorded_by uuid,
  CONSTRAINT field_periods_valid_during_check CHECK (NOT isempty(valid_during)),
  CONSTRAINT field_periods_kind_check CHECK (kind IN ('update', 'correction'))
);

-- What's believed now about a record's field: the reads that matter, and every change.
CREATE INDEX field_periods_current_idx ON field_periods (tenant_id, object, record_id, field)
  WHERE upper_inf(recorded_during);
-- What was believed at another time, and a field's whole history.
CREATE INDEX field_periods_record_idx ON field_periods (tenant_id, object, record_id, field);

ALTER TABLE field_periods ENABLE ROW LEVEL SECURITY;
ALTER TABLE field_periods FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON field_periods
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE field_periods;
DROP TABLE field_values;
