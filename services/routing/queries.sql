-- name: InsertTerritory :execrows
-- A territory by the client's ID, unless that ID is taken: none inserted then, and the caller looks.
INSERT INTO routing.territories (id, name, color, postal_codes, area, route_days, technician_ids, depot_longitude,
  depot_latitude)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(color), sqlc.arg(postal_codes)::text[], sqlc.narg(area),
  sqlc.arg(route_days)::smallint[], sqlc.arg(technician_ids)::uuid[], sqlc.narg(depot_longitude),
  sqlc.narg(depot_latitude))
ON CONFLICT (tenant_id, id) DO NOTHING;

-- name: GetTerritory :one
-- A territory, deleted or not.
SELECT * FROM routing.territories WHERE id = sqlc.arg(id);

-- name: LockTerritory :one
-- A live territory, locked for a change.
SELECT * FROM routing.territories WHERE id = sqlc.arg(id) AND deleted_at IS NULL FOR UPDATE;

-- name: ListTerritories :many
-- Live territories by name, a page at a time.
SELECT * FROM routing.territories
WHERE deleted_at IS NULL
  AND (sqlc.narg(after_id)::uuid IS NULL
    OR (lower(name), id) > (sqlc.narg(after_name)::text, sqlc.narg(after_id)::uuid))
ORDER BY lower(name), id
LIMIT sqlc.arg(row_limit);

-- name: AllTerritories :many
-- Every live territory, for placing visits: a workspace has a handful.
SELECT * FROM routing.territories WHERE deleted_at IS NULL ORDER BY lower(name), id LIMIT 500;

-- name: UpdateTerritory :one
UPDATE routing.territories SET
  name = sqlc.arg(name), color = sqlc.arg(color), postal_codes = sqlc.arg(postal_codes)::text[],
  area = sqlc.narg(area), route_days = sqlc.arg(route_days)::smallint[],
  technician_ids = sqlc.arg(technician_ids)::uuid[], depot_longitude = sqlc.narg(depot_longitude),
  depot_latitude = sqlc.narg(depot_latitude), version = version + 1
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: RestoreSeededTerritory :execrows
-- A seeded territory someone deleted, back out of the trash: what seeding's reset does before putting it back.
UPDATE routing.territories SET deleted_at = NULL, version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NOT NULL;

-- name: DeleteTerritory :exec
UPDATE routing.territories SET deleted_at = now(), version = version + 1 WHERE id = sqlc.arg(id);

-- name: TerritoryChanges :many
-- Territories written after the cursor, by the transactions older than every one still running.
SELECT * FROM routing.territories
WHERE (changed_xact, id) > (sqlc.arg(xact)::text::xid8, sqlc.arg(id)::uuid)
  AND changed_xact < pg_snapshot_xmin(pg_current_snapshot())
ORDER BY changed_xact, id
LIMIT sqlc.arg(row_limit);

-- name: InsertPlan :execrows
INSERT INTO routing.plans (id, day, zone, territory_id, technician_ids, resource_ids, depot_longitude, depot_latitude,
  shift_start, shift_end, applied, applied_at, applied_by, travel, routes, unassigned, off, created_by)
VALUES (sqlc.arg(id), sqlc.arg(day), sqlc.arg(zone), sqlc.narg(territory_id), sqlc.arg(technician_ids)::uuid[],
  sqlc.arg(resource_ids)::uuid[], sqlc.arg(depot_longitude), sqlc.arg(depot_latitude), sqlc.arg(shift_start),
  sqlc.arg(shift_end), sqlc.arg(applied), sqlc.narg(applied_at), sqlc.narg(created_by), sqlc.arg(travel),
  sqlc.arg(routes), sqlc.arg(unassigned), sqlc.arg(off), sqlc.narg(created_by))
ON CONFLICT (tenant_id, id) DO NOTHING;

-- name: LockPlan :one
SELECT * FROM routing.plans WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: ApplyPlan :execrows
-- A plan made without applying, applied: the one change a plan takes, once.
UPDATE routing.plans
SET applied = true, applied_at = now(), applied_by = sqlc.narg(applied_by), skipped = sqlc.arg(skipped)
WHERE id = sqlc.arg(id) AND NOT applied;

-- name: NewestPlan :one
-- The day's newest plan of a territory, or of no territory: the one in force.
SELECT id FROM routing.plans
WHERE day = sqlc.arg(day) AND territory_id IS NOT DISTINCT FROM sqlc.narg(territory_id)::uuid
ORDER BY id DESC
LIMIT 1;

-- name: GetPlan :one
SELECT * FROM routing.plans WHERE id = sqlc.arg(id);

-- name: ListPlans :many
-- Plans newest first, narrowed to a day and a territory, a page at a time.
SELECT * FROM routing.plans
WHERE (sqlc.narg(day)::date IS NULL OR day = sqlc.narg(day)::date)
  AND (sqlc.narg(territory_id)::uuid IS NULL OR territory_id = sqlc.narg(territory_id)::uuid)
  AND (sqlc.narg(after_id)::uuid IS NULL OR id < sqlc.narg(after_id)::uuid)
ORDER BY id DESC
LIMIT sqlc.arg(row_limit);

-- name: PlanChanges :many
SELECT * FROM routing.plans
WHERE (changed_xact, id) > (sqlc.arg(xact)::text::xid8, sqlc.arg(id)::uuid)
  AND changed_xact < pg_snapshot_xmin(pg_current_snapshot())
ORDER BY changed_xact, id
LIMIT sqlc.arg(row_limit);
