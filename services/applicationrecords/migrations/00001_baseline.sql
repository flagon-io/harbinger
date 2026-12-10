-- The applicationrecords service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 20261210190615_application_records.sql.
-- Application records: a regulated product applied at a place, kept as regulators require. Each record is a snapshot
-- of everything as it was when the application was done (the product, the amounts, the weather, who applied it, for
-- whom and where), copied in and never looked up again. Records are appended and never changed or deleted, whoever
-- asks: a correction is a new record naming the one it corrects (corrects_id).
--
-- Jurisdictions are data, the workspace's own: what a record must hold there (required_fields) and how long it's kept
-- (retention_years). They're mergeable records: versioned, soft-deleted and fed to offline clients by changed_xact
-- (docs/engineering/architecture.md#offline-ready-writes).
--
-- Every table is the tenant's: tenant_id leads every key and index, so an ID is unique in its workspace alone, and
-- row-level security is enabled and forced.
CREATE TABLE applicationrecords.jurisdictions (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  -- What records name it by, such as US-DE: a region's ISO 3166-2 code, or any code the workspace uses.
  code text NOT NULL,
  name text NOT NULL,
  -- The snapshot's fields a record must have here, by their names in the API (product.registration_number).
  required_fields text[] NOT NULL DEFAULT '{}',
  retention_years integer NOT NULL,
  version integer NOT NULL DEFAULT 1,
  -- The create's fingerprint (httpapi.CreateDigest), to tell the same create sent again from another naming its ID.
  create_digest bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  changed_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT jurisdictions_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT jurisdictions_code_check CHECK (code ~ '^[A-Z0-9]+(-[A-Z0-9]+)*$' AND char_length(code) <= 20),
  CONSTRAINT jurisdictions_name_check CHECK (char_length(name) BETWEEN 1 AND 200),
  CONSTRAINT jurisdictions_required_fields_check CHECK (cardinality(required_fields) <= 50),
  CONSTRAINT jurisdictions_retention_check CHECK (retention_years BETWEEN 1 AND 100)
);

-- One live jurisdiction a code: a deleted one's code is free again.
CREATE UNIQUE INDEX jurisdictions_tenant_id_code_key ON applicationrecords.jurisdictions (tenant_id, code)
  WHERE deleted_at IS NULL;
CREATE INDEX jurisdictions_tenant_id_changed_idx ON applicationrecords.jurisdictions (tenant_id, changed_xact, id);

-- +goose StatementBegin
CREATE FUNCTION applicationrecords.touch() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.changed_xact := pg_current_xact_id();
  NEW.updated_at := now();
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER jurisdictions_touch BEFORE UPDATE ON applicationrecords.jurisdictions
  FOR EACH ROW EXECUTE FUNCTION applicationrecords.touch();

CREATE TABLE applicationrecords.records (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  -- The record this one corrects, in the same workspace (the foreign key carries tenant_id), or none.
  corrects_id uuid,
  -- The jurisdiction's code as the record named it: the jurisdiction's rules were checked when it was made.
  jurisdiction text NOT NULL,
  -- The product, Catalog's item by reference (product_item_id), with what identifies it copied.
  product_item_id uuid,
  product_name text NOT NULL,
  product_registration_number text NOT NULL DEFAULT '',
  product_active_ingredient text NOT NULL DEFAULT '',
  -- Quantities are decimals as written (a value and its unit), kept as the text that was given: never rounded.
  amount_value text NOT NULL,
  amount_unit text NOT NULL,
  rate_value text,
  rate_unit text,
  area_value text,
  area_unit text,
  target text NOT NULL DEFAULT '',
  method text NOT NULL DEFAULT '',
  temperature_value text,
  temperature_unit text,
  wind_speed_value text,
  wind_speed_unit text,
  wind_direction text NOT NULL DEFAULT '',
  weather_conditions text NOT NULL DEFAULT '',
  -- When it was applied, an instant, and the zone it was applied in.
  applied_at timestamptz NOT NULL,
  zone text NOT NULL,
  -- Who applied it: the member by reference, and their name and license as they stood.
  applicator_id uuid,
  applicator_name text NOT NULL,
  applicator_license text NOT NULL DEFAULT '',
  customer_id uuid,
  customer_name text NOT NULL DEFAULT '',
  place_id uuid,
  -- An address in its country's shape (docs/engineering/time-place-money.md#addresses), or none, and its point.
  address jsonb,
  longitude double precision,
  latitude double precision,
  -- The agreements' visit it was applied at, by reference only.
  visit_id uuid,
  notes text NOT NULL DEFAULT '',
  -- When and where the device recorded it, beside when the server received it.
  recorded_at timestamptz NOT NULL,
  recorded_longitude double precision,
  recorded_latitude double precision,
  recorded_accuracy_meters double precision,
  received_at timestamptz NOT NULL DEFAULT now(),
  created_by uuid,
  create_digest bytea NOT NULL,
  changed_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT records_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT records_corrects_fkey FOREIGN KEY (tenant_id, corrects_id)
    REFERENCES applicationrecords.records (tenant_id, id),
  CONSTRAINT records_corrects_self_check CHECK (corrects_id IS DISTINCT FROM id),
  CONSTRAINT records_jurisdiction_check CHECK (char_length(jurisdiction) BETWEEN 1 AND 20),
  CONSTRAINT records_product_name_check CHECK (char_length(product_name) BETWEEN 1 AND 200),
  CONSTRAINT records_product_check CHECK (char_length(product_registration_number) <= 100
    AND char_length(product_active_ingredient) <= 500),
  CONSTRAINT records_amount_check CHECK (amount_value ~ '^[0-9]{1,12}(\.[0-9]{1,6})?$'
    AND char_length(amount_unit) BETWEEN 1 AND 30),
  CONSTRAINT records_rate_check CHECK ((rate_value IS NULL) = (rate_unit IS NULL)
    AND (rate_value IS NULL OR rate_value ~ '^[0-9]{1,12}(\.[0-9]{1,6})?$' AND char_length(rate_unit) BETWEEN 1 AND 30)),
  CONSTRAINT records_area_check CHECK ((area_value IS NULL) = (area_unit IS NULL)
    AND (area_value IS NULL OR area_value ~ '^[0-9]{1,12}(\.[0-9]{1,6})?$' AND char_length(area_unit) BETWEEN 1 AND 30)),
  CONSTRAINT records_temperature_check CHECK ((temperature_value IS NULL) = (temperature_unit IS NULL)
    AND (temperature_value IS NULL OR temperature_value ~ '^-?[0-9]{1,3}(\.[0-9]{1,2})?$'
      AND temperature_unit IN ('C', 'F'))),
  CONSTRAINT records_wind_speed_check CHECK ((wind_speed_value IS NULL) = (wind_speed_unit IS NULL)
    AND (wind_speed_value IS NULL OR wind_speed_value ~ '^[0-9]{1,3}(\.[0-9]{1,2})?$'
      AND wind_speed_unit IN ('mph', 'km/h', 'm/s', 'kn'))),
  CONSTRAINT records_texts_check CHECK (char_length(target) <= 500 AND char_length(method) <= 200
    AND char_length(wind_direction) <= 20 AND char_length(weather_conditions) <= 500
    AND char_length(applicator_license) <= 100 AND char_length(customer_name) <= 200
    AND char_length(notes) <= 5000),
  CONSTRAINT records_applicator_name_check CHECK (char_length(applicator_name) BETWEEN 1 AND 200),
  CONSTRAINT records_address_check CHECK (address IS NULL OR jsonb_typeof(address) = 'object'),
  CONSTRAINT records_point_check CHECK ((longitude IS NULL) = (latitude IS NULL)),
  CONSTRAINT records_recorded_point_check CHECK ((recorded_longitude IS NULL) = (recorded_latitude IS NULL))
);

-- A chain's latest is a record nothing corrects: this finds what corrects one.
CREATE INDEX records_tenant_id_corrects_id_idx ON applicationrecords.records (tenant_id, corrects_id)
  WHERE corrects_id IS NOT NULL;
CREATE INDEX records_tenant_id_jurisdiction_applied_idx
  ON applicationrecords.records (tenant_id, jurisdiction, applied_at, id);
CREATE INDEX records_tenant_id_changed_idx ON applicationrecords.records (tenant_id, changed_xact, id);

-- Appended means appended: no update or delete of a record, whoever asks.
-- +goose StatementBegin
CREATE FUNCTION applicationrecords.appended() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is appended to, never changed', TG_TABLE_NAME;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER records_appended BEFORE UPDATE OR DELETE ON applicationrecords.records
  FOR EACH ROW EXECUTE FUNCTION applicationrecords.appended();
-- A row-level trigger doesn't fire for TRUNCATE: a statement-level one does.
CREATE TRIGGER records_not_truncated BEFORE TRUNCATE ON applicationrecords.records
  FOR EACH STATEMENT EXECUTE FUNCTION applicationrecords.appended();

ALTER TABLE applicationrecords.jurisdictions ENABLE ROW LEVEL SECURITY;
ALTER TABLE applicationrecords.jurisdictions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON applicationrecords.jurisdictions
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE applicationrecords.records ENABLE ROW LEVEL SECURITY;
ALTER TABLE applicationrecords.records FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON applicationrecords.records
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 20261210190616_idempotency_keys.sql.
-- Idempotency keys (internal/idempotency): a POST's key, claimed in the transaction of its write, and once it has
-- answered, its answer, for a retry with the same key to get again rather than run twice. Kept for 24 hours, cleared a
-- few at a time as keys are claimed. The key is a SHA-256 of the caller's scope and their key, and the fingerprint one
-- of their key and their request: neither the key nor a body is kept.
--
-- An answer is the tenant's data, so the rows are the tenant's, isolated as every tenant-owned table's are: tenant_id
-- leading every index, and row-level security enabled and forced. Copy this for a service whose writes are a
-- tenant's; one whose writes belong to no tenant yet (a sign-up, a new workspace) drops tenant_id and the policy, as
-- services/tenants' does. Either way the primary key is idempotency_keys_pkey, which a claim names.
--
-- Expand only: the code before this one never reads the table.
CREATE TABLE applicationrecords.idempotency_keys (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  key bytea NOT NULL,
  fingerprint bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz,
  status smallint,
  headers jsonb,
  body bytea,
  CONSTRAINT idempotency_keys_pkey PRIMARY KEY (tenant_id, key),
  CONSTRAINT idempotency_keys_key_check CHECK (octet_length(key) = 32),
  CONSTRAINT idempotency_keys_fingerprint_check CHECK (octet_length(fingerprint) = 32)
);

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON applicationrecords.idempotency_keys (tenant_id, created_at);

ALTER TABLE applicationrecords.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE applicationrecords.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON applicationrecords.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
