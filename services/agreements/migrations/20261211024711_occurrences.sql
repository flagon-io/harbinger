-- Occurrences: the rows an agreement's recurrence makes (agreements.visits, the table's name until a later contract
-- migration renames it) become the promise, apart from the trip. Each keeps its own state: upcoming (made, no work
-- order yet), open (Field service has its job, nobody is booked), booked (a visit assigned), then completed, skipped
-- or missed; cancelled when the agreement took it back. The trip, its time and who does it, is Field service's visit:
-- an occurrence keeps only what it last heard of it (the visit, its status and reason, the resource it's booked with,
-- and the event's subject version, so an older event never overwrites a newer one), and job_synced_version, the
-- occurrence's version Field service last had, so the generator sends only what changed.
--
-- Agreements make occurrences far ahead (a year by default) and work orders only inside job_horizon_days.
-- arrival_window_seconds, when set, is the window promised around each occurrence's time.
--
-- Expand only: the old statuses stay allowed beside the new for the code before this one, and the columns are new.

-- +goose Up

ALTER TABLE agreements.visits DROP CONSTRAINT visits_status_check;
ALTER TABLE agreements.visits ADD CONSTRAINT visits_status_check CHECK (status IN (
  'upcoming', 'open', 'booked', 'completed', 'skipped', 'missed', 'cancelled', 'scheduled', 'in_progress'));
ALTER TABLE agreements.visits ALTER COLUMN status SET DEFAULT 'upcoming';

ALTER TABLE agreements.visits ADD COLUMN field_visit_id uuid;
ALTER TABLE agreements.visits ADD COLUMN visit_status text;
ALTER TABLE agreements.visits ADD COLUMN resource_id uuid;
ALTER TABLE agreements.visits ADD COLUMN status_reason text;
ALTER TABLE agreements.visits ADD COLUMN outcome_version bigint NOT NULL DEFAULT 0;
ALTER TABLE agreements.visits ADD COLUMN job_synced_version bigint NOT NULL DEFAULT 0;
ALTER TABLE agreements.visits ADD CONSTRAINT visits_status_reason_check CHECK (char_length(status_reason) <= 100);

CREATE INDEX visits_tenant_id_agreement_id_scheduled_at_idx ON agreements.visits (tenant_id, agreement_id, scheduled_at);

ALTER TABLE agreements.agreements ALTER COLUMN horizon_days SET DEFAULT 365;
ALTER TABLE agreements.agreements ADD COLUMN job_horizon_days integer NOT NULL DEFAULT 28;
ALTER TABLE agreements.agreements ADD COLUMN arrival_window_seconds integer;
ALTER TABLE agreements.agreements ADD CONSTRAINT agreements_job_horizon_check CHECK (job_horizon_days BETWEEN 7 AND 60);
ALTER TABLE agreements.agreements ADD CONSTRAINT agreements_window_check
  CHECK (arrival_window_seconds IS NULL OR arrival_window_seconds BETWEEN 900 AND 43200);

-- Every tenant's occurrences in the new states, read and written as the owner past row-level security for these
-- statements alone, each row keeping its own tenant: the policy is forced again before the transaction ends.
ALTER TABLE agreements.visits NO FORCE ROW LEVEL SECURITY;
UPDATE agreements.visits SET status = 'upcoming' WHERE status = 'scheduled';
UPDATE agreements.visits SET status = 'booked' WHERE status = 'in_progress';
ALTER TABLE agreements.visits FORCE ROW LEVEL SECURITY;
