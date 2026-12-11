-- A job is the work order: what's to be done, priced and proven, from an agreement's occurrence or asked for on its
-- own. Its visits are the time and the assignment that perform it: a job may need more than one (a part that wasn't on
-- the truck, nobody home), so a visit is a record of its own. Dispatch, the schedule, a technician's day and route
-- planning all work from the visits.
--
-- - work_jobs.source and its origin: an occurrence of an agreement (both by reference, never a foreign key), or a
--   request. One job per occurrence (work_jobs_tenant_id_occurrence_id_idx, a tombstone's included), so making it
--   again, however many times and however concurrently, never makes a second.
-- - visits: when (a local start and length in the place's IANA zone, the instant derived in Go), the window the
--   customer was promised (local wall-clock times in that zone), who (a resource in Scheduling, and the booking that
--   holds their time), its place in their day, and where it stands, from held to completed, not_completed or
--   cancelled, with why from a fixed catalog for the last two. arrived_at and completed_at are instants of what
--   happened, by the technician's device. is_locked pins it: an optimizer leaves it where it is.
-- - visit_events: what was recorded on site (on the way, arrived, completed with the customer's signature, not
--   completed with why, a note), each with the device's time and place, appended and never changed.
--
-- A job's booked visit is copied into visits (backfill below), its time read from its booking as before. Expand only:
-- work_jobs.resource_id and booking_id stay, written by the code before this one, until a later migration drops them.

-- +goose Up
ALTER TABLE fieldservice.work_jobs
  ADD COLUMN source text NOT NULL DEFAULT 'request',
  ADD COLUMN agreement_id uuid,
  ADD COLUMN occurrence_id uuid,
  ADD CONSTRAINT work_jobs_source_check CHECK (source IN ('occurrence', 'request')),
  ADD CONSTRAINT work_jobs_origin_check CHECK ((source = 'occurrence') = (occurrence_id IS NOT NULL)
    AND (occurrence_id IS NULL) = (agreement_id IS NULL));

CREATE UNIQUE INDEX work_jobs_tenant_id_occurrence_id_idx ON fieldservice.work_jobs (tenant_id, occurrence_id)
  WHERE occurrence_id IS NOT NULL;
CREATE INDEX work_jobs_tenant_id_agreement_id_idx ON fieldservice.work_jobs (tenant_id, agreement_id)
  WHERE agreement_id IS NOT NULL;

CREATE TABLE fieldservice.visits (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  job_id uuid NOT NULL,
  status text NOT NULL DEFAULT 'scheduled',
  status_reason text,
  -- When it's planned to start, a local time in the place's zone with the instant derived in Go, and how long it takes.
  -- Null for a visit copied from a booking, whose time its booking keeps.
  start_local timestamp,
  zone text,
  starts_at timestamptz,
  duration_seconds integer,
  -- The window the customer was promised, local wall-clock times in zone.
  window_start_local timestamp,
  window_end_local timestamp,
  -- Who does it (a resource in Scheduling), the booking holding their time, and its place in their day.
  resource_id uuid,
  booking_id uuid,
  route_position integer,
  is_locked boolean NOT NULL DEFAULT false,
  arrived_at timestamptz,
  completed_at timestamptz,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT visits_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT visits_job_id_fkey FOREIGN KEY (tenant_id, job_id) REFERENCES fieldservice.work_jobs (tenant_id, id),
  CONSTRAINT visits_status_check CHECK (status IN ('held', 'scheduled', 'dispatched', 'en_route', 'on_site',
    'completed', 'not_completed', 'cancelled')),
  CONSTRAINT visits_status_reason_check CHECK (status_reason IN ('no_access', 'not_home', 'customer_declined',
    'part_needed', 'weather', 'unsafe_condition', 'technician_unavailable', 'customer_asked', 'expired',
    'address_not_found', 'id_check_failed', 'item_damaged')),
  CONSTRAINT visits_reason_required_check CHECK ((status IN ('not_completed', 'cancelled')) = (status_reason IS NOT NULL)),
  CONSTRAINT visits_start_check CHECK ((start_local IS NULL) = (zone IS NULL) AND (start_local IS NULL) = (starts_at IS NULL)),
  CONSTRAINT visits_duration_check CHECK (duration_seconds BETWEEN 60 AND 1209600),
  CONSTRAINT visits_window_check CHECK ((window_start_local IS NULL) = (window_end_local IS NULL)
    AND (window_start_local IS NULL OR (zone IS NOT NULL AND window_start_local < window_end_local))),
  CONSTRAINT visits_route_position_check CHECK (route_position BETWEEN 1 AND 500),
  CONSTRAINT visits_version_check CHECK (version >= 1)
);

-- A job has one visit under way at a time; the ended ones are its history.
CREATE UNIQUE INDEX visits_tenant_id_job_id_open_idx ON fieldservice.visits (tenant_id, job_id)
  WHERE status NOT IN ('completed', 'not_completed', 'cancelled');
CREATE INDEX visits_tenant_id_job_id_idx ON fieldservice.visits (tenant_id, job_id, created_at);
CREATE INDEX visits_tenant_id_starts_at_idx ON fieldservice.visits (tenant_id, starts_at, id);
CREATE INDEX visits_tenant_id_resource_id_idx ON fieldservice.visits (tenant_id, resource_id, starts_at);
CREATE UNIQUE INDEX visits_tenant_id_booking_id_idx ON fieldservice.visits (tenant_id, booking_id)
  WHERE booking_id IS NOT NULL;
CREATE INDEX visits_tenant_id_change_xid_idx ON fieldservice.visits (tenant_id, change_xid, id);

ALTER TABLE fieldservice.visits ENABLE ROW LEVEL SECURITY;
ALTER TABLE fieldservice.visits FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON fieldservice.visits
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Each job's booked visit, as it stands, read and written as the owner past row-level security for this statement
-- alone, each row naming its own tenant: the policies are forced again before the transaction ends.
ALTER TABLE fieldservice.work_jobs NO FORCE ROW LEVEL SECURITY;
ALTER TABLE fieldservice.visits NO FORCE ROW LEVEL SECURITY;
INSERT INTO fieldservice.visits (tenant_id, job_id, status, resource_id, booking_id, arrived_at, completed_at)
SELECT tenant_id, id,
  CASE status WHEN 'in_progress' THEN 'on_site' WHEN 'done' THEN 'completed' ELSE 'scheduled' END,
  resource_id, booking_id,
  CASE WHEN status IN ('in_progress', 'done') THEN updated_at END,
  CASE WHEN status = 'done' THEN updated_at END
FROM fieldservice.work_jobs
WHERE booking_id IS NOT NULL AND deleted_at IS NULL AND status <> 'cancelled';
ALTER TABLE fieldservice.work_jobs FORCE ROW LEVEL SECURITY;
ALTER TABLE fieldservice.visits FORCE ROW LEVEL SECURITY;

CREATE TABLE fieldservice.visit_events (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  visit_id uuid NOT NULL,
  kind text NOT NULL,
  -- When and where the device says it was done, beside when the server got it.
  recorded_at timestamptz NOT NULL,
  longitude double precision,
  latitude double precision,
  accuracy_meters double precision,
  received_at timestamptz NOT NULL DEFAULT now(),
  actor_id uuid,
  note text NOT NULL DEFAULT '',
  -- What kind adds: a completion's signer and signature, a visit not completed's reason.
  data jsonb NOT NULL DEFAULT '{}',
  CONSTRAINT visit_events_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT visit_events_visit_id_fkey FOREIGN KEY (tenant_id, visit_id) REFERENCES fieldservice.visits (tenant_id, id),
  CONSTRAINT visit_events_kind_check CHECK (kind IN ('en_route', 'arrived', 'completed', 'not_completed', 'note')),
  CONSTRAINT visit_events_point_check CHECK ((longitude IS NULL) = (latitude IS NULL)),
  CONSTRAINT visit_events_note_check CHECK (char_length(note) <= 5000),
  CONSTRAINT visit_events_data_check CHECK (jsonb_typeof(data) = 'object')
);

CREATE INDEX visit_events_tenant_id_visit_id_idx ON fieldservice.visit_events (tenant_id, visit_id, id);

-- Appended means appended: no update of what was recorded, whoever asks.
-- +goose StatementBegin
CREATE FUNCTION fieldservice.appended() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is appended to, never changed', TG_TABLE_NAME;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER visit_events_appended BEFORE UPDATE ON fieldservice.visit_events
  FOR EACH ROW EXECUTE FUNCTION fieldservice.appended();

ALTER TABLE fieldservice.visit_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE fieldservice.visit_events FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON fieldservice.visit_events
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
