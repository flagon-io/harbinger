-- name: CreateAddress :one
-- A new address, or none when the workspace has its match key already (or its ID): the caller then reads the one
-- there, so two saving one place at the same moment end up on one row.
INSERT INTO places.addresses (id, match_key, country, lines, unit, dependent_locality, locality, region, postal_code,
  sorting_code, created_by, updated_by)
VALUES (@id, @match_key, @country, @lines, @unit, @dependent_locality, @locality, @region, @postal_code, @sorting_code,
  @created_by, @created_by)
ON CONFLICT DO NOTHING
RETURNING *;

-- name: GetAddress :one
SELECT * FROM places.addresses WHERE id = @id;

-- name: AddressByMatchKey :one
SELECT * FROM places.addresses WHERE match_key = @match_key;

-- name: LockAddress :one
SELECT * FROM places.addresses WHERE id = @id FOR UPDATE;

-- name: LookupAddresses :many
SELECT * FROM places.addresses WHERE id = ANY(@ids::uuid[]) ORDER BY id;

-- name: ListAddresses :many
-- By ID, a page after the cursor's; with a box, only the points in it (the index's range, before the exact test).
SELECT * FROM places.addresses
WHERE (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
  AND (sqlc.narg(min_latitude)::double precision IS NULL OR (
    latitude BETWEEN sqlc.narg(min_latitude)::double precision AND sqlc.narg(max_latitude)::double precision
    AND longitude BETWEEN sqlc.narg(min_longitude)::double precision AND sqlc.narg(max_longitude)::double precision))
ORDER BY id
LIMIT @row_limit;

-- name: AddressChanges :many
-- The changes feed: every address written since the cursor, in the order written.
SELECT * FROM places.addresses
WHERE sqlc.narg(after_xid)::xid8 IS NULL
  OR (change_xid, id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid)
ORDER BY change_xid, id
LIMIT @row_limit;

-- name: SavePlacement :one
-- What geocoding and validation made of an address: its point, reference, standardized form, validation and zone.
UPDATE places.addresses SET
  latitude = @latitude, longitude = @longitude, precision = @precision, source = @source, geocoded_at = @geocoded_at,
  place_ref = @place_ref, place_ref_source = @place_ref_source, place_checked_at = @place_checked_at,
  standardized = @standardized, standardized_source = @standardized_source, standardized_until = @standardized_until,
  validation = @validation, validated_at = @validated_at, zone = @zone, jurisdiction = @jurisdiction,
  version = version + 1, updated_at = now(), updated_by = @updated_by, change_xid = pg_current_xact_id()
WHERE id = @id
RETURNING *;

-- name: AddGeocode :one
INSERT INTO places.geocodes (address_id, source, latitude, longitude, precision, place_ref, standardized, keepable,
  keep_until, fetched_at, created_by)
VALUES (@address_id, @source, @latitude, @longitude, @precision, @place_ref, @standardized, @keepable, @keep_until,
  @fetched_at, @created_by)
RETURNING *;

-- name: GeocodesOf :many
-- An address's observations, the newest first.
SELECT * FROM places.geocodes WHERE address_id = @address_id ORDER BY id DESC;

-- name: ListGeocodes :many
-- A page of an address's observations, the newest first, after the cursor's.
SELECT * FROM places.geocodes
WHERE address_id = @address_id AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: ExpiredGeocodes :many
-- Observations past what their license allows, a batch at a time: deleted, and their addresses' points chosen again.
SELECT * FROM places.geocodes WHERE keep_until <= @now::timestamptz ORDER BY keep_until LIMIT @row_limit;

-- name: DeleteGeocode :exec
DELETE FROM places.geocodes WHERE id = @id;

-- name: ExpiredStandardized :many
SELECT id FROM places.addresses WHERE standardized_until <= @now::timestamptz ORDER BY standardized_until LIMIT @row_limit;

-- name: StalePlaceRefs :many
-- The oldest place references checked before a year ago: a slice a day, so the whole table cycles within the year.
SELECT id FROM places.addresses
WHERE place_ref IS NOT NULL AND place_checked_at < @before::timestamptz
ORDER BY place_checked_at
LIMIT @row_limit;

-- name: Rechecks :many
-- Addresses no provider has confirmed, checked longest ago first: until one does.
SELECT id FROM places.addresses
WHERE validation IN ('customer_asserted', 'needs_review', 'unvalidated') AND (validated_at IS NULL OR validated_at < @before::timestamptz)
ORDER BY validated_at NULLS FIRST
LIMIT @row_limit;
