-- name: InsertAgreement :one
-- A create with a client's ID that's already there makes nothing: the caller reads the one it made (GetAgreement).
INSERT INTO agreements.agreements (
  id, customer_id, customer_name, place_id, address, longitude, latitude, service_id, service_name,
  visit_duration_seconds, recurrence, zone, initial_local, initial_amount, price_amount, currency, price_per,
  starts_on, ends_on, horizon_days, notes, created_by
) VALUES (
  sqlc.arg(id), sqlc.arg(customer_id), sqlc.arg(customer_name), sqlc.narg(place_id), sqlc.arg(address), sqlc.narg(longitude), sqlc.narg(latitude),
  sqlc.narg(service_id), sqlc.arg(service_name), sqlc.arg(visit_duration_seconds), sqlc.arg(recurrence), sqlc.arg(zone), sqlc.narg(initial_local),
  sqlc.narg(initial_amount), sqlc.arg(price_amount), sqlc.arg(currency), sqlc.arg(price_per), sqlc.arg(starts_on), sqlc.narg(ends_on), sqlc.arg(horizon_days),
  sqlc.arg(notes), sqlc.narg(created_by)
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
-- Every active or paused agreement after a key, a page at a time: what rolling visits forward walks.
SELECT * FROM agreements.agreements
WHERE deleted_at IS NULL AND status IN ('active', 'paused') AND id > sqlc.arg(after)
ORDER BY id
LIMIT sqlc.arg(row_limit);

-- name: UpdateAgreement :one
UPDATE agreements.agreements SET
  customer_name = sqlc.arg(customer_name), address = sqlc.arg(address), longitude = sqlc.narg(longitude), latitude = sqlc.narg(latitude),
  service_id = sqlc.narg(service_id), service_name = sqlc.arg(service_name), visit_duration_seconds = sqlc.arg(visit_duration_seconds),
  recurrence = sqlc.arg(recurrence), zone = sqlc.arg(zone), price_amount = sqlc.arg(price_amount), currency = sqlc.arg(currency), price_per = sqlc.arg(price_per),
  ends_on = sqlc.narg(ends_on), horizon_days = sqlc.arg(horizon_days), notes = sqlc.arg(notes),
  status = sqlc.arg(status), status_reason = sqlc.narg(status_reason), paused_until = sqlc.narg(paused_until),
  version = version + 1
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteAgreement :one
UPDATE agreements.agreements SET deleted_at = now(), version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING *;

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

-- name: InsertVisit :execrows
-- One visit per occurrence: making it again is nothing, unless a change to the agreement took it back (deleted_at),
-- when it comes back as the agreement now has it.
INSERT INTO agreements.visits AS v (
  agreement_id, occurrence, kind, scheduled_local, zone, scheduled_at, duration_seconds, service_name, customer_name,
  address, longitude, latitude, price_amount, currency
) VALUES (
  sqlc.arg(agreement_id), sqlc.arg(occurrence), sqlc.arg(kind), sqlc.arg(scheduled_local), sqlc.arg(zone),
  sqlc.arg(scheduled_at), sqlc.arg(duration_seconds), sqlc.arg(service_name), sqlc.arg(customer_name),
  sqlc.arg(address), sqlc.narg(longitude), sqlc.narg(latitude), sqlc.narg(price_amount), sqlc.arg(currency)
)
ON CONFLICT (tenant_id, agreement_id, occurrence) DO UPDATE SET
  deleted_at = NULL, status = 'scheduled', scheduled_local = excluded.scheduled_local, zone = excluded.zone,
  scheduled_at = excluded.scheduled_at, duration_seconds = excluded.duration_seconds,
  service_name = excluded.service_name, customer_name = excluded.customer_name, address = excluded.address,
  longitude = excluded.longitude, latitude = excluded.latitude, price_amount = excluded.price_amount,
  currency = excluded.currency, version = v.version + 1
WHERE v.deleted_at IS NOT NULL;

-- name: TakeBackFutureVisits :execrows
-- A change to an agreement's recurrence, service or place takes back its visits not yet assigned or started from a
-- time on, as tombstones; making visits again brings back those the agreement still has.
UPDATE agreements.visits SET deleted_at = now(), version = version + 1
WHERE agreement_id = sqlc.arg(agreement_id) AND status IN ('scheduled', 'cancelled') AND technician_id IS NULL
  AND scheduled_at >= sqlc.arg(from_at) AND deleted_at IS NULL;

-- name: CancelFutureVisits :execrows
-- An agreement paused or cancelled takes back its visits not yet started from a time on, keeping them as tombstones
-- of a kind: cancelled, with the reason on the agreement.
UPDATE agreements.visits SET status = 'cancelled', version = version + 1
WHERE agreement_id = sqlc.arg(agreement_id) AND status = 'scheduled' AND scheduled_at >= sqlc.arg(from_at) AND deleted_at IS NULL;

-- name: RestoreVisits :execrows
-- A paused agreement resumed brings back the visits its pause cancelled, from a time on.
UPDATE agreements.visits SET status = 'scheduled', version = version + 1
WHERE agreement_id = sqlc.arg(agreement_id) AND status = 'cancelled' AND scheduled_at >= sqlc.arg(from_at) AND deleted_at IS NULL;

-- name: GetVisit :one
SELECT * FROM agreements.visits WHERE id = sqlc.arg(id);

-- name: LockVisit :one
SELECT * FROM agreements.visits WHERE id = sqlc.arg(id) AND deleted_at IS NULL FOR UPDATE;

-- name: AgreementVisits :many
SELECT * FROM agreements.visits
WHERE agreement_id = sqlc.arg(agreement_id) AND deleted_at IS NULL
  AND (sqlc.narg(after_at)::timestamptz IS NULL
    OR (scheduled_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY scheduled_at, id
LIMIT sqlc.arg(row_limit);

-- name: ListVisits :many
-- Visits in a range of instants, narrowed to a technician or to those no one has yet, a page at a time.
SELECT * FROM agreements.visits
WHERE deleted_at IS NULL
  AND scheduled_at >= sqlc.arg(from_at) AND scheduled_at < sqlc.arg(until_at)
  AND (sqlc.narg(technician_id)::uuid IS NULL OR technician_id = sqlc.narg(technician_id)::uuid)
  AND (NOT sqlc.arg(unassigned)::boolean OR technician_id IS NULL)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
    OR (scheduled_at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY scheduled_at, id
LIMIT sqlc.arg(row_limit);

-- name: AssignVisit :one
UPDATE agreements.visits SET
  technician_id = sqlc.narg(technician_id), route_position = sqlc.narg(route_position),
  scheduled_local = sqlc.arg(scheduled_local), scheduled_at = sqlc.arg(scheduled_at), version = version + 1
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: SetVisitStatus :one
UPDATE agreements.visits SET
  status = sqlc.arg(status), started_at = coalesce(started_at, sqlc.narg(started_at)),
  completed_at = sqlc.narg(completed_at), version = version + 1
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: VisitChanges :many
SELECT * FROM agreements.visits
WHERE (changed_xact, id) > (sqlc.arg(xact)::text::xid8, sqlc.arg(id)::uuid)
  AND changed_xact < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(technician_id)::uuid IS NULL OR technician_id = sqlc.narg(technician_id)::uuid)
ORDER BY changed_xact, id
LIMIT sqlc.arg(row_limit);

-- name: InsertVisitEvent :execrows
-- Appended once: the client's ID again is nothing, so a replayed queue records it once.
INSERT INTO agreements.visit_events (
  id, visit_id, kind, recorded_at, longitude, latitude, accuracy_meters, actor_id, note, data
) VALUES (
  sqlc.arg(id), sqlc.arg(visit_id), sqlc.arg(kind), sqlc.arg(recorded_at), sqlc.narg(longitude), sqlc.narg(latitude), sqlc.narg(accuracy_meters),
  sqlc.narg(actor_id), sqlc.arg(note), sqlc.arg(data)
)
ON CONFLICT (tenant_id, id) DO NOTHING;

-- name: GetVisitEvent :one
SELECT * FROM agreements.visit_events WHERE id = sqlc.arg(id);

-- name: VisitEvents :many
SELECT * FROM agreements.visit_events
WHERE visit_id = sqlc.arg(visit_id) AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id LIMIT sqlc.arg(row_limit);

-- name: BillableAgreements :many
-- Agreements billed by the period, with a customer, running at some point in [from, until): Invoicing bills each
-- period that starts in the span.
SELECT * FROM agreements.agreements
WHERE deleted_at IS NULL AND status <> 'cancelled' AND price_per <> 'visit' AND customer_id IS NOT NULL
  AND starts_on < sqlc.arg(until_on)::date
  AND (ends_on IS NULL OR ends_on >= sqlc.arg(from_on)::date)
ORDER BY id
LIMIT sqlc.arg(row_limit);

-- name: BillableVisits :many
-- Visits completed in [from, until) on agreements billed by the visit, with a customer.
SELECT v.id, v.agreement_id, a.customer_id, a.place_id, v.service_name, v.price_amount, v.currency::text AS currency,
  v.completed_at
FROM agreements.visits v
JOIN agreements.agreements a ON a.id = v.agreement_id
WHERE v.deleted_at IS NULL AND v.status = 'completed' AND v.price_amount IS NOT NULL AND a.customer_id IS NOT NULL
  AND v.completed_at >= sqlc.arg(from_at)::timestamptz AND v.completed_at < sqlc.arg(until_at)::timestamptz
ORDER BY v.id
LIMIT sqlc.arg(row_limit);
