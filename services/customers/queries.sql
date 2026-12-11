-- name: CreateCustomer :one
-- An ID already there inserts nothing: no row comes back, and the caller reads what's there.
INSERT INTO customers.customers (id, contact_id, kind, name, currency, owner_id, create_digest, created_by, updated_by)
VALUES (@id, @contact_id, @kind, @name, sqlc.narg(currency), sqlc.narg(owner_id), @create_digest,
  sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT (tenant_id, id) DO NOTHING
RETURNING *;

-- name: GetCustomer :one
SELECT * FROM customers.customers WHERE id = @id;

-- name: LockCustomer :one
SELECT * FROM customers.customers WHERE id = @id FOR UPDATE;

-- name: SaveCustomer :one
-- Every change to a customer is this one write, its version bumped and its transaction recorded for the feed.
UPDATE customers.customers
SET name = @name, currency = sqlc.narg(currency), owner_id = sqlc.narg(owner_id), updated_by = sqlc.narg(updated_by),
    version = version + 1, updated_at = now(), change_xid = pg_current_xact_id()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: TrashCustomer :one
UPDATE customers.customers
SET deleted_at = now(), updated_by = sqlc.narg(updated_by), version = version + 1, updated_at = now(),
    change_xid = pg_current_xact_id()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: ListCustomers :many
-- By name, then ID, a page after the cursor's. contact_id finds the customers a contact holds or has a role on.
SELECT * FROM customers.customers c
WHERE c.deleted_at IS NULL
  AND (cardinality(@ids::uuid[]) = 0 OR c.id = ANY(@ids::uuid[]))
  AND (sqlc.narg(contact_id)::uuid IS NULL OR c.contact_id = sqlc.narg(contact_id)::uuid
    OR EXISTS (SELECT 1 FROM customers.roles r
               WHERE r.customer_id = c.id AND r.contact_id = sqlc.narg(contact_id)::uuid AND r.deleted_at IS NULL))
  AND (sqlc.narg(q)::text IS NULL OR strpos(lower(c.name), lower(sqlc.narg(q)::text)) > 0)
  AND (sqlc.narg(after_name)::text IS NULL
    OR (lower(c.name), c.id) > (sqlc.narg(after_name)::text, sqlc.narg(after_id)::uuid))
ORDER BY lower(c.name), c.id
LIMIT @row_limit;

-- name: CustomerChanges :many
-- The changes feed, as contacts' is: transactions older than every one still running, in their order.
SELECT * FROM customers.customers c
WHERE c.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (c.change_xid, c.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY c.change_xid, c.id
LIMIT @row_limit;

-- name: LookupCustomers :many
SELECT * FROM customers.customers WHERE id = ANY(@ids::uuid[]);

-- name: CreatePlace :one
INSERT INTO customers.places (id, customer_id, label, country, lines, dependent_locality, locality, region,
  postal_code, sorting_code, notes, longitude, latitude, address_id, point_precision, point_source, zone,
  create_digest, created_by, updated_by)
VALUES (@id, @customer_id, @label, @country, @lines, sqlc.narg(dependent_locality), sqlc.narg(locality),
  sqlc.narg(region), sqlc.narg(postal_code), sqlc.narg(sorting_code), sqlc.narg(notes), sqlc.narg(longitude),
  sqlc.narg(latitude), sqlc.narg(address_id), sqlc.narg(point_precision), sqlc.narg(point_source), sqlc.narg(zone),
  @create_digest, sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT (tenant_id, id) DO NOTHING
RETURNING *;

-- name: GetPlace :one
SELECT * FROM customers.places WHERE id = @id;

-- name: LockPlace :one
SELECT * FROM customers.places WHERE id = @id FOR UPDATE;

-- name: SavePlace :one
UPDATE customers.places
SET label = @label, country = @country, lines = @lines, dependent_locality = sqlc.narg(dependent_locality),
    locality = sqlc.narg(locality), region = sqlc.narg(region), postal_code = sqlc.narg(postal_code),
    sorting_code = sqlc.narg(sorting_code), notes = sqlc.narg(notes), longitude = sqlc.narg(longitude),
    latitude = sqlc.narg(latitude), address_id = sqlc.narg(address_id),
    point_precision = sqlc.narg(point_precision), point_source = sqlc.narg(point_source), zone = sqlc.narg(zone),
    updated_by = sqlc.narg(updated_by), version = version + 1, updated_at = now(), change_xid = pg_current_xact_id()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: TrashPlace :one
UPDATE customers.places
SET deleted_at = now(), updated_by = sqlc.narg(updated_by), version = version + 1, updated_at = now(),
    change_xid = pg_current_xact_id()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: ListPlaces :many
-- A customer's places, oldest first.
SELECT * FROM customers.places
WHERE customer_id = @customer_id AND deleted_at IS NULL AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: LookupPlaces :many
SELECT * FROM customers.places WHERE id = ANY(@ids::uuid[]);

-- name: PlaceChanges :many
SELECT * FROM customers.places p
WHERE p.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (p.change_xid, p.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY p.change_xid, p.id
LIMIT @row_limit;

-- name: CreateRole :one
-- A contact holding the role already (another row, not trashed) is the unique index's to refuse.
INSERT INTO customers.roles (id, customer_id, contact_id, role, create_digest, created_by, updated_by)
VALUES (@id, @customer_id, @contact_id, @role, @create_digest, sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT (tenant_id, id) DO NOTHING
RETURNING *;

-- name: GetRole :one
SELECT * FROM customers.roles WHERE id = @id;

-- name: LockRole :one
SELECT * FROM customers.roles WHERE id = @id FOR UPDATE;

-- name: TrashRole :one
UPDATE customers.roles
SET deleted_at = now(), updated_by = sqlc.narg(updated_by), version = version + 1, updated_at = now(),
    change_xid = pg_current_xact_id()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: ListRoles :many
SELECT * FROM customers.roles
WHERE customer_id = @customer_id AND deleted_at IS NULL AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: RoleChanges :many
SELECT * FROM customers.roles r
WHERE r.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (r.change_xid, r.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY r.change_xid, r.id
LIMIT @row_limit;

-- name: PlacesOfCustomers :many
SELECT * FROM customers.places WHERE customer_id = ANY(@customer_ids::uuid[]) AND deleted_at IS NULL ORDER BY customer_id, id;

-- name: SeedCustomer :execrows
-- A seeded customer (internal/seed), as written: made when it's missing; with reset, put back over whatever was
-- changed since, out of the trash. Otherwise nothing changes, and no row is affected.
INSERT INTO customers.customers AS c (id, contact_id, kind, name, currency, create_digest)
VALUES (@id, @contact_id, @kind, @name, sqlc.narg(currency), @create_digest)
ON CONFLICT (tenant_id, id) DO UPDATE
SET contact_id = EXCLUDED.contact_id, kind = EXCLUDED.kind, name = EXCLUDED.name, currency = EXCLUDED.currency,
    owner_id = NULL, custom_fields = '{}', deleted_at = NULL, updated_by = NULL, version = c.version + 1,
    updated_at = now(), change_xid = pg_current_xact_id()
WHERE @reset::boolean;

-- name: SeedPlace :execrows
-- A seeded customer's place, as SeedCustomer seeds the customer: its point the seed's sample, at no address in Places.
INSERT INTO customers.places AS p (id, customer_id, label, country, lines, locality, region, postal_code, longitude,
  latitude, point_precision, point_source, create_digest)
VALUES (@id, @customer_id, @label, @country, @lines, sqlc.narg(locality), sqlc.narg(region), sqlc.narg(postal_code),
  sqlc.narg(longitude), sqlc.narg(latitude), 'rooftop', 'sample', @create_digest)
ON CONFLICT (tenant_id, id) DO UPDATE
SET customer_id = EXCLUDED.customer_id, label = EXCLUDED.label, country = EXCLUDED.country, lines = EXCLUDED.lines,
    dependent_locality = NULL, locality = EXCLUDED.locality, region = EXCLUDED.region,
    postal_code = EXCLUDED.postal_code, sorting_code = NULL, notes = NULL, longitude = EXCLUDED.longitude,
    latitude = EXCLUDED.latitude, address_id = NULL, point_precision = EXCLUDED.point_precision,
    point_source = EXCLUDED.point_source, zone = NULL, deleted_at = NULL, updated_by = NULL, version = p.version + 1,
    updated_at = now(), change_xid = pg_current_xact_id()
WHERE @reset::boolean;

-- name: ExportCustomers :many
-- A page of the workspace's customers for its export, after the cursor's.
SELECT * FROM customers.customers
WHERE deleted_at IS NULL AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: ExportPlaces :many
-- A page of the workspace's places for its export, after the cursor's.
SELECT * FROM customers.places
WHERE deleted_at IS NULL AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: ExportRoles :many
-- A page of the workspace's roles for its export, after the cursor's.
SELECT * FROM customers.roles
WHERE deleted_at IS NULL AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: HeldRole :one
-- The workspace's role a contact holds on a customer, as an imported role matches it.
SELECT * FROM customers.roles
WHERE customer_id = @customer_id AND contact_id = @contact_id AND role = @role AND deleted_at IS NULL;
