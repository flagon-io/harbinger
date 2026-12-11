-- Places' addresses (docs/engineering/places.md): one row per place in a workspace, keyed by its match key, which
-- every use of the place (a customer's place, a site) shares; and what each provider answered for one, as
-- observations, each with how long its license lets us keep it.
--
-- New: nothing reads these tables before this.

-- +goose Up

-- An address: the country, lines, unit and levels as first entered (ours to keep for good), and beside them what
-- geocoding and validation made of it: the provider's place reference, its standardized form under its license, the
-- stored point with its precision and source (only from a source we may keep and build on), the IANA zone at the
-- point, and the jurisdictions whose boundaries contain it, apart from the postal locality.
CREATE TABLE places.addresses (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  -- The country, lines and unit normalized (internal/geo.MatchKey): one row per place in the workspace.
  match_key text NOT NULL,
  country char(2) NOT NULL,
  lines text[] NOT NULL,
  unit text,
  dependent_locality text,
  locality text,
  region text,
  postal_code text,
  sorting_code text,
  -- The provider's reference to the place, kept for good, and when it was last confirmed (refreshed yearly).
  place_ref text,
  place_ref_source text,
  place_checked_at timestamptz,
  -- The provider's standardized form, kept no longer than its license allows (standardized_until).
  standardized jsonb,
  standardized_source text,
  standardized_until timestamptz,
  validation text NOT NULL DEFAULT 'unvalidated',
  deliverability text,
  validated_at timestamptz,
  -- The stored point: WGS 84 degrees, its precision and its source, and when it was geocoded (null until the job
  -- reaches it, a state readers handle).
  latitude double precision,
  longitude double precision,
  precision text,
  source text,
  geocoded_at timestamptz,
  -- The IANA zone at the point.
  zone text,
  -- The administrative areas whose boundaries contain the point: country, region, county, municipality.
  jurisdiction jsonb,
  version integer NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  created_by uuid,
  updated_by uuid,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT addresses_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT addresses_match_key_key UNIQUE (tenant_id, match_key),
  CONSTRAINT addresses_country_check CHECK (country ~ '^[A-Z]{2}$'),
  CONSTRAINT addresses_lines_check CHECK (cardinality(lines) BETWEEN 1 AND 5),
  CONSTRAINT addresses_validation_check CHECK (validation IN
    ('unvalidated', 'validated', 'needs_review', 'customer_asserted', 'overridden')),
  CONSTRAINT addresses_deliverability_check CHECK (deliverability IS NULL OR deliverability IN
    ('confirmed', 'unit_unknown', 'unit_missing', 'not_confirmed')),
  CONSTRAINT addresses_point_check CHECK ((latitude IS NULL) = (longitude IS NULL)
    AND (latitude IS NULL) = (precision IS NULL) AND (latitude IS NULL) = (source IS NULL)
    AND (latitude IS NULL OR (latitude BETWEEN -90 AND 90 AND longitude BETWEEN -180 AND 180))),
  CONSTRAINT addresses_precision_check CHECK (precision IS NULL OR precision IN
    ('rooftop', 'parcel', 'street', 'locality', 'postal_code')),
  CONSTRAINT addresses_version_check CHECK (version >= 1)
);
-- Points in a box: the workspace, then latitude's range, then longitude's, before the exact test (the radius, the
-- polygon). PostGIS's GiST index replaces it when the environments' Postgres offers PostGIS.
CREATE INDEX addresses_tenant_id_point_idx ON places.addresses (tenant_id, latitude, longitude)
  WHERE latitude IS NOT NULL;
CREATE INDEX addresses_tenant_id_change_xid_idx ON places.addresses (tenant_id, change_xid, id);
-- The rolling refreshes: the oldest place references, and the oldest asserted and to-review addresses.
CREATE INDEX addresses_tenant_id_place_checked_at_idx ON places.addresses (tenant_id, place_checked_at)
  WHERE place_ref IS NOT NULL;
CREATE INDEX addresses_tenant_id_recheck_idx ON places.addresses (tenant_id, validated_at NULLS FIRST)
  WHERE validation IN ('customer_asserted', 'needs_review', 'unvalidated');
CREATE INDEX addresses_tenant_id_standardized_until_idx ON places.addresses (tenant_id, standardized_until)
  WHERE standardized_until IS NOT NULL;

ALTER TABLE places.addresses ENABLE ROW LEVEL SECURITY;
ALTER TABLE places.addresses FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON places.addresses
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- What each source answered for an address, as an observation, never overwritten: the point, its precision, the
-- provider's reference and its form of the address, and until when its license lets us keep them (null: for good, or
-- the contract's term). keepable says whether its point may be the address's stored point, which areas, routing and
-- reports build on. A person's pin is one too, source person_pin.
CREATE TABLE places.geocodes (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  address_id uuid NOT NULL,
  source text NOT NULL,
  latitude double precision NOT NULL,
  longitude double precision NOT NULL,
  precision text NOT NULL,
  place_ref text,
  standardized jsonb,
  keepable boolean NOT NULL,
  keep_until timestamptz,
  fetched_at timestamptz NOT NULL DEFAULT now(),
  created_by uuid,
  CONSTRAINT geocodes_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT geocodes_address_id_fkey FOREIGN KEY (tenant_id, address_id) REFERENCES places.addresses (tenant_id, id),
  CONSTRAINT geocodes_point_check CHECK (latitude BETWEEN -90 AND 90 AND longitude BETWEEN -180 AND 180),
  CONSTRAINT geocodes_precision_check CHECK (precision IN ('rooftop', 'parcel', 'street', 'locality', 'postal_code')),
  CONSTRAINT geocodes_keep_check CHECK (keep_until IS NULL OR NOT keepable)
);
CREATE INDEX geocodes_tenant_id_address_id_idx ON places.geocodes (tenant_id, address_id, id);
CREATE INDEX geocodes_tenant_id_keep_until_idx ON places.geocodes (tenant_id, keep_until) WHERE keep_until IS NOT NULL;

ALTER TABLE places.geocodes ENABLE ROW LEVEL SECURITY;
ALTER TABLE places.geocodes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON places.geocodes
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Idempotency keys (internal/idempotency), as every service whose writes are a tenant's keeps them.
CREATE TABLE places.idempotency_keys (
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
CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON places.idempotency_keys (tenant_id, created_at);

ALTER TABLE places.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE places.idempotency_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON places.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
