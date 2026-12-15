-- A deleted job is a tombstone: every read but the changes feed passes it by. Quantities and prices are numeric in the
-- tables and exact decimal strings everywhere else.

-- name: CreateJob :one
-- A caller may name the ID (made on a device offline); one already taken writes nothing, and no row comes back.
INSERT INTO fieldservice.work_jobs (id, summary, notes, customer_id, customer_name, place_id, place_label, address,
  longitude, latitude, arrival_windows, window_from, window_until, required_skills, priority, locked,
  pinned_resource_id, create_digest, created_by, updated_by)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), @summary, @notes, @customer_id, @customer_name, @place_id,
  @place_label, @address, sqlc.narg(longitude), sqlc.narg(latitude), @arrival_windows, sqlc.narg(window_from),
  sqlc.narg(window_until), @required_skills::text[], @priority, @locked, sqlc.narg(pinned_resource_id),
  @create_digest, sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT ON CONSTRAINT work_jobs_pkey DO NOTHING
RETURNING *;

-- name: JobDigest :one
SELECT create_digest FROM fieldservice.work_jobs WHERE id = @id;

-- name: GetJob :one
SELECT * FROM fieldservice.work_jobs WHERE id = @id AND deleted_at IS NULL;

-- name: LockJob :one
-- The job, its row locked for the write that follows.
SELECT * FROM fieldservice.work_jobs WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: ListJobs :many
SELECT * FROM fieldservice.work_jobs
WHERE deleted_at IS NULL
  AND (cardinality(@statuses::text[]) = 0 OR status = ANY(@statuses::text[]))
  AND (sqlc.narg(customer_id)::uuid IS NULL OR customer_id = sqlc.narg(customer_id))
  AND (sqlc.narg(resource_id)::uuid IS NULL OR EXISTS (SELECT 1 FROM fieldservice.visits v
    WHERE v.job_id = fieldservice.work_jobs.id AND v.resource_id = sqlc.narg(resource_id)
      AND v.status <> 'cancelled'))
  AND (sqlc.narg(agreement_id)::uuid IS NULL OR agreement_id = sqlc.narg(agreement_id))
  AND (cardinality(@ids::uuid[]) = 0 OR id = ANY(@ids::uuid[]))
  AND (sqlc.narg(query)::text IS NULL OR lower(summary) LIKE '%' || lower(sqlc.narg(query)) || '%'
    OR lower(customer_name) LIKE '%' || lower(sqlc.narg(query)) || '%')
  AND (sqlc.narg(after_created)::timestamptz IS NULL
    OR (created_at, id) < (sqlc.narg(after_created)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;

-- name: UpdateJob :one
UPDATE fieldservice.work_jobs
SET summary = coalesce(sqlc.narg(summary), summary),
    notes = coalesce(sqlc.narg(notes), notes),
    customer_id = coalesce(sqlc.narg(customer_id), customer_id),
    customer_name = coalesce(sqlc.narg(customer_name), customer_name),
    place_id = coalesce(sqlc.narg(place_id), place_id),
    place_label = coalesce(sqlc.narg(place_label), place_label),
    address = coalesce(sqlc.narg(address), address),
    longitude = CASE WHEN @set_point::boolean THEN sqlc.narg(longitude) ELSE longitude END,
    latitude = CASE WHEN @set_point::boolean THEN sqlc.narg(latitude) ELSE latitude END,
    arrival_windows = coalesce(sqlc.narg(arrival_windows), arrival_windows),
    window_from = CASE WHEN sqlc.narg(arrival_windows)::jsonb IS NULL THEN window_from ELSE sqlc.narg(window_from) END,
    window_until = CASE WHEN sqlc.narg(arrival_windows)::jsonb IS NULL THEN window_until ELSE sqlc.narg(window_until) END,
    required_skills = coalesce(sqlc.narg(required_skills)::text[], required_skills),
    priority = coalesce(sqlc.narg(priority), priority),
    locked = coalesce(sqlc.narg(locked), locked),
    pinned_resource_id = CASE WHEN @set_pin::boolean THEN sqlc.narg(pinned_resource_id) ELSE pinned_resource_id END,
    custom_fields = coalesce(sqlc.narg(custom_fields)::jsonb, custom_fields),
    version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by), updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: SetJobCustomFields :one
-- A job's custom values, as its create writes them, in the create's own transaction: its version stays.
UPDATE fieldservice.work_jobs SET custom_fields = @custom_fields WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: ListedJobs :many
-- A page of the jobs' list, by ID: those out of the trash.
SELECT * FROM fieldservice.work_jobs WHERE id = ANY(@ids::uuid[]) AND deleted_at IS NULL;

-- name: SetJobVisit :one
-- The job's technician, its visit's booking and its status, as scheduling or unscheduling it leaves them.
UPDATE fieldservice.work_jobs
SET resource_id = sqlc.narg(resource_id), booking_id = sqlc.narg(booking_id), status = @status,
    route_position = sqlc.narg(route_position),
    version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by), updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: ReserveBooking :one
-- The booking ID a job's visit will have, set before the booking is made, so making it again is safe.
UPDATE fieldservice.work_jobs SET booking_id = @booking_id WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: SetJobStatus :one
UPDATE fieldservice.work_jobs
SET status = @status, version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: TouchJob :exec
-- A change to the job's lines: a new version, and a place in the feed.
UPDATE fieldservice.work_jobs
SET version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by), updated_at = now()
WHERE id = @id;

-- name: DeleteJob :execrows
UPDATE fieldservice.work_jobs
SET deleted_at = now(), version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL;

-- name: JobChanges :many
-- The changes feed: every job written since the cursor, tombstones too, in the order of the transactions that wrote
-- them, and only those older than every transaction still running, so nothing can commit behind the cursor.
SELECT * FROM fieldservice.work_jobs j
WHERE j.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (j.change_xid, j.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY j.change_xid, j.id
LIMIT @row_limit;

-- name: AddLine :one
INSERT INTO fieldservice.job_lines (id, job_id, position, item_id, name, kind, quantity, unit, unit_price_amount,
  unit_price_currency, tax_behavior, tax_code, duration)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), @job_id,
  (SELECT coalesce(max(l.position), 0) + 1 FROM fieldservice.job_lines l WHERE l.job_id = @job_id),
  @item_id, @name, @kind, CAST(sqlc.arg(quantity)::text AS numeric), @unit,
  CAST(sqlc.arg(unit_price_amount)::text AS numeric), @unit_price_currency, @tax_behavior, @tax_code,
  sqlc.narg(duration))
ON CONFLICT ON CONSTRAINT job_lines_pkey DO NOTHING
RETURNING id;

-- name: SetLineQuantity :execrows
UPDATE fieldservice.job_lines SET quantity = CAST(sqlc.arg(quantity)::text AS numeric)
WHERE id = @id AND job_id = @job_id;

-- name: RemoveLine :execrows
DELETE FROM fieldservice.job_lines WHERE id = @id AND job_id = @job_id;

-- name: JobLines :many
SELECT id, job_id, position, item_id, name, kind, quantity::text AS quantity, unit,
  unit_price_amount::text AS unit_price_amount, unit_price_currency::text AS unit_price_currency, tax_behavior,
  tax_code, duration
FROM fieldservice.job_lines
WHERE job_id = ANY(@job_ids::uuid[])
ORDER BY job_id, position;

-- name: RecordStatus :exec
INSERT INTO fieldservice.job_status_changes (job_id, from_status, to_status, recorded_at, changed_by)
VALUES (@job_id, sqlc.narg(from_status), @to_status, sqlc.narg(recorded_at), sqlc.narg(changed_by));

-- name: StatusChanges :many
SELECT * FROM fieldservice.job_status_changes WHERE job_id = @job_id ORDER BY changed_at, id;

-- name: SeedJob :execrows
-- A seeded job (internal/seed), made if it isn't there; with reset, put back as written, out of the trash.
INSERT INTO fieldservice.work_jobs (id, summary, notes, status, customer_id, customer_name, place_id, place_label, address,
  longitude, latitude, resource_id, booking_id)
VALUES (@id, @summary, @notes, @status, @customer_id, @customer_name, @place_id, @place_label, @address,
  @longitude, @latitude, sqlc.narg(resource_id), sqlc.narg(booking_id))
ON CONFLICT ON CONSTRAINT work_jobs_pkey DO UPDATE
SET summary = excluded.summary, notes = excluded.notes, status = excluded.status, customer_id = excluded.customer_id,
    customer_name = excluded.customer_name, place_id = excluded.place_id, place_label = excluded.place_label,
    address = excluded.address, longitude = excluded.longitude, latitude = excluded.latitude,
    resource_id = excluded.resource_id, booking_id = excluded.booking_id,
    deleted_at = NULL, version = fieldservice.work_jobs.version + 1, change_xid = pg_current_xact_id(), updated_at = now()
WHERE sqlc.arg(reset)::boolean;

-- name: SeedJobPoint :exec
-- A seeded job kept as it is (seed.Missing) given its place's point when it has none: the seed once wrote jobs
-- without one, and a job with no point is one no route can take.
UPDATE fieldservice.work_jobs
SET longitude = @longitude, latitude = @latitude, version = version + 1, change_xid = pg_current_xact_id(),
    updated_at = now()
WHERE id = @id AND longitude IS NULL AND place_id = @place_id;

-- name: ClearLines :exec
DELETE FROM fieldservice.job_lines WHERE job_id = @job_id;

-- name: InsertOccurrenceJob :one
-- An agreement's occurrence's job, with the ID the caller made: one the occurrence already has, or a job with the ID,
-- makes nothing, and no row comes back. Any conflict, so two calls at once for one occurrence never fail on the ID.
INSERT INTO fieldservice.work_jobs (id, summary, notes, customer_id, customer_name, place_id, place_label, address,
  longitude, latitude, arrival_windows, window_from, window_until, source, agreement_id, occurrence_id)
VALUES (@id, @summary, @notes, @customer_id, @customer_name, @place_id, @place_label, @address,
  sqlc.narg(longitude), sqlc.narg(latitude), @arrival_windows, sqlc.narg(window_from), sqlc.narg(window_until),
  'occurrence', @agreement_id, @occurrence_id)
ON CONFLICT DO NOTHING
RETURNING *;

-- name: LockOccurrenceJob :one
-- An occurrence's job, a tombstone's too, its row locked for the write that follows.
SELECT * FROM fieldservice.work_jobs WHERE occurrence_id = @occurrence_id FOR UPDATE;

-- name: RenewOccurrenceJob :one
-- An occurrence's job made over as the occurrence now is: new, out of the trash.
UPDATE fieldservice.work_jobs
SET summary = @summary, notes = @notes, customer_id = @customer_id, customer_name = @customer_name,
    place_id = @place_id, place_label = @place_label, address = @address, longitude = sqlc.narg(longitude),
    latitude = sqlc.narg(latitude), arrival_windows = @arrival_windows, window_from = sqlc.narg(window_from),
    window_until = sqlc.narg(window_until), status = 'new', deleted_at = NULL,
    version = version + 1, change_xid = pg_current_xact_id(), updated_by = NULL, updated_at = now()
WHERE id = @id
RETURNING *;

-- name: CreateVisit :one
INSERT INTO fieldservice.visits (id, job_id, status, start_local, zone, starts_at, duration_seconds,
  window_start_local, window_end_local, resource_id, booking_id, route_position, created_by)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), @job_id, @status, sqlc.narg(start_local), sqlc.narg(zone),
  sqlc.narg(starts_at), sqlc.narg(duration_seconds), sqlc.narg(window_start_local), sqlc.narg(window_end_local),
  sqlc.narg(resource_id), sqlc.narg(booking_id), sqlc.narg(route_position), sqlc.narg(created_by))
RETURNING *;

-- name: OpenVisit :one
-- The job's visit under way (one at most), its row locked for the write that follows.
SELECT * FROM fieldservice.visits
WHERE job_id = @job_id AND status NOT IN ('completed', 'not_completed', 'cancelled')
FOR UPDATE;

-- name: GetVisit :one
SELECT * FROM fieldservice.visits WHERE id = @id;

-- name: LockVisit :one
SELECT * FROM fieldservice.visits WHERE id = @id FOR UPDATE;

-- name: JobVisits :many
-- The jobs' visits, each job's in the order they were made.
SELECT * FROM fieldservice.visits WHERE job_id = ANY(@job_ids::uuid[]) ORDER BY job_id, created_at, id;

-- name: UpdateVisit :one
-- Everything a visit's writes change, as the caller leaves it: a new version, and a place in the feed.
UPDATE fieldservice.visits
SET status = @status, status_reason = sqlc.narg(status_reason), start_local = sqlc.narg(start_local),
    zone = sqlc.narg(zone), starts_at = sqlc.narg(starts_at), duration_seconds = sqlc.narg(duration_seconds),
    window_start_local = sqlc.narg(window_start_local), window_end_local = sqlc.narg(window_end_local),
    resource_id = sqlc.narg(resource_id), booking_id = sqlc.narg(booking_id),
    route_position = sqlc.narg(route_position), is_locked = @is_locked, arrived_at = sqlc.narg(arrived_at),
    completed_at = sqlc.narg(completed_at), version = version + 1, change_xid = pg_current_xact_id(),
    updated_at = now()
WHERE id = @id
RETURNING *;

-- name: ListVisits :many
-- Visits starting in a range of instants, a live job's each, narrowed to a technician, to those nobody has yet, or to
-- statuses, a page at a time.
SELECT sqlc.embed(v) FROM fieldservice.visits v
JOIN fieldservice.work_jobs j ON j.tenant_id = v.tenant_id AND j.id = v.job_id AND j.deleted_at IS NULL
WHERE v.starts_at >= @from_at AND v.starts_at < @until_at
  AND (sqlc.narg(resource_id)::uuid IS NULL OR v.resource_id = sqlc.narg(resource_id))
  AND (NOT sqlc.arg(unassigned)::boolean OR v.resource_id IS NULL)
  AND (cardinality(@statuses::text[]) = 0 OR v.status = ANY(@statuses::text[]))
  AND (sqlc.narg(after_at)::timestamptz IS NULL
    OR (v.starts_at, v.id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY v.starts_at, v.id
LIMIT @row_limit;

-- name: VisitChanges :many
-- The visits' changes feed, as the jobs' is.
SELECT * FROM fieldservice.visits v
WHERE v.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (v.change_xid, v.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY v.change_xid, v.id
LIMIT @row_limit;

-- name: InsertVisitEvent :execrows
-- Appended once: the client's ID again is nothing, so a replayed queue records it once.
INSERT INTO fieldservice.visit_events (id, visit_id, kind, recorded_at, longitude, latitude, accuracy_meters,
  actor_id, note, data)
VALUES (@id, @visit_id, @kind, @recorded_at, sqlc.narg(longitude), sqlc.narg(latitude), sqlc.narg(accuracy_meters),
  sqlc.narg(actor_id), @note, @data)
ON CONFLICT ON CONSTRAINT visit_events_pkey DO NOTHING;

-- name: GetVisitEvent :one
SELECT * FROM fieldservice.visit_events WHERE id = @id;

-- name: VisitEvents :many
SELECT * FROM fieldservice.visit_events
WHERE visit_id = @visit_id AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: SeedVisit :execrows
-- A seeded job's visit (internal/seed), made if it isn't there; with reset, put back as written.
INSERT INTO fieldservice.visits (id, job_id, status, start_local, zone, starts_at, duration_seconds, resource_id,
  booking_id)
VALUES (@id, @job_id, @status, @start_local, @zone, @starts_at, @duration_seconds, @resource_id, @booking_id)
ON CONFLICT ON CONSTRAINT visits_pkey DO UPDATE
SET status = excluded.status, status_reason = NULL, start_local = excluded.start_local, zone = excluded.zone,
    starts_at = excluded.starts_at, duration_seconds = excluded.duration_seconds,
    resource_id = excluded.resource_id, booking_id = excluded.booking_id, route_position = NULL,
    arrived_at = NULL, completed_at = NULL, version = fieldservice.visits.version + 1,
    change_xid = pg_current_xact_id(), updated_at = now()
WHERE sqlc.arg(reset)::boolean;

-- name: JobsByID :many
-- The jobs with these IDs, in the workspace.
SELECT * FROM fieldservice.work_jobs WHERE id = ANY(sqlc.arg(ids)::uuid[]) ORDER BY id;

-- name: JobsWrittenHere :many
-- The jobs this transaction wrote, for the events it records about them: none when it has written nothing.
SELECT * FROM fieldservice.work_jobs
WHERE change_xid = pg_current_xact_id_if_assigned()
ORDER BY id;

-- name: LastDone :many
-- When each of these jobs was last marked done, by the device's clock when it said, else the server's: none for a
-- job never done.
SELECT DISTINCT ON (job_id) job_id, COALESCE(recorded_at, changed_at)::timestamptz AS done_at
FROM fieldservice.job_status_changes
WHERE job_id = ANY(@job_ids::uuid[]) AND to_status = 'done'
ORDER BY job_id, changed_at DESC, id DESC;

-- name: UnbookedJobs :many
-- Open jobs with nobody's time booked for their visit under way (or no visit yet) that fall in [from, until): by
-- their arrival windows, or, with none, by their visit's own time. A day's visits to plan that aren't booked.
SELECT j.* FROM fieldservice.work_jobs j
WHERE j.deleted_at IS NULL AND j.status IN ('new', 'scheduled')
  AND NOT EXISTS (SELECT 1 FROM fieldservice.visits b WHERE b.job_id = j.id AND b.booking_id IS NOT NULL
    AND b.status NOT IN ('completed', 'not_completed', 'cancelled'))
  AND ((j.window_from < @until_at AND j.window_until > @from_at)
    OR (j.window_from IS NULL AND EXISTS (SELECT 1 FROM fieldservice.visits v WHERE v.job_id = j.id
      AND v.status NOT IN ('completed', 'not_completed', 'cancelled')
      AND v.starts_at >= @from_at AND v.starts_at < @until_at)))
ORDER BY j.window_from, j.id
LIMIT @row_limit;

-- name: DoneJobs :many
-- Requested jobs done in [from, until), by when their last completed visit ended, at most row_limit: what a batch
-- bills. An occurrence's job is billed through its agreement, never here.
SELECT j.* FROM fieldservice.work_jobs j
WHERE j.deleted_at IS NULL AND j.status = 'done' AND j.source = 'request'
  AND (SELECT max(v.completed_at) FROM fieldservice.visits v
    WHERE v.job_id = j.id AND v.status = 'completed') >= sqlc.arg(from_at)::timestamptz
  AND (SELECT max(v.completed_at) FROM fieldservice.visits v
    WHERE v.job_id = j.id AND v.status = 'completed') < sqlc.arg(until_at)::timestamptz
ORDER BY j.id
LIMIT sqlc.arg(row_limit);
