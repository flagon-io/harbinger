-- The fieldservice service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 20261210190342_jobs.sql.
-- Jobs: work done for a customer at one of its places, priced from the catalog, and assigned to a technician with a
-- visit booked on their schedule. The customer and the place are the Customers app's, the items the Catalog's, and the
-- technician and the visit Scheduling's: each is a reference here, never a foreign key, and what a work order must
-- keep as it was (the customer's name, the address, each line's name and price) is copied when it's set.
--
-- Every row follows offline-ready writes (docs/engineering/architecture.md#offline-ready-writes): the ID may be the
-- client's, unique in its workspace; version bumps with each change; a delete is a tombstone; and change_xid, the
-- transaction that last wrote the row, orders the changes feed. A status change is append-only: it records when the
-- server took it and, beside it, when the technician's device says it happened.
CREATE TABLE fieldservice.work_jobs (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  summary text NOT NULL,
  notes text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'new',
  -- The customer and the place (Customers'), and what they were when last set.
  customer_id uuid NOT NULL,
  customer_name text NOT NULL,
  place_id uuid NOT NULL,
  place_label text NOT NULL DEFAULT '',
  -- The address as entered (docs/engineering/time-place-money.md#addresses), copied from the place.
  address jsonb NOT NULL,
  -- The technician (a resource in Scheduling) and the visit booked on their schedule.
  resource_id uuid,
  booking_id uuid,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  deleted_at timestamptz,
  create_digest bytea,
  created_by uuid,
  updated_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT work_jobs_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT work_jobs_summary_check CHECK (char_length(summary) BETWEEN 1 AND 200),
  CONSTRAINT work_jobs_notes_check CHECK (char_length(notes) <= 10000),
  CONSTRAINT work_jobs_status_check CHECK (status IN ('new', 'scheduled', 'in_progress', 'done', 'cancelled')),
  CONSTRAINT work_jobs_customer_name_check CHECK (char_length(customer_name) <= 300),
  CONSTRAINT work_jobs_place_label_check CHECK (char_length(place_label) <= 200),
  CONSTRAINT work_jobs_address_check CHECK (jsonb_typeof(address) = 'object'),
  CONSTRAINT work_jobs_version_check CHECK (version >= 1)
);

CREATE INDEX work_jobs_tenant_id_created_at_idx ON fieldservice.work_jobs (tenant_id, created_at DESC, id DESC)
  WHERE deleted_at IS NULL;
CREATE INDEX work_jobs_tenant_id_status_idx ON fieldservice.work_jobs (tenant_id, status) WHERE deleted_at IS NULL;
CREATE INDEX work_jobs_tenant_id_customer_id_idx ON fieldservice.work_jobs (tenant_id, customer_id) WHERE deleted_at IS NULL;
CREATE INDEX work_jobs_tenant_id_resource_id_idx ON fieldservice.work_jobs (tenant_id, resource_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX work_jobs_tenant_id_booking_id_idx ON fieldservice.work_jobs (tenant_id, booking_id)
  WHERE booking_id IS NOT NULL;
CREATE INDEX work_jobs_tenant_id_change_xid_idx ON fieldservice.work_jobs (tenant_id, change_xid, id);

ALTER TABLE fieldservice.work_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE fieldservice.work_jobs FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON fieldservice.work_jobs
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A job's lines: what it sells, from the catalog, each priced when it's added and kept at that price. Invoicing bills
-- a done job's lines.
CREATE TABLE fieldservice.job_lines (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  job_id uuid NOT NULL,
  position integer NOT NULL,
  item_id uuid NOT NULL,
  name text NOT NULL,
  kind text NOT NULL,
  -- The quantity, an exact decimal, in the price's unit.
  quantity numeric(30, 12) NOT NULL,
  unit text NOT NULL,
  -- The item's price per unit when the line was added (internal/money's Rate), and its tax.
  unit_price_amount numeric(30, 12) NOT NULL,
  unit_price_currency char(3) NOT NULL,
  tax_behavior text NOT NULL,
  tax_code text NOT NULL,
  -- The service's usual duration, per unit, when the line was added: what a visit's length starts from.
  duration bigint,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT job_lines_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT job_lines_job_id_fkey FOREIGN KEY (tenant_id, job_id) REFERENCES fieldservice.work_jobs (tenant_id, id),
  CONSTRAINT job_lines_quantity_check CHECK (quantity > 0),
  CONSTRAINT job_lines_unit_price_amount_check CHECK (unit_price_amount >= 0),
  CONSTRAINT job_lines_name_check CHECK (char_length(name) BETWEEN 1 AND 200)
);

CREATE INDEX job_lines_tenant_id_job_id_idx ON fieldservice.job_lines (tenant_id, job_id, position);

ALTER TABLE fieldservice.job_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE fieldservice.job_lines FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON fieldservice.job_lines
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Each status a job has been through: append-only, never changed.
CREATE TABLE fieldservice.job_status_changes (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  job_id uuid NOT NULL,
  from_status text,
  to_status text NOT NULL,
  -- When the server took the change, and when the person's device says it happened (Harbinger-Recorded-At).
  changed_at timestamptz NOT NULL DEFAULT now(),
  recorded_at timestamptz,
  changed_by uuid,
  CONSTRAINT job_status_changes_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT job_status_changes_job_id_fkey FOREIGN KEY (tenant_id, job_id) REFERENCES fieldservice.work_jobs (tenant_id, id)
);

CREATE INDEX job_status_changes_tenant_id_job_id_idx ON fieldservice.job_status_changes (tenant_id, job_id, changed_at);

ALTER TABLE fieldservice.job_status_changes ENABLE ROW LEVEL SECURITY;
ALTER TABLE fieldservice.job_status_changes FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON fieldservice.job_status_changes
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 20261210190343_idempotency_keys.sql.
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
CREATE TABLE fieldservice.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON fieldservice.idempotency_keys (tenant_id, created_at);

ALTER TABLE fieldservice.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE fieldservice.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON fieldservice.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
