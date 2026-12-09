-- name: CreateWorkspace :one
-- Run in the new workspace's own tenant (database.InTenant), which the policy requires of an insert.
INSERT INTO tenants.workspaces (id, slug, name) VALUES (@id, @slug, @name)
RETURNING *;

-- name: AddMember :exec
-- Into the transaction's workspace.
INSERT INTO tenants.memberships (user_id, role) VALUES (@user_id, @role);

-- name: MemberWorkspaces :many
-- The workspaces a person belongs to, with their role in each, by name: run as that person (database.AsUser). A page
-- starts after the cursor's workspace (keyset pagination), by the same (lower(name), id) the list is sorted by, which
-- it returns as sort_name: Postgres's lower, not Go's, so the two can't disagree. Given slugs, only those workspaces:
-- how www finds the one at its address. Given reach, only those of them: the workspaces an app's grant reaches
-- (auth.Principal.Reach), so a page is never cut short by filtering after it.
SELECT w.id, w.slug, w.name, w.created_at, m.role, lower(w.name)::text AS sort_name
FROM tenants.workspaces w
JOIN tenants.memberships m ON m.tenant_id = w.id
WHERE m.user_id = @user_id
  AND (sqlc.narg(slugs)::text[] IS NULL OR w.slug = ANY(sqlc.narg(slugs)::text[]))
  AND (sqlc.narg(reach)::uuid[] IS NULL OR w.id = ANY(sqlc.narg(reach)::uuid[]))
  AND (sqlc.narg(after_id)::uuid IS NULL
       OR (lower(w.name), w.id) > (sqlc.narg(after_name)::text, sqlc.narg(after_id)::uuid))
ORDER BY lower(w.name), w.id
LIMIT @row_limit;

-- name: MemberWorkspace :one
-- One workspace, by its ID, with the person's role in it: no row if there's no such workspace or they aren't in it.
SELECT w.id, w.slug, w.name, w.created_at, m.role
FROM tenants.workspaces w
JOIN tenants.memberships m ON m.tenant_id = w.id
WHERE w.id = @id AND m.user_id = @user_id;

-- name: LockSeededWorkspace :exec
-- Holds a seeded workspace's lock until the transaction ends: two seedings at once take turns over it.
SELECT pg_advisory_xact_lock(hashtextextended('tenants.seed:' || @id::text, 0));

-- name: AddSeededWorkspace :exec
-- A seeded workspace, by its fixed ID, unless it's there already: in its own tenant (database.InTenant).
INSERT INTO tenants.workspaces (id, slug, name) VALUES (@id, @slug, @name)
ON CONFLICT (id) DO NOTHING;

-- name: PutSeededWorkspace :exec
-- A seeded workspace, by its fixed ID, as written: in its own tenant (database.InTenant).
INSERT INTO tenants.workspaces (id, slug, name) VALUES (@id, @slug, @name)
ON CONFLICT (id) DO UPDATE SET slug = excluded.slug, name = excluded.name;

-- name: AddMemberIfMissing :exec
-- Into the transaction's workspace, unless they're in it already, whatever their role.
INSERT INTO tenants.memberships (user_id, role) VALUES (@user_id, @role)
ON CONFLICT (tenant_id, user_id) DO NOTHING;

-- name: DeleteMembers :exec
-- Everyone in a workspace, out of it: in its own tenant (database.InTenant).
DELETE FROM tenants.memberships WHERE tenant_id = @tenant_id;

-- name: LeaveWorkspacesExcept :exec
-- A person out of every workspace but those kept: run as that person (database.AsUser), whose memberships they are.
DELETE FROM tenants.memberships WHERE user_id = @user_id AND NOT (tenant_id = ANY (@keep::uuid[]));
