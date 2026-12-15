-- name: InsertAgreement :one
-- A create with a client's ID that's already there makes nothing: the caller reads the one it made (GetAgreement).
INSERT INTO agreements.agreements (
  id, customer_id, customer_name, place_id, address, longitude, latitude, service_id, service_name,
  visit_duration_seconds, recurrence, zone, initial_local, initial_amount, price_amount, currency, price_per,
  starts_on, ends_on, horizon_days, job_horizon_days, arrival_window_seconds, notes, created_by
) VALUES (
  sqlc.arg(id), sqlc.arg(customer_id), sqlc.arg(customer_name), sqlc.narg(place_id), sqlc.arg(address), sqlc.narg(longitude), sqlc.narg(latitude),
  sqlc.narg(service_id), sqlc.arg(service_name), sqlc.arg(visit_duration_seconds), sqlc.arg(recurrence), sqlc.arg(zone), sqlc.narg(initial_local),
  sqlc.narg(initial_amount), sqlc.arg(price_amount), sqlc.arg(currency), sqlc.arg(price_per), sqlc.arg(starts_on), sqlc.narg(ends_on), sqlc.arg(horizon_days),
  sqlc.arg(job_horizon_days), sqlc.narg(arrival_window_seconds), sqlc.arg(notes), sqlc.narg(created_by)
)
ON CONFLICT (tenant_id, id) DO NOTHING
RETURNING id;

-- name: GetAgreement :one
SELECT * FROM agreements.agreements WHERE id = sqlc.arg(id);

-- name: LockAgreement :one
SELECT * FROM agreements.agreements WHERE id = sqlc.arg(id) AND deleted_at IS NULL FOR UPDATE;

-- name: ListAgreements :many
-- Newest first, a page at a time; narrowed to a customer, a status, or a search of the customer, service and address.
SELECT * FROM agreements.agreements
WHERE deleted_at IS NULL
  AND (sqlc.narg(customer_id)::uuid IS NULL OR customer_id = sqlc.narg(customer_id)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(q)::text IS NULL OR customer_name ILIKE '%' || sqlc.narg(q)::text || '%'
    OR service_name ILIKE '%' || sqlc.narg(q)::text || '%' OR address::text ILIKE '%' || sqlc.narg(q)::text || '%')
  AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(row_limit);

-- name: ActiveAgreements :many
-- Every active or paused agreement after a key, a page at a time: what rolling occurrences forward walks.
SELECT * FROM agreements.agreements
WHERE deleted_at IS NULL AND status IN ('active', 'paused') AND id > sqlc.arg(after)
ORDER BY id
LIMIT sqlc.arg(row_limit);

-- name: UpdateAgreement :one
UPDATE agreements.agreements SET
  customer_id = sqlc.narg(customer_id), place_id = sqlc.narg(place_id),
  customer_name = sqlc.arg(customer_name), address = sqlc.arg(address), longitude = sqlc.narg(longitude), latitude = sqlc.narg(latitude),
  service_id = sqlc.narg(service_id), service_name = sqlc.arg(service_name), visit_duration_seconds = sqlc.arg(visit_duration_seconds),
  recurrence = sqlc.arg(recurrence), zone = sqlc.arg(zone), price_amount = sqlc.arg(price_amount), currency = sqlc.arg(currency), price_per = sqlc.arg(price_per),
  ends_on = sqlc.narg(ends_on), horizon_days = sqlc.arg(horizon_days), job_horizon_days = sqlc.arg(job_horizon_days),
  arrival_window_seconds = sqlc.narg(arrival_window_seconds), notes = sqlc.arg(notes),
  status = sqlc.arg(status), status_reason = sqlc.narg(status_reason), paused_until = sqlc.narg(paused_until),
  version = version + 1
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteAgreement :one
UPDATE agreements.agreements SET deleted_at = now(), version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING *;

-- name: RestoreSeededAgreement :execrows
-- A seeded agreement someone deleted, back out of the trash: what seeding's reset does, before its status is put back.
UPDATE agreements.agreements SET deleted_at = NULL, version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NOT NULL;

-- name: AgreementChanges :many
-- What changed after the cursor, tombstones included, in commit order, never past the oldest transaction still
-- running: one committing late can't land behind a cursor already handed out.
SELECT * FROM agreements.agreements
WHERE (changed_xact, id) > (sqlc.arg(xact)::text::xid8, sqlc.arg(id)::uuid)
  AND changed_xact < pg_snapshot_xmin(pg_current_snapshot())
ORDER BY changed_xact, id
LIMIT sqlc.arg(row_limit);

-- name: AddHistory :exec
INSERT INTO agreements.history (agreement_id, kind, reason, actor_id)
VALUES (sqlc.arg(agreement_id), sqlc.arg(kind), sqlc.narg(reason), sqlc.narg(actor_id));

-- name: History :many
SELECT * FROM agreements.history
WHERE agreement_id = sqlc.arg(agreement_id) AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC LIMIT sqlc.arg(row_limit);

-- name: InsertOccurrence :execrows
-- One occurrence per occurrence of the recurrence: making it again is nothing, unless a change to the agreement took it
-- back (deleted_at), when it comes back upcoming, as the agreement now has it, keeping the job it had.
INSERT INTO agreements.visits AS v (
  agreement_id, occurrence, kind, scheduled_local, zone, scheduled_at, duration_seconds, service_name, customer_name,
  address, longitude, latitude, price_amount, currency
) VALUES (
  sqlc.arg(agreement_id), sqlc.arg(occurrence), sqlc.arg(kind), sqlc.arg(scheduled_local), sqlc.arg(zone),
  sqlc.arg(scheduled_at), sqlc.arg(duration_seconds), sqlc.arg(service_name), sqlc.arg(customer_name),
  sqlc.arg(address), sqlc.narg(longitude), sqlc.narg(latitude), sqlc.narg(price_amount), sqlc.arg(currency)
)
ON CONFLICT (tenant_id, agreement_id, occurrence) DO UPDATE SET
  deleted_at = NULL, status = 'upcoming', scheduled_local = excluded.scheduled_local, zone = excluded.zone,
  scheduled_at = excluded.scheduled_at, duration_seconds = excluded.duration_seconds,
  service_name = excluded.service_name, customer_name = excluded.customer_name, address = excluded.address,
  longitude = excluded.longitude, latitude = excluded.latitude, price_amount = excluded.price_amount,
  currency = excluded.currency, field_visit_id = NULL, visit_status = NULL, status_reason = NULL,
  version = v.version + 1
WHERE v.deleted_at IS NOT NULL;

-- name: TakeBackFutureOccurrences :execrows
-- A change to an agreement's recurrence, service or place takes back its occurrences nobody is booked for yet, from a
-- time on, as tombstones; making them again brings back those the agreement still has. Their jobs are withdrawn.
UPDATE agreements.visits SET deleted_at = now(), version = version + 1
WHERE agreement_id = sqlc.arg(agreement_id) AND status IN ('upcoming', 'open', 'cancelled')
  AND scheduled_at >= sqlc.arg(from_at) AND deleted_at IS NULL;

-- name: CancelFutureOccurrences :execrows
-- An agreement paused or cancelled takes back its occurrences not yet done from a time on: cancelled, with the reason
-- on the agreement, and their jobs with them.
UPDATE agreements.visits SET status = 'cancelled', version = version + 1
WHERE agreement_id = sqlc.arg(agreement_id) AND status IN ('upcoming', 'open', 'booked')
  AND scheduled_at >= sqlc.arg(from_at) AND deleted_at IS NULL;

-- name: RestoreOccurrences :execrows
-- A paused agreement resumed brings back the occurrences its pause cancelled, from a time on.
UPDATE agreements.visits SET status = 'upcoming', field_visit_id = NULL, visit_status = NULL, status_reason = NULL,
  version = version + 1
WHERE agreement_id = sqlc.arg(agreement_id) AND status = 'cancelled' AND scheduled_at >= sqlc.arg(from_at)
  AND deleted_at IS NULL;

-- name: MarkMissed :execrows
-- Occurrences still owed whose make-up window has closed: the agreement's next occurrence has come.
UPDATE agreements.visits v SET status = 'missed', version = version + 1
WHERE v.agreement_id = sqlc.arg(agreement_id) AND v.status IN ('upcoming', 'open', 'booked') AND v.deleted_at IS NULL
  AND EXISTS (SELECT 1 FROM agreements.visits n
    WHERE n.agreement_id = v.agreement_id AND n.deleted_at IS NULL AND n.status <> 'cancelled'
      AND n.scheduled_at > v.scheduled_at AND n.scheduled_at <= sqlc.arg(now_at));

-- name: GetOccurrence :one
SELECT * FROM agreements.visits WHERE id = sqlc.arg(id);

-- name: LockOccurrence :one
-- An occurrence, a tombstone's too, locked for the write that follows.
SELECT * FROM agreements.visits WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: AgreementOccurrences :many
SELECT * FROM agreements.visits
WHERE agreement_id = sqlc.arg(agreement_id) AND deleted_at IS NULL
  AND (sqlc.narg(after_at)::timestamptz IS NULL
    OR (scheduled_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY scheduled_at, id
LIMIT sqlc.arg(row_limit);

-- name: ListOccurrences :many
-- Occurrences in a range of instants, narrowed to statuses and agreements, a page at a time; with first, only each
-- agreement's first in the range.
SELECT v.* FROM agreements.visits v
WHERE v.deleted_at IS NULL
  AND v.scheduled_at >= sqlc.arg(from_at) AND v.scheduled_at < sqlc.arg(until_at)
  AND (cardinality(sqlc.arg(statuses)::text[]) = 0 OR v.status = ANY(sqlc.arg(statuses)::text[]))
  AND (cardinality(sqlc.arg(agreement_ids)::uuid[]) = 0 OR v.agreement_id = ANY(sqlc.arg(agreement_ids)::uuid[]))
  AND (NOT sqlc.arg(first)::boolean OR NOT EXISTS (
    SELECT 1 FROM agreements.visits e
    WHERE e.agreement_id = v.agreement_id AND e.deleted_at IS NULL AND e.scheduled_at >= sqlc.arg(from_at)
      AND (cardinality(sqlc.arg(statuses)::text[]) = 0 OR e.status = ANY(sqlc.arg(statuses)::text[]))
      AND (e.scheduled_at, e.id) < (v.scheduled_at, v.id)))
  AND (sqlc.narg(after_at)::timestamptz IS NULL
    OR (v.scheduled_at, v.id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY v.scheduled_at, v.id
LIMIT sqlc.arg(row_limit);

-- name: OccurrenceChanges :many
SELECT * FROM agreements.visits
WHERE (changed_xact, id) > (sqlc.arg(xact)::text::xid8, sqlc.arg(id)::uuid)
  AND changed_xact < pg_snapshot_xmin(pg_current_snapshot())
ORDER BY changed_xact, id
LIMIT sqlc.arg(row_limit);

-- name: JobsToSync :many
-- An agreement's occurrences Field service should hear about: those coming inside its job horizon without a job yet,
-- and those whose job Field service hasn't seen this version of.
SELECT * FROM agreements.visits
WHERE agreement_id = sqlc.arg(agreement_id) AND (
  (job_id IS NULL AND deleted_at IS NULL AND status = 'upcoming'
    AND scheduled_at >= sqlc.arg(from_at) AND scheduled_at < sqlc.arg(until_at))
  OR (job_id IS NOT NULL AND job_synced_version < version))
ORDER BY scheduled_at, id
LIMIT sqlc.arg(row_limit);

-- name: PastDue :many
-- An agreement's occurrences still owed and past due, with a job: the roll asks Field service how they went, in case
-- an event was missed.
SELECT * FROM agreements.visits
WHERE agreement_id = sqlc.arg(agreement_id) AND job_id IS NOT NULL AND deleted_at IS NULL
  AND status IN ('open', 'booked') AND scheduled_at < sqlc.arg(before_at)
ORDER BY scheduled_at, id
LIMIT sqlc.arg(row_limit);

-- name: ReserveJob :one
-- The job an occurrence will have, its ID made here before Field service is asked, or the one it has: the same ID
-- on every retry, and beside a call running at once.
UPDATE agreements.visits SET job_id = coalesce(job_id, sqlc.arg(job_id)) WHERE id = sqlc.arg(id) RETURNING job_id;

-- name: Synced :one
-- What Field service answered for an occurrence, as of the version sent: its job, and the state it's in.
UPDATE agreements.visits SET
  job_id = coalesce(sqlc.narg(job_id), job_id), status = sqlc.arg(status),
  field_visit_id = coalesce(sqlc.narg(field_visit_id), field_visit_id),
  visit_status = coalesce(sqlc.narg(visit_status), visit_status),
  resource_id = coalesce(sqlc.narg(resource_id), resource_id),
  status_reason = sqlc.narg(status_reason),
  completed_at = coalesce(completed_at, sqlc.narg(completed_at)),
  version = CASE WHEN (status, status_reason) IS NOT DISTINCT FROM (sqlc.arg(status)::text, sqlc.narg(status_reason)::text)
    THEN version ELSE version + 1 END,
  job_synced_version = CASE WHEN (status, status_reason) IS NOT DISTINCT FROM
    (sqlc.arg(status)::text, sqlc.narg(status_reason)::text) THEN version ELSE version + 1 END
WHERE id = sqlc.arg(id) AND version = sqlc.arg(version)
RETURNING *;

-- name: ApplyOutcome :one
-- How the occurrence's visit went, from Field service's events: newer than what it holds, or nothing.
UPDATE agreements.visits SET
  status = sqlc.arg(status), field_visit_id = sqlc.arg(field_visit_id), visit_status = sqlc.arg(visit_status),
  resource_id = sqlc.narg(resource_id), status_reason = sqlc.narg(status_reason), outcome_version = sqlc.arg(outcome_version),
  completed_at = coalesce(sqlc.narg(completed_at), completed_at),
  job_synced_version = CASE WHEN job_synced_version = version THEN version + 1 ELSE job_synced_version END,
  version = version + 1
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: BillableAgreements :many
-- Agreements billed by the period, with a customer, running at some point in [from, until): Invoicing bills each
-- period that starts in the span.
SELECT * FROM agreements.agreements
WHERE deleted_at IS NULL AND status <> 'cancelled' AND price_per <> 'visit' AND customer_id IS NOT NULL
  AND starts_on < sqlc.arg(until_on)::date
  AND (ends_on IS NULL OR ends_on >= sqlc.arg(from_on)::date)
ORDER BY id
LIMIT sqlc.arg(row_limit);

-- name: BillableOccurrences :many
-- Occurrences completed in [from, until) on agreements billed by the visit, with a customer: completed, and when, as
-- Field service's events said of the occurrence's visit.
SELECT o.id, o.agreement_id, a.customer_id, a.place_id, o.service_name, o.price_amount, o.currency::text AS currency,
  o.completed_at
FROM agreements.visits o
JOIN agreements.agreements a ON a.id = o.agreement_id
WHERE o.deleted_at IS NULL AND o.status = 'completed' AND o.price_amount IS NOT NULL AND a.customer_id IS NOT NULL
  AND o.completed_at >= sqlc.arg(from_at)::timestamptz AND o.completed_at < sqlc.arg(until_at)::timestamptz
ORDER BY o.id
LIMIT sqlc.arg(row_limit);

-- name: AgreementsWrittenHere :many
-- The agreements this transaction wrote, for the events it records about them: none when it has written nothing.
SELECT * FROM agreements.agreements
WHERE changed_xact = pg_current_xact_id_if_assigned()
ORDER BY id;

-- name: OccurrencesWrittenHere :many
-- The occurrences this transaction wrote, with their agreement's customer: for the events it records about them.
SELECT sqlc.embed(v), a.customer_id AS agreement_customer_id
FROM agreements.visits v
JOIN agreements.agreements a ON a.id = v.agreement_id
WHERE v.changed_xact = pg_current_xact_id_if_assigned()
ORDER BY v.id;

-- name: OccurrencesByID :many
-- These occurrences, with their agreement's customer: for the events the follower records about what it wrote.
SELECT sqlc.embed(v), a.customer_id AS agreement_customer_id
FROM agreements.visits v
JOIN agreements.agreements a ON a.id = v.agreement_id
WHERE v.id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY v.id;
