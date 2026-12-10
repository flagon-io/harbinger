-- The scheduling service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 20261210190340_scheduling.sql.
-- Resources and bookings: who or what can be booked, when each is open, and the time booked on it
-- (docs/engineering/time-place-money.md#time).
--
-- A booking is a local time range and its zone (what the person meant: 9:00 to 10:30 in Denver), stored with the
-- instants derived from it in Go, never by Postgres, and the half-open range of those instants, on which an exclusion
-- constraint refuses two live bookings of one resource that overlap: no double booking, whatever races.
--
-- Every row follows offline-ready writes (docs/engineering/architecture.md#offline-ready-writes): the ID may be the
-- client's, version bumps with each change, a delete is a tombstone (deleted_at), and change_xid, the transaction that
-- last wrote the row, orders the changes feed.
-- btree_gist lets a GiST exclusion constraint compare uuids for equality beside a range's overlap. It's trusted, so the
-- database's owner may create it; it lives in this schema, and a default operator class is found wherever it lives.
CREATE EXTENSION IF NOT EXISTS btree_gist SCHEMA scheduling;

CREATE TABLE scheduling.resources (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  name text NOT NULL,
  -- The member it is, for a person: a technician is a member of the workspace. None for equipment or a room.
  user_id uuid,
  -- Its working calendar (internal/calendar): weekly local hours and exceptions, in its zone.
  calendar jsonb NOT NULL,
  active boolean NOT NULL DEFAULT true,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  deleted_at timestamptz,
  -- The create's fingerprint (httpapi.CreateDigest): the same create sent again with its ID is told from another.
  create_digest bytea,
  created_by uuid,
  updated_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  -- An ID is unique in its workspace, never across them.
  CONSTRAINT resources_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT resources_name_check CHECK (char_length(name) BETWEEN 1 AND 200),
  CONSTRAINT resources_calendar_check CHECK (jsonb_typeof(calendar) = 'object'),
  CONSTRAINT resources_version_check CHECK (version >= 1)
);

CREATE INDEX resources_tenant_id_name_idx ON scheduling.resources (tenant_id, lower(name), id) WHERE deleted_at IS NULL;
-- One resource for a member.
CREATE UNIQUE INDEX resources_tenant_id_user_id_idx ON scheduling.resources (tenant_id, user_id)
  WHERE deleted_at IS NULL AND user_id IS NOT NULL;
CREATE INDEX resources_tenant_id_change_xid_idx ON scheduling.resources (tenant_id, change_xid, id);

ALTER TABLE scheduling.resources ENABLE ROW LEVEL SECURITY;
ALTER TABLE scheduling.resources FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON scheduling.resources
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TABLE scheduling.bookings (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  resource_id uuid NOT NULL,
  -- What the person meant: the local start and end, and the zone they're in.
  start_local timestamp NOT NULL,
  end_local timestamp NOT NULL,
  zone text NOT NULL,
  -- The instants derived from them in Go (internal/localtime), and their half-open range.
  start_at timestamptz NOT NULL,
  end_at timestamptz NOT NULL,
  period tstzrange GENERATED ALWAYS AS (tstzrange(start_at, end_at, '[)')) STORED,
  title text NOT NULL DEFAULT '',
  -- What it's for, in another service: an object's key and the record's ID (a job in Field service). The record is that
  -- service's; this is a reference, never a foreign key.
  subject_object text,
  subject_id uuid,
  -- The subject ID's TypeID prefix, to write it back as it came (job_...).
  subject_prefix text,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  deleted_at timestamptz,
  -- The create's fingerprint (httpapi.CreateDigest): the same create sent again with its ID is told from another.
  create_digest bytea,
  created_by uuid,
  updated_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT bookings_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT bookings_resource_id_fkey FOREIGN KEY (tenant_id, resource_id) REFERENCES scheduling.resources (tenant_id, id),
  CONSTRAINT bookings_order_check CHECK (end_at > start_at AND end_local > start_local),
  CONSTRAINT bookings_length_check CHECK (end_at - start_at <= interval '14 days'),
  CONSTRAINT bookings_title_check CHECK (char_length(title) <= 200),
  CONSTRAINT bookings_zone_check CHECK (char_length(zone) BETWEEN 1 AND 64),
  CONSTRAINT bookings_subject_check CHECK ((subject_object IS NULL) = (subject_id IS NULL)
    AND (subject_id IS NULL) = (subject_prefix IS NULL)),
  CONSTRAINT bookings_subject_prefix_check CHECK (subject_prefix ~ '^[a-z]{1,63}$'),
  CONSTRAINT bookings_subject_object_check CHECK (subject_object ~ '^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$'),
  CONSTRAINT bookings_version_check CHECK (version >= 1),
  -- No double booking: two live bookings of one resource never overlap.
  CONSTRAINT bookings_no_overlap EXCLUDE USING gist (tenant_id WITH =, resource_id WITH =, period WITH &&)
    WHERE (deleted_at IS NULL)
);

CREATE INDEX bookings_tenant_id_start_at_idx ON scheduling.bookings (tenant_id, start_at, id) WHERE deleted_at IS NULL;
CREATE INDEX bookings_tenant_id_resource_id_idx ON scheduling.bookings (tenant_id, resource_id, start_at)
  WHERE deleted_at IS NULL;
CREATE INDEX bookings_tenant_id_subject_idx ON scheduling.bookings (tenant_id, subject_object, subject_id)
  WHERE deleted_at IS NULL;
CREATE INDEX bookings_tenant_id_change_xid_idx ON scheduling.bookings (tenant_id, change_xid, id);

ALTER TABLE scheduling.bookings ENABLE ROW LEVEL SECURITY;
ALTER TABLE scheduling.bookings FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON scheduling.bookings
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 20261210190341_idempotency_keys.sql.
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
CREATE TABLE scheduling.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON scheduling.idempotency_keys (tenant_id, created_at);

ALTER TABLE scheduling.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE scheduling.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON scheduling.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
