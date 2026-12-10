-- The routing service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 20261210190613_routing.sql.
-- Routing: territories, the areas a workspace's technicians work on given days, and route plans, each a day's visits
-- ordered into each technician's route by the routing engine (internal/routing).
--
-- Every table is the tenant's: tenant_id leads every index, and row-level security is enabled and forced.
-- Territories are versioned, soft-deleted and fed to offline clients by changed_xact (internal/offline). A plan is
-- appended and never changed: planning again makes a new one.
CREATE TABLE routing.territories (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  name text NOT NULL,
  -- A colour to tell it apart on the map, as #rrggbb.
  color text NOT NULL DEFAULT '#2563eb',
  -- What's in it: places whose postal code is one of these, or whose point is inside area, a GeoJSON Polygon.
  postal_codes text[] NOT NULL DEFAULT '{}',
  area jsonb,
  -- The weekdays it's worked, ISO 8601's numbering (1 Monday to 7 Sunday), and by whom.
  route_days smallint[] NOT NULL DEFAULT '{}',
  technician_ids uuid[] NOT NULL DEFAULT '{}',
  -- Where its technicians start and end their day: the shop.
  depot_longitude double precision,
  depot_latitude double precision,
  version bigint NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  changed_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT territories_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT territories_name_check CHECK (char_length(name) BETWEEN 1 AND 100),
  CONSTRAINT territories_color_check CHECK (color ~ '^#[0-9a-f]{6}$'),
  CONSTRAINT territories_area_check CHECK (area IS NULL OR jsonb_typeof(area) = 'object'),
  CONSTRAINT territories_route_days_check CHECK (route_days <@ ARRAY[1, 2, 3, 4, 5, 6, 7]::smallint[]),
  CONSTRAINT territories_depot_check CHECK ((depot_longitude IS NULL) = (depot_latitude IS NULL)),
  CONSTRAINT territories_postal_codes_check CHECK (cardinality(postal_codes) <= 500),
  CONSTRAINT territories_technicians_check CHECK (cardinality(technician_ids) <= 200)
);

CREATE INDEX territories_tenant_id_name_idx ON routing.territories (tenant_id, lower(name), id);
CREATE INDEX territories_tenant_id_changed_idx ON routing.territories (tenant_id, changed_xact, id);

-- A day's plan: the visits of a day (in a territory, or all of them) ordered into each technician's route, from and
-- back to the depot within their shift, and those it couldn't place, with why. Applied, it assigned each visit to its
-- technician, its place in their day and its start (Agreements' visits). Appended, never changed.
CREATE TABLE routing.plans (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  day date NOT NULL,
  zone text NOT NULL,
  territory_id uuid,
  technician_ids uuid[] NOT NULL,
  depot_longitude double precision NOT NULL,
  depot_latitude double precision NOT NULL,
  -- The shift, as minutes after local midnight.
  shift_start integer NOT NULL,
  shift_end integer NOT NULL,
  applied boolean NOT NULL,
  -- How travel was measured: roads (the routing engine) or straight lines (none configured).
  travel text NOT NULL,
  routes jsonb NOT NULL,
  unassigned jsonb NOT NULL,
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  changed_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT plans_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT plans_travel_check CHECK (travel IN ('roads', 'straight_lines')),
  CONSTRAINT plans_shift_check CHECK (0 <= shift_start AND shift_start < shift_end AND shift_end <= 1440),
  CONSTRAINT plans_routes_check CHECK (jsonb_typeof(routes) = 'array'),
  CONSTRAINT plans_unassigned_check CHECK (jsonb_typeof(unassigned) = 'array')
);

CREATE INDEX plans_tenant_id_day_idx ON routing.plans (tenant_id, day, id);
CREATE INDEX plans_tenant_id_changed_idx ON routing.plans (tenant_id, changed_xact, id);

-- Every write moves a fed row's changed_xact to the writing transaction, so the changes feed finds it.
-- +goose StatementBegin
CREATE FUNCTION routing.touch() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.changed_xact := pg_current_xact_id();
  NEW.updated_at := now();
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER territories_touch BEFORE UPDATE ON routing.territories FOR EACH ROW EXECUTE FUNCTION routing.touch();

-- Appended means appended: no update or delete of a plan, whoever asks.
-- +goose StatementBegin
CREATE FUNCTION routing.appended() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is appended to, never changed', TG_TABLE_NAME;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER plans_appended BEFORE UPDATE OR DELETE ON routing.plans
  FOR EACH ROW EXECUTE FUNCTION routing.appended();

ALTER TABLE routing.territories ENABLE ROW LEVEL SECURITY;
ALTER TABLE routing.territories FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON routing.territories
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE routing.plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE routing.plans FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON routing.plans
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 20261210190614_idempotency_keys.sql.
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
CREATE TABLE routing.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON routing.idempotency_keys (tenant_id, created_at);

ALTER TABLE routing.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE routing.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON routing.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
