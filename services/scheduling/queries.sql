-- A deleted row is a tombstone: every read but the changes feeds passes it by.

-- name: CreateResource :one
-- A caller may name the ID (made on a device offline); one already taken writes nothing, and no row comes back.
INSERT INTO scheduling.resources (id, name, user_id, calendar, active, skills, licenses, home_longitude, home_latitude,
  create_digest, created_by, updated_by)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), @name, sqlc.narg(user_id), @calendar, @active, @skills::text[],
  @licenses, sqlc.narg(home_longitude), sqlc.narg(home_latitude), @create_digest, sqlc.narg(created_by),
  sqlc.narg(created_by))
ON CONFLICT ON CONSTRAINT resources_pkey DO NOTHING
RETURNING *;

-- name: GetResource :one
SELECT * FROM scheduling.resources WHERE id = @id AND deleted_at IS NULL;

-- name: LockResource :one
-- The resource's version, its row locked for the write that follows.
SELECT version FROM scheduling.resources WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: GetResources :many
SELECT * FROM scheduling.resources WHERE id = ANY(@ids::uuid[]) AND deleted_at IS NULL;

-- name: ListResources :many
SELECT * FROM scheduling.resources
WHERE deleted_at IS NULL
  AND (sqlc.narg(active)::boolean IS NULL OR active = sqlc.narg(active))
  AND (sqlc.narg(user_id)::uuid IS NULL OR user_id = sqlc.narg(user_id))
  AND (sqlc.narg(query)::text IS NULL OR lower(name) LIKE '%' || lower(sqlc.narg(query)) || '%')
  AND (sqlc.narg(after_name)::text IS NULL OR (lower(name), id) > (sqlc.narg(after_name)::text, sqlc.narg(after_id)::uuid))
ORDER BY lower(name), id
LIMIT @row_limit;

-- name: UpdateResource :one
UPDATE scheduling.resources
SET name = coalesce(sqlc.narg(name), name),
    user_id = CASE WHEN @clear_user_id::boolean THEN NULL ELSE coalesce(sqlc.narg(user_id), user_id) END,
    calendar = coalesce(sqlc.narg(calendar), calendar),
    active = coalesce(sqlc.narg(active), active),
    skills = coalesce(sqlc.narg(skills)::text[], skills),
    licenses = coalesce(sqlc.narg(licenses), licenses),
    home_longitude = CASE WHEN @clear_home::boolean THEN NULL ELSE coalesce(sqlc.narg(home_longitude), home_longitude) END,
    home_latitude = CASE WHEN @clear_home::boolean THEN NULL ELSE coalesce(sqlc.narg(home_latitude), home_latitude) END,
    version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by), updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: DeleteResource :execrows
UPDATE scheduling.resources
SET deleted_at = now(), version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL;

-- name: CountResourceBookings :one
-- The live bookings a resource has from now on, which keep it from being deleted.
SELECT count(*) FROM scheduling.bookings WHERE resource_id = @resource_id AND deleted_at IS NULL AND end_at > now();

-- name: ResourceChanges :many
-- The changes feed: every resource written since the cursor, tombstones too, in the order of the transactions that
-- wrote them, and only those older than every transaction still running, so nothing can commit behind the cursor.
SELECT * FROM scheduling.resources r
WHERE r.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (r.change_xid, r.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY r.change_xid, r.id
LIMIT @row_limit;

-- name: CreateBooking :one
INSERT INTO scheduling.bookings (id, resource_id, start_local, end_local, zone, start_at, end_at, title, subject_object,
  subject_id, subject_prefix, create_digest, created_by, updated_by)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), @resource_id, @start_local, @end_local, @zone, @start_at, @end_at,
  @title, sqlc.narg(subject_object), sqlc.narg(subject_id), sqlc.narg(subject_prefix), @create_digest, sqlc.narg(created_by),
  sqlc.narg(created_by))
ON CONFLICT ON CONSTRAINT bookings_pkey DO NOTHING
RETURNING id, tenant_id, resource_id, start_local, end_local, zone, start_at, end_at, title, subject_object, subject_id, subject_prefix,
  version, change_xid, deleted_at, created_at, updated_at;

-- name: GetBooking :one
SELECT id, tenant_id, resource_id, start_local, end_local, zone, start_at, end_at, title, subject_object, subject_id, subject_prefix,
  version, change_xid, deleted_at, created_at, updated_at
FROM scheduling.bookings WHERE id = @id AND deleted_at IS NULL;

-- name: LockBooking :one
SELECT version FROM scheduling.bookings WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: ListBookings :many
-- Bookings meeting [from, to), by start: a day's board, a person's route, a record's visits.
SELECT id, tenant_id, resource_id, start_local, end_local, zone, start_at, end_at, title, subject_object, subject_id, subject_prefix,
  version, change_xid, deleted_at, created_at, updated_at
FROM scheduling.bookings
WHERE deleted_at IS NULL
  AND (sqlc.narg(starts_before)::timestamptz IS NULL OR start_at < sqlc.narg(starts_before))
  AND (sqlc.narg(ends_after)::timestamptz IS NULL OR end_at > sqlc.narg(ends_after))
  AND (cardinality(@resource_ids::uuid[]) = 0 OR resource_id = ANY(@resource_ids::uuid[]))
  AND (sqlc.narg(subject_object)::text IS NULL OR (subject_object = sqlc.narg(subject_object)
    AND subject_id = sqlc.narg(subject_id)::uuid))
  AND (sqlc.narg(after_start)::timestamptz IS NULL OR (start_at, id) > (sqlc.narg(after_start)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY start_at, id
LIMIT @row_limit;

-- name: BusyBetween :many
-- The live bookings of these resources meeting [from, to): what open slots step around.
SELECT resource_id, start_at, end_at FROM scheduling.bookings
WHERE deleted_at IS NULL AND resource_id = ANY(@resource_ids::uuid[]) AND start_at < @to_at AND end_at > @from_at
ORDER BY resource_id, start_at;

-- name: UpdateBooking :one
UPDATE scheduling.bookings
SET resource_id = @resource_id, start_local = @start_local, end_local = @end_local, zone = @zone, start_at = @start_at,
    end_at = @end_at, title = @title, version = version + 1, change_xid = pg_current_xact_id(),
    updated_by = sqlc.narg(updated_by), updated_at = now()
WHERE id = @id AND deleted_at IS NULL
RETURNING id, tenant_id, resource_id, start_local, end_local, zone, start_at, end_at, title, subject_object, subject_id, subject_prefix,
  version, change_xid, deleted_at, created_at, updated_at;

-- name: DeleteBooking :execrows
UPDATE scheduling.bookings
SET deleted_at = now(), version = version + 1, change_xid = pg_current_xact_id(), updated_by = sqlc.narg(updated_by),
    updated_at = now()
WHERE id = @id AND deleted_at IS NULL;

-- name: BookingChanges :many
SELECT id, tenant_id, resource_id, start_local, end_local, zone, start_at, end_at, title, subject_object, subject_id, subject_prefix,
  version, change_xid, deleted_at, created_at, updated_at
FROM scheduling.bookings b
WHERE b.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (b.change_xid, b.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY b.change_xid, b.id
LIMIT @row_limit;

-- name: ResourcesOnRoster :many
-- The active resources named, or those of the members named: who a route plan may plan a day for.
SELECT * FROM scheduling.resources
WHERE deleted_at IS NULL AND active
  AND (id = ANY(@ids::uuid[]) OR user_id = ANY(@user_ids::uuid[]))
ORDER BY lower(name), id;

-- name: SubjectBookings :many
-- The live bookings for one object's records starting in [from, until), by start: a day's visits of every job.
SELECT id, tenant_id, resource_id, start_local, end_local, zone, start_at, end_at, title, subject_object, subject_id, subject_prefix,
  version, change_xid, deleted_at, created_at, updated_at
FROM scheduling.bookings
WHERE deleted_at IS NULL AND subject_object = @subject_object AND start_at >= @from_at AND start_at < @until_at
ORDER BY start_at, id
LIMIT @row_limit;

-- name: ResourceDigest :one
-- The fingerprint of the create that made a resource, deleted or not.
SELECT create_digest FROM scheduling.resources WHERE id = @id;

-- name: BookingDigest :one
SELECT create_digest FROM scheduling.bookings WHERE id = @id;

-- name: GetBookings :many
SELECT id, tenant_id, resource_id, start_local, end_local, zone, start_at, end_at, title, subject_object, subject_id, subject_prefix,
  version, change_xid, deleted_at, created_at, updated_at
FROM scheduling.bookings WHERE id = ANY(@ids::uuid[]) AND deleted_at IS NULL;

-- name: SeedResource :exec
-- A seeded resource (internal/seed), made if it isn't there, nor its member's another; with reset, put back as
-- written, out of the trash, unless its member has another meanwhile.
INSERT INTO scheduling.resources (id, name, user_id, calendar)
VALUES (@id, @name, sqlc.narg(user_id), @calendar)
ON CONFLICT DO NOTHING;

-- name: ResetResource :exec
UPDATE scheduling.resources r
SET name = @name, user_id = sqlc.narg(user_id), calendar = @calendar, active = true, deleted_at = NULL,
    version = r.version + 1, change_xid = pg_current_xact_id(), updated_at = now()
WHERE r.id = @id AND NOT EXISTS (
  SELECT 1 FROM scheduling.resources o
  WHERE o.id <> r.id AND o.user_id = sqlc.narg(user_id) AND o.deleted_at IS NULL);

-- name: SeedBooking :exec
-- A seeded booking (internal/seed), made if it isn't there and its time is free; with reset, put back as written
-- when its time is free.
INSERT INTO scheduling.bookings (id, resource_id, start_local, end_local, zone, start_at, end_at, title, subject_object,
  subject_id, subject_prefix)
VALUES (@id, @resource_id, @start_local, @end_local, @zone, @start_at, @end_at, @title, sqlc.narg(subject_object),
  sqlc.narg(subject_id), sqlc.narg(subject_prefix))
ON CONFLICT DO NOTHING;

-- name: ResetBooking :exec
UPDATE scheduling.bookings b
SET resource_id = @resource_id, start_local = @start_local, end_local = @end_local, zone = @zone,
    start_at = @start_at, end_at = @end_at, title = @title, deleted_at = NULL, version = b.version + 1,
    change_xid = pg_current_xact_id(), updated_at = now()
WHERE b.id = @id AND NOT EXISTS (
  SELECT 1 FROM scheduling.bookings o
  WHERE o.id <> b.id AND o.resource_id = @resource_id AND o.deleted_at IS NULL
    AND o.period && tstzrange(@start_at::timestamptz, @end_at::timestamptz, '[)'));
