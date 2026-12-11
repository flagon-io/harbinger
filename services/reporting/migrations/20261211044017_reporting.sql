-- Reporting's read models and dashboards. The read models are built from other services' public events alone
-- (services/reporting/follow.go), never their tables: each row keeps the version of the event that wrote it, and an
-- older or repeated event changes nothing, so replaying a log rebuilds the same rows. Dashboards are a workspace's
-- and its members' sets of report cards, offline-ready (docs/engineering/architecture.md#offline-ready-writes).

-- +goose Up

-- Visits: an agreement's visits and Field service's jobs, one row each, by where they come from (source). The day a
-- visit counts on, business_on, is assigned once, here: its planned local day in its own zone for an agreement's
-- visit, the day it was done (or made, until then) for a job.
CREATE TABLE reporting.visits (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  source text NOT NULL,
  id uuid NOT NULL,
  version bigint NOT NULL,
  agreement_id uuid,
  job_id uuid,
  customer_id uuid,
  customer_name text NOT NULL,
  service_name text NOT NULL,
  technician_id uuid,
  technician_kind text,
  status text NOT NULL,
  status_reason text,
  scheduled_at timestamptz,
  business_on date NOT NULL,
  completed_at timestamptz,
  amount bigint,
  currency text NOT NULL DEFAULT '',
  deleted boolean NOT NULL DEFAULT false,
  CONSTRAINT visits_pkey PRIMARY KEY (tenant_id, source, id),
  CONSTRAINT visits_source_check CHECK (source IN ('agreement', 'job')),
  CONSTRAINT visits_status_check CHECK (status IN ('scheduled', 'in_progress', 'completed', 'skipped', 'cancelled')),
  CONSTRAINT visits_technician_kind_check CHECK (technician_kind IN ('user', 'resource'))
);

CREATE INDEX visits_tenant_id_business_on_idx ON reporting.visits (tenant_id, business_on);
CREATE INDEX visits_tenant_id_job_id_idx ON reporting.visits (tenant_id, job_id) WHERE job_id IS NOT NULL;

-- Agreements, as they stand, and each version's status beside when it took effect: what was active on any day.
CREATE TABLE reporting.agreements (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL,
  version bigint NOT NULL,
  customer_id uuid,
  customer_name text NOT NULL,
  service_name text NOT NULL,
  status text NOT NULL,
  status_reason text,
  price_amount bigint NOT NULL,
  currency text NOT NULL,
  price_per text NOT NULL,
  annual_amount bigint NOT NULL,
  starts_on date NOT NULL,
  ends_on date,
  created_at timestamptz NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT agreements_pkey PRIMARY KEY (tenant_id, id)
);

CREATE TABLE reporting.agreement_statuses (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  agreement_id uuid NOT NULL,
  version bigint NOT NULL,
  status text NOT NULL,
  reason text,
  at timestamptz NOT NULL,
  CONSTRAINT agreement_statuses_pkey PRIMARY KEY (tenant_id, agreement_id, version)
);

-- Route plans: each technician's route in each plan, the newest applied plan for a day being the day's.
CREATE TABLE reporting.route_plans (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL,
  day date NOT NULL,
  zone text NOT NULL,
  applied boolean NOT NULL,
  created_at timestamptz NOT NULL,
  CONSTRAINT route_plans_pkey PRIMARY KEY (tenant_id, id)
);

CREATE INDEX route_plans_tenant_id_day_idx ON reporting.route_plans (tenant_id, day);

CREATE TABLE reporting.route_plan_routes (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  plan_id uuid NOT NULL,
  technician_id uuid NOT NULL,
  planned_stops integer NOT NULL,
  travel_seconds bigint NOT NULL,
  distance_meters bigint NOT NULL,
  service_seconds bigint NOT NULL,
  CONSTRAINT route_plan_routes_pkey PRIMARY KEY (tenant_id, plan_id, technician_id)
);

-- Products applied, from application records: a record corrected is replaced by its correction.
CREATE TABLE reporting.applications (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL,
  corrects_id uuid,
  product_name text NOT NULL,
  amount_value numeric NOT NULL,
  amount_unit text NOT NULL,
  applied_at timestamptz NOT NULL,
  business_on date NOT NULL,
  applicator_id uuid,
  customer_id uuid,
  CONSTRAINT applications_pkey PRIMARY KEY (tenant_id, id)
);

CREATE INDEX applications_tenant_id_business_on_idx ON reporting.applications (tenant_id, business_on);
CREATE INDEX applications_tenant_id_corrects_id_idx ON reporting.applications (tenant_id, corrects_id)
  WHERE corrects_id IS NOT NULL;

-- Dashboards: the workspace's default (owner_id null, one a workspace) and each member's own. Cards are a list,
-- replaced whole by a write: a dashboard is merged as one record.
CREATE TABLE reporting.dashboards (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL,
  name text NOT NULL,
  is_default boolean NOT NULL DEFAULT false,
  owner_id uuid,
  cards jsonb NOT NULL DEFAULT '[]',
  version bigint NOT NULL DEFAULT 1,
  create_digest bytea,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  changed_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT dashboards_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT dashboards_name_check CHECK (char_length(name) BETWEEN 1 AND 100),
  CONSTRAINT dashboards_cards_check CHECK (jsonb_typeof(cards) = 'array'),
  CONSTRAINT dashboards_default_check CHECK (NOT is_default OR owner_id IS NULL)
);

CREATE UNIQUE INDEX dashboards_tenant_id_default_idx ON reporting.dashboards (tenant_id) WHERE is_default;
CREATE INDEX dashboards_tenant_id_owner_id_idx ON reporting.dashboards (tenant_id, owner_id);
CREATE INDEX dashboards_tenant_id_changed_idx ON reporting.dashboards (tenant_id, changed_xact, id);

-- +goose StatementBegin
CREATE FUNCTION reporting.touch() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.changed_xact := pg_current_xact_id();
  NEW.updated_at := now();
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER dashboards_touch BEFORE UPDATE ON reporting.dashboards
  FOR EACH ROW EXECUTE FUNCTION reporting.touch();

-- Idempotency keys (internal/idempotency), the tenant's as every answer is.
CREATE TABLE reporting.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON reporting.idempotency_keys (tenant_id, created_at);

ALTER TABLE reporting.visits ENABLE ROW LEVEL SECURITY;
ALTER TABLE reporting.visits FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON reporting.visits
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE reporting.agreements ENABLE ROW LEVEL SECURITY;
ALTER TABLE reporting.agreements FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON reporting.agreements
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE reporting.agreement_statuses ENABLE ROW LEVEL SECURITY;
ALTER TABLE reporting.agreement_statuses FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON reporting.agreement_statuses
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE reporting.route_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE reporting.route_plans FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON reporting.route_plans
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE reporting.route_plan_routes ENABLE ROW LEVEL SECURITY;
ALTER TABLE reporting.route_plan_routes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON reporting.route_plan_routes
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE reporting.applications ENABLE ROW LEVEL SECURITY;
ALTER TABLE reporting.applications FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON reporting.applications
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE reporting.dashboards ENABLE ROW LEVEL SECURITY;
ALTER TABLE reporting.dashboards FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON reporting.dashboards
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE reporting.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE reporting.idempotency_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON reporting.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE reporting.idempotency_keys;
DROP TABLE reporting.dashboards;
DROP FUNCTION reporting.touch();
DROP TABLE reporting.applications;
DROP TABLE reporting.route_plan_routes;
DROP TABLE reporting.route_plans;
DROP TABLE reporting.agreement_statuses;
DROP TABLE reporting.agreements;
DROP TABLE reporting.visits;
