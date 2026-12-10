-- The agreements service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 20261210190611_agreements.sql.
-- Agreements: recurring commitments to a customer at a place: what's provided, how often, at what price, from when
-- until when. Each agreement makes its visits ahead over a horizon, one row per occurrence of its recurrence, keyed by
-- the agreement and the occurrence's original local time, so making them again changes nothing
-- (docs/engineering/time-place-money.md#recurrence).
--
-- Every table is the tenant's: tenant_id leads every index, and row-level security is enabled and forced. Agreements
-- and visits are versioned, soft-deleted and fed to offline clients by changed_xact (internal/offline). What a person
-- recorded at a visit is appended to visit_events and never changed.
CREATE TABLE agreements.agreements (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  -- The customer and the place served, Customers' records, by reference; their names and the place's address are
  -- copied as they stood, as a document keeps them.
  customer_id uuid,
  customer_name text NOT NULL,
  place_id uuid,
  -- An address in its country's shape (docs/engineering/time-place-money.md#addresses), and its point.
  address jsonb NOT NULL,
  longitude double precision,
  latitude double precision,
  -- What's provided: Catalog's service, by reference, its name copied.
  service_id uuid,
  service_name text NOT NULL,
  visit_duration_seconds integer NOT NULL,
  -- The recurrence, as internal/recurrence's Rule: its rule, its local anchor, its zone, exclusions and additions.
  recurrence jsonb NOT NULL,
  zone text NOT NULL,
  -- The first visit, apart from the recurrence, at its own price: a local time in zone, or none.
  initial_local timestamp,
  initial_amount bigint,
  -- The price: per visit, or per period (P1M, P3M, P1Y), in currency's minor units.
  price_amount bigint NOT NULL,
  currency char(3) NOT NULL,
  price_per text NOT NULL,
  starts_on date NOT NULL,
  ends_on date,
  -- How far ahead visits are made, in days.
  horizon_days integer NOT NULL DEFAULT 90,
  status text NOT NULL DEFAULT 'active',
  status_reason text,
  paused_until date,
  notes text NOT NULL DEFAULT '',
  created_by uuid,
  version bigint NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  changed_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT agreements_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT agreements_customer_name_check CHECK (char_length(customer_name) BETWEEN 1 AND 200),
  CONSTRAINT agreements_service_name_check CHECK (char_length(service_name) BETWEEN 1 AND 200),
  CONSTRAINT agreements_address_check CHECK (jsonb_typeof(address) = 'object'),
  CONSTRAINT agreements_recurrence_check CHECK (jsonb_typeof(recurrence) = 'object'),
  CONSTRAINT agreements_point_check CHECK ((longitude IS NULL) = (latitude IS NULL)),
  CONSTRAINT agreements_duration_check CHECK (visit_duration_seconds BETWEEN 60 AND 86400),
  CONSTRAINT agreements_price_check CHECK (price_amount >= 0 AND (initial_amount IS NULL OR initial_amount >= 0)),
  CONSTRAINT agreements_currency_check CHECK (currency ~ '^[A-Z]{3}$'),
  CONSTRAINT agreements_price_per_check CHECK (price_per IN ('visit', 'P1M', 'P3M', 'P6M', 'P1Y')),
  CONSTRAINT agreements_dates_check CHECK (ends_on IS NULL OR ends_on >= starts_on),
  CONSTRAINT agreements_horizon_check CHECK (horizon_days BETWEEN 7 AND 400),
  CONSTRAINT agreements_status_check CHECK (status IN ('active', 'paused', 'cancelled')),
  CONSTRAINT agreements_reason_check CHECK (char_length(status_reason) <= 1000),
  CONSTRAINT agreements_notes_check CHECK (char_length(notes) <= 5000)
);

CREATE INDEX agreements_tenant_id_customer_id_idx ON agreements.agreements (tenant_id, customer_id);
CREATE INDEX agreements_tenant_id_changed_idx ON agreements.agreements (tenant_id, changed_xact, id);

-- What happened to an agreement, with why: made, changed, paused, resumed, cancelled. Appended, never changed.
CREATE TABLE agreements.history (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  agreement_id uuid NOT NULL,
  kind text NOT NULL,
  reason text,
  actor_id uuid,
  at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT history_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT history_agreement_fkey FOREIGN KEY (tenant_id, agreement_id) REFERENCES agreements.agreements (tenant_id, id),
  CONSTRAINT history_kind_check CHECK (kind IN ('created', 'changed', 'paused', 'resumed', 'cancelled')),
  CONSTRAINT history_reason_check CHECK (char_length(reason) <= 1000)
);

CREATE INDEX history_tenant_id_agreement_id_idx ON agreements.history (tenant_id, agreement_id, id);

-- Visits: each occurrence of an agreement's recurrence, and its initial visit, made ahead. The occurrence (the
-- original local time) keys it with its agreement, whatever it's moved to since. Its service, address and price are
-- copied from the agreement as they stood when it was made. When Field service is installed each becomes a job in its
-- pool (job_id).
CREATE TABLE agreements.visits (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  agreement_id uuid NOT NULL,
  occurrence timestamp NOT NULL,
  kind text NOT NULL,
  -- When it's planned for: a local time in zone, and the instant derived from it in Go.
  scheduled_local timestamp NOT NULL,
  zone text NOT NULL,
  scheduled_at timestamptz NOT NULL,
  duration_seconds integer NOT NULL,
  service_name text NOT NULL,
  customer_name text NOT NULL,
  address jsonb NOT NULL,
  longitude double precision,
  latitude double precision,
  price_amount bigint,
  currency char(3) NOT NULL,
  status text NOT NULL DEFAULT 'scheduled',
  -- The member who's to do it, and its place in their day's route: Routing's to set.
  technician_id uuid,
  route_position integer,
  job_id uuid,
  started_at timestamptz,
  completed_at timestamptz,
  version bigint NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  changed_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT visits_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT visits_agreement_fkey FOREIGN KEY (tenant_id, agreement_id) REFERENCES agreements.agreements (tenant_id, id),
  CONSTRAINT visits_occurrence_key UNIQUE (tenant_id, agreement_id, occurrence),
  CONSTRAINT visits_kind_check CHECK (kind IN ('initial', 'recurring')),
  CONSTRAINT visits_status_check CHECK (status IN ('scheduled', 'in_progress', 'completed', 'skipped', 'cancelled')),
  CONSTRAINT visits_point_check CHECK ((longitude IS NULL) = (latitude IS NULL)),
  CONSTRAINT visits_duration_check CHECK (duration_seconds BETWEEN 60 AND 86400)
);

CREATE INDEX visits_tenant_id_scheduled_at_idx ON agreements.visits (tenant_id, scheduled_at, id);
CREATE INDEX visits_tenant_id_technician_idx ON agreements.visits (tenant_id, technician_id, scheduled_at);
CREATE INDEX visits_tenant_id_changed_idx ON agreements.visits (tenant_id, changed_xact, id);

-- What a person recorded at a visit: it started, it was completed or skipped, a note. Appended, never changed, with the
-- device's time and place beside the server's, so a phone's queue replayed hours later keeps when and where it was.
CREATE TABLE agreements.visit_events (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  visit_id uuid NOT NULL,
  kind text NOT NULL,
  recorded_at timestamptz NOT NULL,
  longitude double precision,
  latitude double precision,
  accuracy_meters double precision,
  received_at timestamptz NOT NULL DEFAULT now(),
  actor_id uuid,
  note text NOT NULL DEFAULT '',
  -- What kind adds: a completion's signer and signature, a skip's reason.
  data jsonb NOT NULL DEFAULT '{}',
  changed_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT visit_events_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT visit_events_visit_fkey FOREIGN KEY (tenant_id, visit_id) REFERENCES agreements.visits (tenant_id, id),
  CONSTRAINT visit_events_kind_check CHECK (kind IN ('started', 'completed', 'skipped', 'note')),
  CONSTRAINT visit_events_point_check CHECK ((longitude IS NULL) = (latitude IS NULL)),
  CONSTRAINT visit_events_note_check CHECK (char_length(note) <= 5000),
  CONSTRAINT visit_events_data_check CHECK (jsonb_typeof(data) = 'object')
);

CREATE INDEX visit_events_tenant_id_visit_id_idx ON agreements.visit_events (tenant_id, visit_id, id);
CREATE INDEX visit_events_tenant_id_changed_idx ON agreements.visit_events (tenant_id, changed_xact, id);

-- Every write moves a fed row's changed_xact to the writing transaction, so the changes feed finds it.
-- +goose StatementBegin
CREATE FUNCTION agreements.touch() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.changed_xact := pg_current_xact_id();
  NEW.updated_at := now();
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER agreements_touch BEFORE UPDATE ON agreements.agreements FOR EACH ROW EXECUTE FUNCTION agreements.touch();
CREATE TRIGGER visits_touch BEFORE UPDATE ON agreements.visits FOR EACH ROW EXECUTE FUNCTION agreements.touch();

-- Appended means appended: no update or delete of what was recorded, whoever asks.
-- +goose StatementBegin
CREATE FUNCTION agreements.appended() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is appended to, never changed', TG_TABLE_NAME;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER visit_events_appended BEFORE UPDATE OR DELETE ON agreements.visit_events
  FOR EACH ROW EXECUTE FUNCTION agreements.appended();
CREATE TRIGGER history_appended BEFORE UPDATE OR DELETE ON agreements.history
  FOR EACH ROW EXECUTE FUNCTION agreements.appended();

ALTER TABLE agreements.agreements ENABLE ROW LEVEL SECURITY;
ALTER TABLE agreements.agreements FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON agreements.agreements
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE agreements.history ENABLE ROW LEVEL SECURITY;
ALTER TABLE agreements.history FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON agreements.history
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE agreements.visits ENABLE ROW LEVEL SECURITY;
ALTER TABLE agreements.visits FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON agreements.visits
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE agreements.visit_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE agreements.visit_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON agreements.visit_events
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 20261210190612_idempotency_keys.sql.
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
CREATE TABLE agreements.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON agreements.idempotency_keys (tenant_id, created_at);

ALTER TABLE agreements.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE agreements.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON agreements.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
