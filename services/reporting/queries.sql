-- Reporting's queries. Every one runs in a workspace's transaction (row-level security names the workspace): the
-- read models' writes from the follower, the reports' reads and the dashboards' reads and writes from requests.

-- The read models. Each write keeps the newest version of what it's about, so an older or repeated event changes
-- nothing.

-- name: PutVisit :exec
INSERT INTO reporting.visits (
  source, id, version, agreement_id, job_id, customer_id, customer_name, service_name, technician_id, technician_kind,
  status, status_reason, scheduled_at, business_on, completed_at, amount, currency, deleted
) VALUES (
  sqlc.arg(source), sqlc.arg(id), sqlc.arg(version), sqlc.narg(agreement_id), sqlc.narg(job_id), sqlc.narg(customer_id), sqlc.arg(customer_name),
  sqlc.arg(service_name), sqlc.narg(technician_id), sqlc.narg(technician_kind), sqlc.arg(status), sqlc.narg(status_reason),
  sqlc.narg(scheduled_at), sqlc.arg(business_on), sqlc.narg(completed_at), sqlc.narg(amount), sqlc.arg(currency), sqlc.arg(deleted)
)
ON CONFLICT (tenant_id, source, id) DO UPDATE SET
  version = EXCLUDED.version, agreement_id = EXCLUDED.agreement_id, job_id = EXCLUDED.job_id,
  customer_id = EXCLUDED.customer_id, customer_name = EXCLUDED.customer_name, service_name = EXCLUDED.service_name,
  technician_id = EXCLUDED.technician_id, technician_kind = EXCLUDED.technician_kind, status = EXCLUDED.status,
  status_reason = EXCLUDED.status_reason, scheduled_at = EXCLUDED.scheduled_at, business_on = EXCLUDED.business_on,
  completed_at = EXCLUDED.completed_at, amount = EXCLUDED.amount, currency = EXCLUDED.currency,
  deleted = EXCLUDED.deleted
WHERE reporting.visits.version < EXCLUDED.version;

-- name: PutAgreement :exec
INSERT INTO reporting.agreements (
  id, version, customer_id, customer_name, service_name, status, status_reason, price_amount, currency, price_per,
  annual_amount, starts_on, ends_on, created_at, deleted_at
) VALUES (
  sqlc.arg(id), sqlc.arg(version), sqlc.narg(customer_id), sqlc.arg(customer_name), sqlc.arg(service_name), sqlc.arg(status), sqlc.narg(status_reason),
  sqlc.arg(price_amount), sqlc.arg(currency), sqlc.arg(price_per), sqlc.arg(annual_amount), sqlc.arg(starts_on), sqlc.narg(ends_on), sqlc.arg(created_at),
  sqlc.narg(deleted_at)
)
ON CONFLICT (tenant_id, id) DO UPDATE SET
  version = EXCLUDED.version, customer_id = EXCLUDED.customer_id, customer_name = EXCLUDED.customer_name,
  service_name = EXCLUDED.service_name, status = EXCLUDED.status, status_reason = EXCLUDED.status_reason,
  price_amount = EXCLUDED.price_amount, currency = EXCLUDED.currency, price_per = EXCLUDED.price_per,
  annual_amount = EXCLUDED.annual_amount, starts_on = EXCLUDED.starts_on, ends_on = EXCLUDED.ends_on,
  created_at = EXCLUDED.created_at, deleted_at = EXCLUDED.deleted_at
WHERE reporting.agreements.version < EXCLUDED.version;

-- name: PutAgreementStatus :exec
INSERT INTO reporting.agreement_statuses (agreement_id, version, status, reason, at)
VALUES (sqlc.arg(agreement_id), sqlc.arg(version), sqlc.arg(status), sqlc.narg(reason), sqlc.arg(at))
ON CONFLICT (tenant_id, agreement_id, version) DO NOTHING;

-- name: PutRoutePlan :execrows
INSERT INTO reporting.route_plans (id, day, zone, applied, created_at)
VALUES (sqlc.arg(id), sqlc.arg(day), sqlc.arg(zone), sqlc.arg(applied), sqlc.arg(created_at))
ON CONFLICT (tenant_id, id) DO NOTHING;

-- name: PutPlanRoute :exec
INSERT INTO reporting.route_plan_routes (plan_id, technician_id, planned_stops, travel_seconds, distance_meters,
  service_seconds)
VALUES (sqlc.arg(plan_id), sqlc.arg(technician_id), sqlc.arg(planned_stops), sqlc.arg(travel_seconds), sqlc.arg(distance_meters), sqlc.arg(service_seconds))
ON CONFLICT (tenant_id, plan_id, technician_id) DO NOTHING;

-- name: PutApplication :exec
INSERT INTO reporting.applications (id, corrects_id, product_name, amount_value, amount_unit, applied_at, business_on,
  applicator_id, customer_id)
VALUES (sqlc.arg(id), sqlc.narg(corrects_id), sqlc.arg(product_name), sqlc.arg(amount_value)::text::numeric, sqlc.arg(amount_unit), sqlc.arg(applied_at),
  sqlc.arg(business_on), sqlc.narg(applicator_id), sqlc.narg(customer_id))
ON CONFLICT (tenant_id, id) DO NOTHING;

-- The reports. Each groups by a key the report's definition allows (group_by), whitelisted in Go before it gets
-- here; a key that isn't one of a query's gives one group, "".

-- name: Production :many
-- Visits done in [from, to], by the day they count on: an agreement's visit, or a job no agreement's visit is
-- already counted as.
SELECT
  (CASE sqlc.arg(group_by)::text
    WHEN 'day' THEN to_char(v.business_on, 'YYYY-MM-DD')
    WHEN 'week' THEN to_char(date_trunc('week', v.business_on), 'YYYY-MM-DD')
    WHEN 'month' THEN to_char(v.business_on, 'YYYY-MM')
    WHEN 'technician' THEN COALESCE(v.technician_kind || ':' || v.technician_id::text, '')
    WHEN 'service' THEN v.service_name
    ELSE '' END)::text AS key,
  count(*)::bigint AS completed,
  COALESCE(sum(v.amount), 0)::bigint AS revenue,
  count(v.amount)::bigint AS priced,
  COALESCE(max(v.currency), '')::text AS currency
FROM reporting.visits v
WHERE NOT v.deleted AND v.status = 'completed'
  AND v.business_on BETWEEN sqlc.arg(from_on)::date AND sqlc.arg(to_on)::date
  AND (sqlc.narg(technician_id)::uuid IS NULL OR v.technician_id = sqlc.narg(technician_id)::uuid)
  AND (sqlc.narg(service)::text IS NULL OR v.service_name = sqlc.narg(service)::text)
  AND NOT (v.source = 'job' AND EXISTS (
    SELECT 1 FROM reporting.visits a WHERE a.source = 'agreement' AND a.job_id = v.id AND NOT a.deleted))
GROUP BY 1
ORDER BY 1;

-- name: Completion :many
-- Visits due in [from, to] (on or before today), by outcome: done, not done (skipped, or still open after their
-- day), and cancelled, with why.
SELECT
  (CASE sqlc.arg(group_by)::text
    WHEN 'day' THEN to_char(v.business_on, 'YYYY-MM-DD')
    WHEN 'week' THEN to_char(date_trunc('week', v.business_on), 'YYYY-MM-DD')
    WHEN 'month' THEN to_char(v.business_on, 'YYYY-MM')
    WHEN 'technician' THEN COALESCE(v.technician_kind || ':' || v.technician_id::text, '')
    WHEN 'service' THEN v.service_name
    WHEN 'reason' THEN COALESCE(v.status_reason, CASE WHEN v.status = 'completed' THEN '' ELSE v.status END)
    ELSE '' END)::text AS key,
  count(*) FILTER (WHERE v.status = 'completed')::bigint AS completed,
  count(*) FILTER (WHERE v.status = 'skipped'
    OR (v.status IN ('scheduled', 'in_progress') AND v.business_on < sqlc.arg(today)::date))::bigint AS not_completed,
  count(*) FILTER (WHERE v.status = 'cancelled')::bigint AS cancelled
FROM reporting.visits v
WHERE NOT v.deleted
  AND v.business_on BETWEEN sqlc.arg(from_on)::date AND LEAST(sqlc.arg(to_on)::date, sqlc.arg(today)::date)
  AND (sqlc.narg(technician_id)::uuid IS NULL OR v.technician_id = sqlc.narg(technician_id)::uuid)
  AND (sqlc.narg(service)::text IS NULL OR v.service_name = sqlc.narg(service)::text)
  AND NOT (v.source = 'job' AND EXISTS (
    SELECT 1 FROM reporting.visits a WHERE a.source = 'agreement' AND a.job_id = v.id AND NOT a.deleted))
GROUP BY 1
ORDER BY 1;

-- name: PlannedRoutes :many
-- The planned side of route efficiency: for each technician and day in [from, to], their route in the day's newest
-- applied plan that has one.
SELECT DISTINCT ON (r.technician_id, p.day)
  r.technician_id, p.day, r.planned_stops, r.travel_seconds, r.distance_meters, r.service_seconds
FROM reporting.route_plan_routes r
JOIN reporting.route_plans p ON p.id = r.plan_id
WHERE p.applied AND p.day BETWEEN sqlc.arg(from_on)::date AND sqlc.arg(to_on)::date
  AND (sqlc.narg(technician_id)::uuid IS NULL OR r.technician_id = sqlc.narg(technician_id)::uuid)
ORDER BY r.technician_id, p.day, p.created_at DESC, p.id DESC;

-- name: DoneByTechnicianDay :many
-- The actual side of route efficiency: agreement visits done in [from, to], by technician and day.
SELECT v.technician_id::uuid AS technician_id, v.business_on AS day, count(*)::bigint AS completed
FROM reporting.visits v
WHERE NOT v.deleted AND v.source = 'agreement' AND v.status = 'completed' AND v.technician_id IS NOT NULL
  AND v.business_on BETWEEN sqlc.arg(from_on)::date AND sqlc.arg(to_on)::date
  AND (sqlc.narg(technician_id)::uuid IS NULL OR v.technician_id = sqlc.narg(technician_id)::uuid)
GROUP BY v.technician_id, v.business_on;

-- name: AgreementsAsOf :many
-- Every agreement not deleted, made by the end of the window, with its statuses: what the agreements and customers
-- reports count, period by period, in Go.
SELECT * FROM reporting.agreements
WHERE deleted_at IS NULL AND created_at < sqlc.arg(until_at)
ORDER BY id;

-- name: AgreementStatuses :many
SELECT agreement_id, version, status, at FROM reporting.agreement_statuses
WHERE at < sqlc.arg(until_at)
ORDER BY agreement_id, at, version;

-- name: ProductsApplied :many
-- Products applied in [from, to], the newest of each correction chain alone, by product and unit and the key asked.
SELECT
  (CASE sqlc.arg(group_by)::text
    WHEN 'day' THEN to_char(a.business_on, 'YYYY-MM-DD')
    WHEN 'week' THEN to_char(date_trunc('week', a.business_on), 'YYYY-MM-DD')
    WHEN 'month' THEN to_char(a.business_on, 'YYYY-MM')
    ELSE '' END)::text AS key,
  a.product_name, a.amount_unit,
  count(*)::bigint AS applications,
  sum(a.amount_value)::text AS amount
FROM reporting.applications a
WHERE a.business_on BETWEEN sqlc.arg(from_on)::date AND sqlc.arg(to_on)::date
  AND NOT EXISTS (SELECT 1 FROM reporting.applications c WHERE c.corrects_id = a.id)
GROUP BY 1, a.product_name, a.amount_unit
ORDER BY 1, a.product_name, a.amount_unit;

-- Dashboards.

-- name: InsertDashboard :execrows
INSERT INTO reporting.dashboards (id, name, is_default, owner_id, cards, create_digest)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(is_default), sqlc.narg(owner_id), sqlc.arg(cards), sqlc.narg(create_digest))
ON CONFLICT DO NOTHING;

-- name: GetDashboard :one
SELECT * FROM reporting.dashboards WHERE id = sqlc.arg(id);

-- name: LockDashboard :one
SELECT * FROM reporting.dashboards WHERE id = sqlc.arg(id) AND deleted_at IS NULL FOR UPDATE;

-- name: DefaultDashboard :one
SELECT * FROM reporting.dashboards WHERE is_default;

-- name: ListDashboards :many
-- The workspace's default, then the member's own, oldest first.
SELECT * FROM reporting.dashboards
WHERE deleted_at IS NULL AND (is_default OR owner_id = sqlc.arg(owner_id))
ORDER BY is_default DESC, created_at, id;

-- name: UpdateDashboard :one
UPDATE reporting.dashboards SET name = sqlc.arg(name), cards = sqlc.arg(cards), version = version + 1
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteDashboard :exec
UPDATE reporting.dashboards SET deleted_at = now(), version = version + 1
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: DashboardChanges :many
-- The member's dashboards and the default, written after the cursor, tombstones included.
SELECT * FROM reporting.dashboards
WHERE (changed_xact, id) > (sqlc.arg(xact)::text::xid8, sqlc.arg(after_id)::uuid)
  AND changed_xact < pg_snapshot_xmin(pg_current_snapshot())
  AND (is_default OR owner_id = sqlc.arg(owner_id))
ORDER BY changed_xact, id
LIMIT sqlc.arg(row_limit);
