-- name: CreatePipeline :one
INSERT INTO sales.pipelines (id, name, stages, create_digest, created_by, updated_by)
VALUES (@id, @name, @stages, @create_digest, sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT (tenant_id, id) DO NOTHING
RETURNING *;

-- name: GetPipeline :one
SELECT * FROM sales.pipelines WHERE id = @id;

-- name: LockPipeline :one
SELECT * FROM sales.pipelines WHERE id = @id FOR UPDATE;

-- name: SavePipeline :one
UPDATE sales.pipelines
SET name = @name, stages = @stages, updated_by = sqlc.narg(updated_by), version = version + 1, updated_at = now(),
    change_xid = pg_current_xact_id()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: TrashPipeline :one
UPDATE sales.pipelines
SET deleted_at = now(), updated_by = sqlc.narg(updated_by), version = version + 1, updated_at = now(),
    change_xid = pg_current_xact_id()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: ListPipelines :many
-- Oldest first: the first is the workspace's main pipeline.
SELECT * FROM sales.pipelines
WHERE deleted_at IS NULL AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: PipelinesByID :many
SELECT * FROM sales.pipelines WHERE id = ANY(@ids::uuid[]);

-- name: PipelineChanges :many
SELECT * FROM sales.pipelines p
WHERE p.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (p.change_xid, p.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY p.change_xid, p.id
LIMIT @row_limit;

-- name: CountDealsInStages :one
-- Live deals in the pipeline in any of these stages: what a stage's removal, or the pipeline's, would strand.
SELECT count(*) FROM sales.deals
WHERE pipeline_id = @pipeline_id AND deleted_at IS NULL AND (cardinality(@stages::text[]) = 0 OR stage = ANY(@stages::text[]));

-- name: CreateDeal :one
INSERT INTO sales.deals (id, name, pipeline_id, stage, value_amount, value_currency, expected_close_on, customer_id,
  owner_id, description, create_digest, created_by, updated_by)
VALUES (@id, @name, @pipeline_id, @stage, sqlc.narg(value_amount), sqlc.narg(value_currency),
  sqlc.narg(expected_close_on), sqlc.narg(customer_id), sqlc.narg(owner_id), sqlc.narg(description), @create_digest,
  sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT (tenant_id, id) DO NOTHING
RETURNING *;

-- name: GetDeal :one
SELECT * FROM sales.deals WHERE id = @id;

-- name: LockDeal :one
SELECT * FROM sales.deals WHERE id = @id FOR UPDATE;

-- name: SaveDeal :one
-- Every change to a deal is this one write; moving it to another stage stamps when.
UPDATE sales.deals
SET name = @name, pipeline_id = @pipeline_id, stage = @stage, value_amount = sqlc.narg(value_amount),
    value_currency = sqlc.narg(value_currency), expected_close_on = sqlc.narg(expected_close_on),
    customer_id = sqlc.narg(customer_id), owner_id = sqlc.narg(owner_id), description = sqlc.narg(description),
    stage_changed_at = CASE WHEN stage = @stage AND pipeline_id = @pipeline_id THEN stage_changed_at ELSE now() END,
    updated_by = sqlc.narg(updated_by), version = version + 1, updated_at = now(), change_xid = pg_current_xact_id()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: TrashDeal :one
UPDATE sales.deals
SET deleted_at = now(), updated_by = sqlc.narg(updated_by), version = version + 1, updated_at = now(),
    change_xid = pg_current_xact_id()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: ListDeals :many
-- Newest first, a page after the cursor's deal.
SELECT * FROM sales.deals d
WHERE d.deleted_at IS NULL
  AND (cardinality(@ids::uuid[]) = 0 OR d.id = ANY(@ids::uuid[]))
  AND (sqlc.narg(pipeline_id)::uuid IS NULL OR d.pipeline_id = sqlc.narg(pipeline_id)::uuid)
  AND (sqlc.narg(stage)::text IS NULL OR d.stage = sqlc.narg(stage)::text)
  AND (sqlc.narg(customer_id)::uuid IS NULL OR d.customer_id = sqlc.narg(customer_id)::uuid)
  AND (sqlc.narg(contact_id)::uuid IS NULL OR EXISTS (
    SELECT 1 FROM sales.deal_contacts c WHERE c.deal_id = d.id AND c.contact_id = sqlc.narg(contact_id)::uuid))
  AND (sqlc.narg(q)::text IS NULL OR strpos(lower(d.name), lower(sqlc.narg(q)::text)) > 0)
  AND (sqlc.narg(after)::uuid IS NULL OR d.id < sqlc.narg(after)::uuid)
ORDER BY d.id DESC
LIMIT @row_limit;

-- name: DealChanges :many
SELECT * FROM sales.deals d
WHERE d.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (d.change_xid, d.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY d.change_xid, d.id
LIMIT @row_limit;

-- name: LookupDeals :many
-- For other services, through the client: the deals of these IDs, trashed ones too, which they say are gone.
SELECT id, name, deleted_at FROM sales.deals WHERE id = ANY(@ids::uuid[]);

-- name: DealContacts :many
SELECT * FROM sales.deal_contacts WHERE deal_id = ANY(@deal_ids::uuid[]) ORDER BY deal_id, position;

-- name: ClearDealContacts :exec
DELETE FROM sales.deal_contacts WHERE deal_id = @deal_id;

-- name: AddDealContact :exec
INSERT INTO sales.deal_contacts (deal_id, contact_id, position) VALUES (@deal_id, @contact_id, @position);

-- name: SeedPipeline :execrows
-- A seeded pipeline (internal/seed), as written: made when it's missing; with reset, put back over whatever was
-- changed since, out of the trash. Otherwise nothing changes, and no row is affected.
INSERT INTO sales.pipelines AS p (id, name, stages, create_digest)
VALUES (@id, @name, @stages, @create_digest)
ON CONFLICT (tenant_id, id) DO UPDATE
SET name = EXCLUDED.name, stages = EXCLUDED.stages, deleted_at = NULL, updated_by = NULL, version = p.version + 1,
    updated_at = now(), change_xid = pg_current_xact_id()
WHERE @reset::boolean;

-- name: SeedDeal :execrows
-- A seeded deal, as SeedPipeline seeds the pipeline.
INSERT INTO sales.deals AS d (id, name, pipeline_id, stage, value_amount, value_currency, expected_close_on,
  customer_id, owner_id, description, create_digest)
VALUES (@id, @name, @pipeline_id, @stage, sqlc.narg(value_amount), sqlc.narg(value_currency),
  sqlc.narg(expected_close_on), sqlc.narg(customer_id), sqlc.narg(owner_id), sqlc.narg(description), @create_digest)
ON CONFLICT (tenant_id, id) DO UPDATE
SET name = EXCLUDED.name, pipeline_id = EXCLUDED.pipeline_id, stage = EXCLUDED.stage,
    value_amount = EXCLUDED.value_amount, value_currency = EXCLUDED.value_currency,
    expected_close_on = EXCLUDED.expected_close_on, customer_id = EXCLUDED.customer_id, owner_id = EXCLUDED.owner_id,
    description = EXCLUDED.description, custom_fields = '{}', stage_changed_at = now(), deleted_at = NULL,
    updated_by = NULL, version = d.version + 1, updated_at = now(), change_xid = pg_current_xact_id()
WHERE @reset::boolean;

-- name: ExportPipelines :many
-- A page of the workspace's pipelines for its export, after the cursor's.
SELECT * FROM sales.pipelines
WHERE deleted_at IS NULL AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: ExportDeals :many
-- A page of the workspace's deals for its export, after the cursor's.
SELECT * FROM sales.deals
WHERE deleted_at IS NULL AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;
