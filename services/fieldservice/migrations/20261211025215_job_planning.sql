-- What route planning reads of a job's visit, and writes back (services/routing, through the client):
--
-- - where it is: the place's point, copied when the place is set, as the address is;
-- - when the customer was promised it: arrival windows, each a local start and end in the place's zone (as
--   internal/localtime writes them), with window_from and window_until, the earliest start and latest end as instants,
--   derived in Go, so a day's unbooked visits are found by index;
-- - what it needs and how much it matters: the skills a technician needs for it, and its priority;
-- - what a plan may not change: locked (its technician and time stay as they are) and pinned_resource_id (this
--   technician, any time);
-- - its place in its technician's day, once a plan assigns it.
--
-- Expand only: each column has a default the code before this one never reads.

-- +goose Up
ALTER TABLE fieldservice.work_jobs
  ADD COLUMN longitude double precision,
  ADD COLUMN latitude double precision,
  ADD COLUMN arrival_windows jsonb NOT NULL DEFAULT '[]',
  ADD COLUMN window_from timestamptz,
  ADD COLUMN window_until timestamptz,
  ADD COLUMN required_skills text[] NOT NULL DEFAULT '{}',
  ADD COLUMN priority text NOT NULL DEFAULT 'normal',
  ADD COLUMN locked boolean NOT NULL DEFAULT false,
  ADD COLUMN pinned_resource_id uuid,
  ADD COLUMN route_position integer,
  ADD CONSTRAINT work_jobs_point_check CHECK ((longitude IS NULL) = (latitude IS NULL)),
  ADD CONSTRAINT work_jobs_arrival_windows_check CHECK (jsonb_typeof(arrival_windows) = 'array'
    AND jsonb_array_length(arrival_windows) <= 4),
  ADD CONSTRAINT work_jobs_window_check CHECK ((window_from IS NULL) = (window_until IS NULL)),
  ADD CONSTRAINT work_jobs_required_skills_check CHECK (cardinality(required_skills) <= 20),
  ADD CONSTRAINT work_jobs_priority_check CHECK (priority IN ('low', 'normal', 'high', 'urgent')),
  ADD CONSTRAINT work_jobs_route_position_check CHECK (route_position IS NULL OR route_position >= 1);

-- A day's visits not yet booked, by their windows.
CREATE INDEX work_jobs_tenant_id_window_from_idx ON fieldservice.work_jobs (tenant_id, window_from)
  WHERE deleted_at IS NULL AND booking_id IS NULL AND window_from IS NOT NULL;
