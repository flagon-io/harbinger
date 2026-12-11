-- name: InsertJurisdiction :execrows
-- A create with a client's ID that's already there makes nothing: the caller reads the one it made (GetJurisdiction).
INSERT INTO applicationrecords.jurisdictions (id, code, name, required_fields, retention_years, create_digest)
VALUES (sqlc.arg(id), sqlc.arg(code), sqlc.arg(name), sqlc.arg(required_fields)::text[], sqlc.arg(retention_years),
  sqlc.arg(create_digest))
ON CONFLICT (tenant_id, id) DO NOTHING;

-- name: GetJurisdiction :one
SELECT * FROM applicationrecords.jurisdictions WHERE id = sqlc.arg(id);

-- name: LockJurisdiction :one
SELECT * FROM applicationrecords.jurisdictions WHERE id = sqlc.arg(id) AND deleted_at IS NULL FOR UPDATE;

-- name: JurisdictionByCode :one
-- The live jurisdiction with a code, locked against a change while a record is checked against it.
SELECT * FROM applicationrecords.jurisdictions WHERE code = sqlc.arg(code) AND deleted_at IS NULL FOR SHARE;

-- name: ListJurisdictions :many
-- By code, a page at a time.
SELECT * FROM applicationrecords.jurisdictions
WHERE deleted_at IS NULL AND (sqlc.narg(after)::text IS NULL OR code > sqlc.narg(after)::text)
ORDER BY code
LIMIT sqlc.arg(row_limit);

-- name: UpdateJurisdiction :one
UPDATE applicationrecords.jurisdictions SET
  code = sqlc.arg(code), name = sqlc.arg(name), required_fields = sqlc.arg(required_fields)::text[],
  retention_years = sqlc.arg(retention_years), version = version + 1
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteJurisdiction :execrows
UPDATE applicationrecords.jurisdictions SET deleted_at = now(), version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: JurisdictionChanges :many
-- What changed after the cursor, tombstones included, in commit order, never past the oldest transaction still
-- running: one committing late can't land behind a cursor already handed out.
SELECT * FROM applicationrecords.jurisdictions
WHERE (changed_xact, id) > (sqlc.arg(xact)::text::xid8, sqlc.arg(id)::uuid)
  AND changed_xact < pg_snapshot_xmin(pg_current_snapshot())
ORDER BY changed_xact, id
LIMIT sqlc.arg(row_limit);

-- name: InsertRecord :execrows
-- Appended once: the client's ID again makes nothing, and the caller reads what it made (GetRecord).
INSERT INTO applicationrecords.records (
  id, corrects_id, jurisdiction, product_item_id, product_name, product_registration_number,
  product_active_ingredient, amount_value, amount_unit, rate_value, rate_unit, area_value, area_unit, target, method,
  temperature_value, temperature_unit, wind_speed_value, wind_speed_unit, wind_direction, weather_conditions,
  applied_at, zone, applicator_id, applicator_name, applicator_license, customer_id, customer_name, place_id, address,
  longitude, latitude, visit_id, notes, recorded_at, recorded_longitude, recorded_latitude, recorded_accuracy_meters,
  created_by, create_digest, job_id, location
) VALUES (
  sqlc.arg(id), sqlc.narg(corrects_id), sqlc.arg(jurisdiction), sqlc.narg(product_item_id), sqlc.arg(product_name),
  sqlc.arg(product_registration_number), sqlc.arg(product_active_ingredient), sqlc.arg(amount_value),
  sqlc.arg(amount_unit), sqlc.narg(rate_value), sqlc.narg(rate_unit), sqlc.narg(area_value), sqlc.narg(area_unit),
  sqlc.arg(target), sqlc.arg(method), sqlc.narg(temperature_value), sqlc.narg(temperature_unit),
  sqlc.narg(wind_speed_value), sqlc.narg(wind_speed_unit), sqlc.arg(wind_direction), sqlc.arg(weather_conditions),
  sqlc.arg(applied_at), sqlc.arg(zone), sqlc.narg(applicator_id), sqlc.arg(applicator_name),
  sqlc.arg(applicator_license), sqlc.narg(customer_id), sqlc.arg(customer_name), sqlc.narg(place_id),
  sqlc.narg(address), sqlc.narg(longitude), sqlc.narg(latitude), sqlc.narg(visit_id), sqlc.arg(notes),
  sqlc.arg(recorded_at), sqlc.narg(recorded_longitude), sqlc.narg(recorded_latitude),
  sqlc.narg(recorded_accuracy_meters), sqlc.narg(created_by), sqlc.arg(create_digest), sqlc.narg(job_id),
  sqlc.arg(location)
)
ON CONFLICT (tenant_id, id) DO NOTHING;

-- name: GetRecord :one
-- A record, and the newest record correcting it, if one does.
-- corrected_by is the nil UUID for none.
SELECT sqlc.embed(r), coalesce(cb.id, '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS corrected_by
FROM applicationrecords.records r
LEFT JOIN LATERAL (
  SELECT c.id FROM applicationrecords.records c WHERE c.corrects_id = r.id ORDER BY c.id DESC LIMIT 1
) cb ON true
WHERE r.id = sqlc.arg(id);

-- name: RecordExists :one
SELECT EXISTS (SELECT 1 FROM applicationrecords.records WHERE id = sqlc.arg(id));

-- name: ListRecords :many
-- Newest first, a page at a time: the latest of each chain of corrections, unless it asks for the corrected too;
-- narrowed to a jurisdiction, a visit, a job, who applied it, what was applied, and when it was applied.
-- corrected_by is the nil UUID for none.
SELECT sqlc.embed(r), coalesce(cb.id, '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS corrected_by
FROM applicationrecords.records r
LEFT JOIN LATERAL (
  SELECT c.id FROM applicationrecords.records c WHERE c.corrects_id = r.id ORDER BY c.id DESC LIMIT 1
) cb ON true
WHERE (sqlc.arg(include_corrected)::boolean
    OR NOT EXISTS (SELECT 1 FROM applicationrecords.records c WHERE c.corrects_id = r.id))
  AND (sqlc.narg(jurisdiction)::text IS NULL OR r.jurisdiction = sqlc.narg(jurisdiction)::text)
  AND (sqlc.narg(visit_id)::uuid IS NULL OR r.visit_id = sqlc.narg(visit_id)::uuid)
  AND (sqlc.narg(job_id)::uuid IS NULL OR r.job_id = sqlc.narg(job_id)::uuid)
  AND (sqlc.narg(applicator_id)::uuid IS NULL OR r.applicator_id = sqlc.narg(applicator_id)::uuid)
  AND (sqlc.narg(product_item_id)::uuid IS NULL OR r.product_item_id = sqlc.narg(product_item_id)::uuid)
  AND (sqlc.narg(applied_from)::timestamptz IS NULL OR r.applied_at >= sqlc.narg(applied_from)::timestamptz)
  AND (sqlc.narg(applied_until)::timestamptz IS NULL OR r.applied_at < sqlc.narg(applied_until)::timestamptz)
  AND (sqlc.narg(after)::uuid IS NULL OR r.id < sqlc.narg(after)::uuid)
ORDER BY r.id DESC
LIMIT sqlc.arg(row_limit);

-- name: ReportRecords :many
-- A jurisdiction's records applied in a window, the latest of each chain alone, by when they were applied, a batch
-- at a time after a key.
SELECT r.* FROM applicationrecords.records r
WHERE r.jurisdiction = sqlc.arg(jurisdiction)
  AND r.applied_at >= sqlc.arg(from_at) AND r.applied_at < sqlc.arg(until_at)
  AND NOT EXISTS (SELECT 1 FROM applicationrecords.records c WHERE c.corrects_id = r.id)
  AND (sqlc.narg(after_at)::timestamptz IS NULL
    OR (r.applied_at, r.id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY r.applied_at, r.id
LIMIT sqlc.arg(row_limit);

-- name: RecordChanges :many
-- Every record made after the cursor, in commit order, never past the oldest transaction still running. Records are
-- never changed, so each appears once: a correction is a new record naming the one it corrects.
SELECT * FROM applicationrecords.records
WHERE (changed_xact, id) > (sqlc.arg(xact)::text::xid8, sqlc.arg(id)::uuid)
  AND changed_xact < pg_snapshot_xmin(pg_current_snapshot())
ORDER BY changed_xact, id
LIMIT sqlc.arg(row_limit);
