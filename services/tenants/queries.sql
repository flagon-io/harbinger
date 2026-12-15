-- name: CreateWorkspace :one
-- Run in the new workspace's own tenant (database.InTenant), which the policy requires of an insert.
INSERT INTO tenants.workspaces (id, slug, name, plan, plan_status) VALUES (@id, @slug, @name, @plan, @plan_status)
RETURNING *;

-- name: ActAsUser :exec
-- The person the transaction also acts for, beside its tenant: what shows it their own memberships, in every
-- workspace, as database.AsUser does.
SELECT set_config('app.user_id', sqlc.arg(user_id)::uuid::text, true);

-- name: LockOwnerPlans :exec
-- Holds a person's plans until the transaction ends: making a workspace, or moving one to Free, takes it first, so two
-- at once can't each find they own no Free workspace and both make one.
SELECT pg_advisory_xact_lock(hashtextextended('tenants.free:' || sqlc.arg(user_id)::uuid::text, 0));

-- name: OwnedFreeWorkspaces :many
-- The workspaces a person owns on Free, but the one named, by slug: as that person (database.AsUser, or ActAsUser). A
-- complimentary workspace isn't on Free, whatever its plan says.
SELECT w.slug
FROM tenants.workspaces w
JOIN tenants.memberships m ON m.tenant_id = w.id
WHERE m.user_id = @user_id AND m.role = 'owner' AND w.plan = 'free'
  AND (w.complimentary IS NULL OR w.complimentary_ends_at <= now())
  AND w.id <> sqlc.arg(other_than)::uuid
ORDER BY w.slug;

-- name: Owners :many
-- The transaction's workspace's owners.
SELECT user_id FROM tenants.memberships WHERE tenant_id = tenants.current_tenant() AND role = 'owner'
ORDER BY user_id;

-- name: SetPlan :one
-- The transaction's workspace's plan, and where it stands.
UPDATE tenants.workspaces SET plan = @plan, plan_status = @plan_status
WHERE id = tenants.current_tenant()
RETURNING *;

-- name: SetComplimentary :one
-- The transaction's workspace's standing grant, as complimentary_grants has it: its kind and when it lapses, or none
-- (null).
UPDATE tenants.workspaces
SET complimentary = sqlc.narg(complimentary), complimentary_ends_at = sqlc.narg(complimentary_ends_at)
WHERE id = tenants.current_tenant()
RETURNING *;

-- name: Headcount :one
-- How many people the transaction's workspace has or has asked: its members, and its invitations still open.
SELECT (SELECT count(*) FROM tenants.memberships m WHERE m.tenant_id = tenants.current_tenant())::bigint AS members,
       (SELECT count(*) FROM tenants.invitations i
        WHERE i.tenant_id = tenants.current_tenant() AND i.expires_at > now())::bigint AS invitations;

-- name: AddMember :exec
-- Into the transaction's workspace, with the ID given, or a new one: a client may name what it creates.
INSERT INTO tenants.memberships (user_id, role) VALUES (@user_id, @role);

-- name: MemberWorkspaces :many
-- The workspaces a person belongs to, with their role in each, by name: run as that person (database.AsUser). A page
-- starts after the cursor's workspace (keyset pagination), by the same (lower(name), id) the list is sorted by, which
-- it returns as sort_name: Postgres's lower, not Go's, so the two can't disagree. Given slugs, only those workspaces,
-- by the slug they have or one they had in the last 90 days: how www finds the one at its address, and an old address
-- finds where it went. Given reach, only those of them: the workspaces an app's grant reaches (auth.Principal.Reach),
-- so a page is never cut short by filtering after it.
SELECT w.id, w.slug, w.name, w.created_at, m.role, lower(w.name)::text AS sort_name, w.plan, w.plan_status,
       w.complimentary, w.complimentary_ends_at, w.sso_required, w.max_token_lifetime, w.sample_data
FROM tenants.workspaces w
JOIN tenants.memberships m ON m.tenant_id = w.id
WHERE m.user_id = @user_id
  AND (sqlc.narg(slugs)::text[] IS NULL OR w.slug = ANY(sqlc.narg(slugs)::text[])
       OR EXISTS (SELECT 1 FROM tenants.slug_redirects r
                  WHERE r.tenant_id = w.id AND r.slug = ANY(sqlc.narg(slugs)::text[])
                    AND r.created_at > now() - interval '90 days'))
  AND (sqlc.narg(reach)::uuid[] IS NULL OR w.id = ANY(sqlc.narg(reach)::uuid[]))
  AND (sqlc.narg(after_id)::uuid IS NULL
       OR (lower(w.name), w.id) > (sqlc.narg(after_name)::text, sqlc.narg(after_id)::uuid))
ORDER BY lower(w.name), w.id
LIMIT @row_limit;

-- name: MemberWorkspace :one
-- One workspace, by its ID, with the person's role in it: no row if there's no such workspace or they aren't in it.
SELECT w.id, w.slug, w.name, w.created_at, m.role, w.plan, w.plan_status, w.complimentary, w.complimentary_ends_at, w.sso_required,
       w.max_token_lifetime, w.sample_data
FROM tenants.workspaces w
JOIN tenants.memberships m ON m.tenant_id = w.id
WHERE w.id = @id AND m.user_id = @user_id;

-- name: LockSeededWorkspace :exec
-- Holds a seeded workspace's lock until the transaction ends: two seedings at once take turns over it.
SELECT pg_advisory_xact_lock(hashtextextended('tenants.seed:' || @id::text, 0));

-- name: AddSeededWorkspace :exec
-- A seeded workspace, by its fixed ID, unless it's there already: in its own tenant (database.InTenant).
INSERT INTO tenants.workspaces (id, slug, name, sample_data) VALUES (@id, @slug, @name, @sample_data)
ON CONFLICT (id) DO NOTHING;

-- name: PutSeededWorkspace :exec
-- A seeded workspace, by its fixed ID, as written: in its own tenant (database.InTenant).
INSERT INTO tenants.workspaces (id, slug, name, sample_data) VALUES (@id, @slug, @name, @sample_data)
ON CONFLICT (id) DO UPDATE SET slug = excluded.slug, name = excluded.name, sample_data = excluded.sample_data;

-- name: PutSeededDomain :exec
-- A seeded workspace's domain, verified with no record looked for, unless it is already: in its own tenant
-- (database.InTenant). Verifying claims it, by domains' trigger, so one another workspace has verified is a unique
-- violation of claimed_domains_pkey.
INSERT INTO tenants.domains (domain, token, verified_at) VALUES (@domain, @token, now())
ON CONFLICT (tenant_id, domain) DO UPDATE SET verified_at = now() WHERE tenants.domains.verified_at IS NULL;

-- name: AddMemberIfMissing :exec
-- Into the transaction's workspace, unless they're in it already, whatever their role.
INSERT INTO tenants.memberships (user_id, role) VALUES (@user_id, @role)
ON CONFLICT (tenant_id, user_id) DO NOTHING;

-- name: DeleteMembers :exec
-- Everyone in a workspace but those kept, out of it: in its own tenant (database.InTenant).
DELETE FROM tenants.memberships
WHERE tenant_id = @tenant_id AND NOT (user_id = ANY (coalesce(@keep::uuid[], '{}')));

-- name: PutOwner :exec
-- An owner of the transaction's workspace, whether they were in it, in another role, or not at all.
INSERT INTO tenants.memberships (user_id, role) VALUES (@user_id, 'owner')
ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = 'owner';

-- name: AddOwnerInvitationIfMissing :execrows
-- An invitation to an address to own the transaction's workspace, unless it has one already, which is left as it is:
-- never sent again, nor its seven days started over.
INSERT INTO tenants.invitations (email, role, invited_by) VALUES (@email, 'owner', @invited_by)
ON CONFLICT (tenant_id, lower(email)) DO NOTHING;

-- name: DeleteInvitationToAddress :exec
-- The transaction's workspace's invitation to an address, however it's cased: its person is in it.
DELETE FROM tenants.invitations WHERE tenant_id = tenants.current_tenant() AND lower(email) = lower(@email);

-- name: LeaveWorkspacesExcept :exec
-- A person out of every workspace but those kept: run as that person (database.AsUser), whose memberships they are.
DELETE FROM tenants.memberships WHERE user_id = @user_id AND NOT (tenant_id = ANY (@keep::uuid[]));

-- name: LockMembers :exec
-- Holds the transaction's workspace's memberships until it ends: every change to who's in a workspace, or with what
-- role, takes it first, so two at once take turns, and the second sees what the first left (a last owner).
SELECT pg_advisory_xact_lock(hashtextextended('tenants.members:' || current_setting('app.tenant_id'), 0));

-- name: Members :many
-- The transaction's workspace's members, by when they joined, a page at a time: those after the cursor's (keyset
-- pagination), LIMIT one past the page.
SELECT user_id, role, created_at FROM tenants.memberships
WHERE tenant_id = tenants.current_tenant()
  AND (sqlc.narg(after_id)::uuid IS NULL
       OR (created_at, user_id) > (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at, user_id
LIMIT @row_limit;

-- name: Member :one
-- One member of the transaction's workspace, by their user ID.
SELECT user_id, role, created_at FROM tenants.memberships
WHERE tenant_id = tenants.current_tenant() AND user_id = @user_id;

-- name: OwnerCount :one
-- How many owners the transaction's workspace has.
SELECT count(*) FROM tenants.memberships WHERE tenant_id = tenants.current_tenant() AND role = 'owner';

-- name: SetRole :one
-- A member's new role, in the transaction's workspace: a built-in role's key, role_id null, or a custom role's key and
-- its ID.
UPDATE tenants.memberships SET role = @role, role_id = sqlc.narg(role_id)
WHERE tenant_id = tenants.current_tenant() AND user_id = @user_id
RETURNING user_id, role, created_at;

-- name: RemoveMember :execrows
-- A member out of the transaction's workspace.
DELETE FROM tenants.memberships WHERE tenant_id = tenants.current_tenant() AND user_id = @user_id;

-- name: CreateInvitation :one
-- Into the transaction's workspace: an address's (email) or an account's (user_id), never both.
INSERT INTO tenants.invitations (email, user_id, role, invited_by)
VALUES (sqlc.narg(email), sqlc.narg(user_id), @role, @invited_by)
RETURNING *;

-- name: Invitations :many
-- The transaction's workspace's invitations, newest first (a UUIDv7 sorts by when it was made), a page at a time.
SELECT * FROM tenants.invitations
WHERE tenant_id = tenants.current_tenant() AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: Invitation :one
-- One of the transaction's workspace's invitations, locked until the transaction ends.
SELECT * FROM tenants.invitations WHERE tenant_id = tenants.current_tenant() AND id = @id
FOR UPDATE;

-- name: ResendInvitation :one
-- Sent again: its seven days start over.
UPDATE tenants.invitations SET sent_at = now(), expires_at = now() + interval '7 days'
WHERE tenant_id = tenants.current_tenant() AND id = @id
RETURNING *;

-- name: DeleteInvitation :execrows
-- Gone: accepted, revoked or declined. In its workspace, or as the person invited, who may delete their own.
DELETE FROM tenants.invitations WHERE id = @id;

-- name: SetUserEmails :exec
-- The caller's verified addresses, lowercased, for this transaction alone: beside app.user_id (database.AsUser),
-- what shows them the invitations to their addresses.
SELECT set_config('app.user_emails', CAST(sqlc.arg(emails)::text[] AS text), true);

-- name: InviteeInvitations :many
-- The invitations to the person the transaction acts as (database.AsUser and SetUserEmails), with each workspace's
-- name and slug, newest first, a page at a time; given an ID, that one alone. Expired ones too: the caller decides.
SELECT i.id, i.tenant_id, i.email, i.user_id, i.role, i.invited_by, i.created_at, i.sent_at, i.expires_at,
       w.name AS workspace_name, w.slug AS workspace_slug
FROM tenants.invitations i
JOIN tenants.workspaces w ON w.id = i.tenant_id
WHERE (i.user_id = @user_id::uuid OR lower(i.email) = ANY (@emails::text[]))
  AND (sqlc.narg(id)::uuid IS NULL OR i.id = sqlc.narg(id)::uuid)
  AND (sqlc.narg(after)::uuid IS NULL OR i.id < sqlc.narg(after)::uuid)
ORDER BY i.id DESC
LIMIT @row_limit;

-- name: ChargeInvitationLimit :one
-- One invitation against a limit, by the generic cell rate algorithm (limits.go); refused, no row.
WITH expired AS (
  DELETE FROM tenants.invitation_limits
  WHERE key IN (SELECT e.key FROM tenants.invitation_limits e
                WHERE e.full_at < now() AND e.key <> sqlc.arg(key)
                ORDER BY e.full_at LIMIT 10 FOR UPDATE SKIP LOCKED)
)
INSERT INTO tenants.invitation_limits AS l (key, full_at)
VALUES (sqlc.arg(key), now() + make_interval(secs => sqlc.arg(interval_seconds)::float8))
ON CONFLICT (key) DO UPDATE
SET full_at = greatest(l.full_at, now()) + make_interval(secs => sqlc.arg(interval_seconds)::float8)
WHERE greatest(l.full_at, now()) + make_interval(secs => sqlc.arg(interval_seconds)::float8)
      <= now() + make_interval(secs => sqlc.arg(window_seconds)::float8)
RETURNING l.full_at;

-- name: InvitationRetryAfter :one
-- How many seconds until a refused limit allows one more: at least 1.
SELECT greatest(1, ceil(extract(epoch FROM full_at - now())
                        + sqlc.arg(interval_seconds)::float8 - sqlc.arg(window_seconds)::float8))::integer
FROM tenants.invitation_limits WHERE key = sqlc.arg(key);

-- name: UpdateWorkspace :one
-- The transaction's workspace's new name or slug, each left as it is when not given.
UPDATE tenants.workspaces SET name = coalesce(sqlc.narg(name), name), slug = coalesce(sqlc.narg(slug), slug)
WHERE id = tenants.current_tenant()
RETURNING *;

-- name: SetMaxTokenLifetime :exec
-- The transaction's workspace's maximum token lifetime, in whole days, or none (null).
UPDATE tenants.workspaces
SET max_token_lifetime = CASE WHEN sqlc.narg(days)::int IS NULL THEN NULL
                              ELSE make_interval(days => sqlc.narg(days)::int) END
WHERE id = tenants.current_tenant();

-- name: MaxTokenLifetime :one
-- The transaction's workspace's maximum token lifetime, or null for none.
SELECT max_token_lifetime FROM tenants.workspaces WHERE id = current_setting('app.tenant_id')::uuid;

-- name: KeepSlug :exec
-- A slug the transaction's workspace had, finding it for its members for 90 days from now; and the slugs it had more
-- than 90 days ago, and the one it has now, forgotten.
WITH forgotten AS (
  DELETE FROM tenants.slug_redirects r
  WHERE r.tenant_id = tenants.current_tenant()
    AND (r.created_at < now() - interval '90 days' OR r.slug = sqlc.arg(current_slug)::text)
)
INSERT INTO tenants.slug_redirects (slug) VALUES (sqlc.arg(old_slug)::text)
ON CONFLICT (tenant_id, slug) DO UPDATE SET created_at = now();

-- name: HoldSlug :exec
-- A slug kept from every other workspace for as long as it redirects, 90 days; and the holds that have ended, gone.
WITH ended AS (
  DELETE FROM tenants.held_slugs e WHERE e.held_until <= now()
)
INSERT INTO tenants.held_slugs (slug, held_until) VALUES (sqlc.arg(slug)::text, now() + interval '90 days')
ON CONFLICT (slug) DO UPDATE SET held_until = EXCLUDED.held_until;

-- name: ReleaseOwnSlugs :exec
-- The holds on the transaction's workspace's own old slugs, those given (or all, given none): so it can take one back,
-- or, deleted, leave them free. Its old slugs are found under row-level security, so no other workspace's are touched.
DELETE FROM tenants.held_slugs h
WHERE h.slug IN (SELECT r.slug FROM tenants.slug_redirects r
                 WHERE r.tenant_id = tenants.current_tenant()
                   AND (sqlc.narg(slugs)::text[] IS NULL OR r.slug = ANY(sqlc.narg(slugs)::text[])));

-- name: ForgetOldSlugs :exec
-- The transaction's workspace's old slugs, no longer followed to it: a seeded workspace reset as written has none.
-- Release their holds first (ReleaseOwnSlugs), which are found through them.
DELETE FROM tenants.slug_redirects WHERE tenant_id = tenants.current_tenant();

-- name: DeleteWorkspace :execrows
-- The transaction's workspace, and with it its memberships, invitations and old slugs.
DELETE FROM tenants.workspaces WHERE id = tenants.current_tenant();

-- name: CurrentWorkspace :one
-- The transaction's workspace.
SELECT * FROM tenants.workspaces WHERE id = tenants.current_tenant();

-- Verified domains (domains.go).

-- name: CreateDomain :one
-- Into the transaction's workspace, unverified, with the token its TXT record must hold.
INSERT INTO tenants.domains (domain, token) VALUES (@domain, @token)
RETURNING *;

-- name: Domains :many
-- The transaction's workspace's domains, by name, a page at a time: those after the cursor's (keyset pagination).
SELECT * FROM tenants.domains
WHERE tenant_id = tenants.current_tenant() AND (sqlc.narg(after)::text IS NULL OR domain > sqlc.narg(after)::text)
ORDER BY domain
LIMIT @row_limit;

-- name: LockDomains :exec
-- Holds the transaction's workspace's domains until it ends: adding one counts them first, so two at once take turns.
SELECT pg_advisory_xact_lock(hashtextextended('tenants.domains:' || current_setting('app.tenant_id'), 0));

-- name: DomainCount :one
-- How many domains the transaction's workspace has, verified or not.
SELECT count(*) FROM tenants.domains WHERE tenant_id = tenants.current_tenant();

-- name: Domain :one
-- One of the transaction's workspace's domains, locked until the transaction ends.
SELECT * FROM tenants.domains WHERE tenant_id = tenants.current_tenant() AND id = @id
FOR UPDATE;

-- name: VerifyDomain :one
-- Its record was found: verified, and so claimed from every other workspace (claimed_domains, by its trigger).
UPDATE tenants.domains SET verified_at = now(), checked_at = now(), failed_checks = 0, failing_since = NULL
WHERE tenant_id = tenants.current_tenant() AND id = @id
RETURNING *;

-- name: DeleteDomain :execrows
-- Gone from the transaction's workspace, and, if it was verified, free for another to verify.
DELETE FROM tenants.domains WHERE tenant_id = tenants.current_tenant() AND id = @id;

-- name: DomainVerified :one
-- Whether the transaction's workspace has verified this domain, or one it's under.
SELECT EXISTS (SELECT 1 FROM tenants.domains d
               WHERE d.tenant_id = tenants.current_tenant() AND d.verified_at IS NOT NULL
                 AND (d.domain = @domain::text OR right(@domain::text, char_length(d.domain) + 1) = '.' || d.domain));

-- name: SetProvenDomain :exec
-- The domain the transaction's workspace has just proven it controls the DNS of, for this transaction alone: what
-- shows it other workspaces' verified domains overlapping it (OverlappingClaims), to check their records.
SELECT set_config('app.proven_domain', sqlc.arg(domain)::text, true);

-- name: OverlappingClaims :many
-- Other workspaces' verified domains overlapping the proven one (SetProvenDomain): each with its workspace, and the
-- value its record must hold.
SELECT id, tenant_id, domain, token FROM tenants.domains
WHERE tenant_id <> tenants.current_tenant() AND verified_at IS NOT NULL
  AND tenants.domains_overlap(domain, sqlc.arg(domain)::text)
ORDER BY domain;

-- name: UnverifyDomain :one
-- No longer verified: its claim is free (by claimed_domains' trigger), and nobody joins at it. No row if it wasn't
-- verified.
UPDATE tenants.domains SET verified_at = NULL, failed_checks = 0, failing_since = NULL, checked_at = now(),
  joining_enabled = false
WHERE tenant_id = tenants.current_tenant() AND id = @id AND verified_at IS NOT NULL
RETURNING *;

-- name: SetDomainJoining :one
-- Whether people with a verified address at the transaction's workspace's verified domain may join it. No row if it
-- isn't verified.
UPDATE tenants.domains SET joining_enabled = @joining_enabled
WHERE tenant_id = tenants.current_tenant() AND id = @id AND verified_at IS NOT NULL
RETURNING *;

-- name: JoiningDomain :one
-- The transaction's workspace's verified domain open to joining that one of these domains is, or is under: the
-- longest, should several be.
SELECT id, domain FROM tenants.domains d
WHERE d.tenant_id = tenants.current_tenant() AND d.verified_at IS NOT NULL AND d.joining_enabled
  AND EXISTS (SELECT 1 FROM unnest(@domains::text[]) AS a(at)
              WHERE a.at = d.domain OR right(a.at, char_length(d.domain) + 1) = '.' || d.domain)
ORDER BY char_length(d.domain) DESC
LIMIT 1;

-- name: SetJoinDomains :exec
-- The domains of the caller's verified addresses, for this transaction alone: beside app.user_id (database.AsUser),
-- what shows them the verified domains open to joining at them, and those domains' workspaces (the join_ policies).
SELECT set_config('app.join_domains', CAST(sqlc.arg(domains)::text[] AS text), true);

-- name: JoinableWorkspaces :many
-- The workspaces the person the transaction acts as may join at one of their verified addresses' domains
-- (SetJoinDomains), and isn't in already, by name, a page at a time (keyset, by the (lower(name), id) it returns as
-- sort_name): each with the verified domain they'd join at, the longest should several be. Given an ID, that one alone.
SELECT j.id, j.slug, j.name, j.domain_id, j.domain, j.sort_name
FROM (SELECT DISTINCT ON (lower(w.name), w.id) w.id, w.slug, w.name, d.id AS domain_id, d.domain,
             lower(w.name)::text AS sort_name
      FROM tenants.workspaces w
      JOIN tenants.domains d ON d.tenant_id = w.id AND d.joining_enabled AND d.verified_at IS NOT NULL
        AND tenants.joinable(d.domain)
      WHERE NOT EXISTS (SELECT 1 FROM tenants.memberships m
                        WHERE m.tenant_id = w.id
                          AND m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid)
        AND (sqlc.narg(id)::uuid IS NULL OR w.id = sqlc.narg(id)::uuid)
      ORDER BY lower(w.name), w.id, char_length(d.domain) DESC) j
WHERE sqlc.narg(after_name)::text IS NULL
   OR (j.sort_name, j.id) > (sqlc.narg(after_name)::text, sqlc.narg(after_id)::uuid)
ORDER BY j.sort_name, j.id
LIMIT @row_limit;

-- name: DomainFound :one
-- A check found its record: any failing is over.
UPDATE tenants.domains SET checked_at = now(), failed_checks = 0, failing_since = NULL
WHERE tenant_id = tenants.current_tenant() AND id = @id
RETURNING *;

-- name: DomainChecked :one
-- Someone checked its record now: when it was last looked for, and nothing else, whatever was found; a check that
-- found it ends any failing (DomainFound).
UPDATE tenants.domains SET checked_at = now()
WHERE tenant_id = tenants.current_tenant() AND id = @id
RETURNING *;

-- name: DomainMissing :one
-- A check didn't find its record: one more failure in a row, failing since the first.
UPDATE tenants.domains SET checked_at = now(), failed_checks = failed_checks + 1,
  failing_since = coalesce(failing_since, now())
WHERE tenant_id = tenants.current_tenant() AND id = @id
RETURNING *;

-- name: Teams :many
-- The transaction's workspace's teams (teams.go), by name, a page at a time (keyset, by the (lower(name), id) it
-- returns as sort_name), each with how many are in it and the caller's role in it (null: not in it). Given slugs, only
-- those; given a query, only those whose name or slug contains it, however it's cased.
SELECT t.id, t.slug, t.name, t.description, t.created_at, t.version, t.parent_id, lower(t.name)::text AS sort_name,
       (SELECT count(*) FROM tenants.team_members c
        WHERE c.tenant_id = t.tenant_id AND c.team_id = t.id)::bigint AS member_count,
       me.role AS caller_role
FROM tenants.teams t
LEFT JOIN tenants.team_members me ON me.tenant_id = t.tenant_id AND me.team_id = t.id AND me.user_id = @user_id
WHERE t.tenant_id = tenants.current_tenant()
  AND (sqlc.narg(slugs)::text[] IS NULL OR t.slug = ANY(sqlc.narg(slugs)::text[]))
  AND (sqlc.narg(query)::text IS NULL OR strpos(lower(t.name), lower(sqlc.narg(query)::text)) > 0
       OR strpos(t.slug, lower(sqlc.narg(query)::text)) > 0)
  AND (sqlc.narg(after_id)::uuid IS NULL
       OR (lower(t.name), t.id) > (sqlc.narg(after_name)::text, sqlc.narg(after_id)::uuid))
ORDER BY lower(t.name), t.id
LIMIT @row_limit;

-- name: Team :one
-- One of the transaction's workspace's teams, by its ID, as Teams shows it.
SELECT t.id, t.slug, t.name, t.description, t.created_at, t.version, t.parent_id,
       (SELECT count(*) FROM tenants.team_members c
        WHERE c.tenant_id = t.tenant_id AND c.team_id = t.id)::bigint AS member_count,
       me.role AS caller_role
FROM tenants.teams t
LEFT JOIN tenants.team_members me ON me.tenant_id = t.tenant_id AND me.team_id = t.id AND me.user_id = @user_id
WHERE t.tenant_id = tenants.current_tenant() AND t.id = @id;

-- name: CreateTeam :one
-- Into the transaction's workspace, with the ID given, or a new one: a client may name what it creates.
INSERT INTO tenants.teams (id, slug, name, description, create_digest)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), @slug, @name, sqlc.narg(description), @create_digest)
RETURNING *;

-- name: TeamCreateDigest :one
-- What a team of the transaction's workspace was made with, by its ID: to tell a create retried with its client-made
-- ID from another naming the same ID.
SELECT create_digest FROM tenants.teams WHERE tenant_id = tenants.current_tenant() AND id = @id;

-- name: UpdateTeam :one
-- A team's new name, slug or description, each left as it is when not given; set_description says whether
-- description is given, null removing it. Each change is the team's next version; given the version expected (If-Match),
-- only a team still at it changes, and none comes back otherwise.
UPDATE tenants.teams
SET name = coalesce(sqlc.narg(name), name), slug = coalesce(sqlc.narg(slug), slug),
    description = CASE WHEN @set_description::boolean THEN sqlc.narg(description) ELSE description END,
    version = version + 1
WHERE tenant_id = tenants.current_tenant() AND id = @id
  AND (sqlc.narg(expected)::integer IS NULL OR version = sqlc.narg(expected)::integer)
RETURNING *;

-- name: DeleteTeam :execrows
-- A team, and with it who was in it; given the version expected (If-Match), only a team still at it.
DELETE FROM tenants.teams WHERE tenant_id = tenants.current_tenant() AND id = @id
  AND (sqlc.narg(expected)::integer IS NULL OR version = sqlc.narg(expected)::integer);

-- name: TeamMembers :many
-- A team's members, by when they were added, a page at a time (keyset), LIMIT one past the page.
SELECT user_id, role, created_at FROM tenants.team_members
WHERE tenant_id = tenants.current_tenant() AND team_id = @team_id
  AND (sqlc.narg(after_id)::uuid IS NULL
       OR (created_at, user_id) > (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at, user_id
LIMIT @row_limit;

-- name: TeamMember :one
-- One of a team's members, by their user ID.
SELECT user_id, role, created_at FROM tenants.team_members
WHERE tenant_id = tenants.current_tenant() AND team_id = @team_id AND user_id = @user_id;

-- name: AddTeamMember :one
-- A workspace member into one of its teams: team_members_tenant_id_user_id_fkey refuses anyone else.
INSERT INTO tenants.team_members (team_id, user_id, role) VALUES (@team_id, @user_id, @role)
RETURNING user_id, role, created_at;

-- name: SetTeamRole :one
-- A team member's new role in it.
UPDATE tenants.team_members SET role = @role
WHERE tenant_id = tenants.current_tenant() AND team_id = @team_id AND user_id = @user_id
RETURNING user_id, role, created_at;

-- name: RemoveTeamMember :execrows
-- Someone out of a team.
DELETE FROM tenants.team_members
WHERE tenant_id = tenants.current_tenant() AND team_id = @team_id AND user_id = @user_id;
-- name: LockTeams :exec
-- Holds the transaction's workspace's teams' tree until it ends: every change to a team's parent, or a team deleted,
-- takes it first, so two at once take turns and the closure each writes is the last one's, extended.
SELECT pg_advisory_xact_lock(hashtextextended('tenants.teams:' || current_setting('app.tenant_id'), 0));

-- name: TeamGrants :many
-- What one of the transaction's workspace's teams grants, by permission.
SELECT permission, reach FROM tenants.team_grants
WHERE tenant_id = tenants.current_tenant() AND team_id = @team_id
ORDER BY permission;

-- name: TeamsGrants :many
-- What the transaction's workspace's teams with these IDs grant, by team and permission.
SELECT team_id, permission, reach FROM tenants.team_grants
WHERE tenant_id = tenants.current_tenant() AND team_id = ANY (@team_ids::uuid[])
ORDER BY team_id, permission;

-- name: ClearTeamGrants :exec
-- Everything a team grants, taken away: what setting its grants starts with.
DELETE FROM tenants.team_grants WHERE tenant_id = tenants.current_tenant() AND team_id = @team_id;

-- name: GrantToTeam :exec
-- What a team grants, each permission at the reach beside it.
INSERT INTO tenants.team_grants (team_id, permission, reach)
SELECT @team_id::uuid, unnest(@permissions::text[]), unnest(@reaches::text[]);

-- name: InheritedTeamGrants :many
-- What the teams above one grant, which its members hold too: each grant with the team it comes from.
SELECT g.team_id, g.permission, g.reach
FROM tenants.team_ancestors a
JOIN tenants.team_grants g ON g.tenant_id = a.tenant_id AND g.team_id = a.ancestor_id
WHERE a.tenant_id = tenants.current_tenant() AND a.team_id = @team_id AND a.depth > 0
ORDER BY a.depth, g.permission;

-- name: TeamDepths :one
-- How far a team is below the top of its tree (above), and how far its lowest team is below it (below).
SELECT (SELECT coalesce(max(up.depth), 0) FROM tenants.team_ancestors up
        WHERE up.tenant_id = tenants.current_tenant() AND up.team_id = @id::uuid)::integer AS above,
       (SELECT coalesce(max(down.depth), 0) FROM tenants.team_ancestors down
        WHERE down.tenant_id = tenants.current_tenant() AND down.ancestor_id = @id::uuid)::integer AS below;

-- name: IsTeamBelow :one
-- Whether the team with this ID is the other, or one of the teams below it.
SELECT EXISTS (SELECT 1 FROM tenants.team_ancestors
               WHERE tenant_id = tenants.current_tenant() AND team_id = @id AND ancestor_id = @ancestor_id);

-- name: DetachTeam :exec
-- A team and the teams below it, out of the closure rows naming the teams above it: the first half of moving it.
DELETE FROM tenants.team_ancestors c
USING tenants.team_ancestors below, tenants.team_ancestors above
WHERE below.tenant_id = tenants.current_tenant() AND below.ancestor_id = @id
  AND above.tenant_id = below.tenant_id AND above.team_id = @id AND above.depth > 0
  AND c.tenant_id = below.tenant_id AND c.team_id = below.team_id AND c.ancestor_id = above.ancestor_id;

-- name: AttachTeam :exec
-- A team and the teams below it, under its new parent and every team above that: the second half of moving it.
INSERT INTO tenants.team_ancestors (tenant_id, team_id, ancestor_id, depth)
SELECT below.tenant_id, below.team_id, above.ancestor_id, below.depth + above.depth + 1
FROM tenants.team_ancestors below
JOIN tenants.team_ancestors above ON above.tenant_id = below.tenant_id AND above.team_id = @parent_id
WHERE below.tenant_id = tenants.current_tenant() AND below.ancestor_id = @id;

-- name: SetTeamParent :exec
-- A team's new parent, or none: the change to it (UpdateTeam) is its next version.
UPDATE tenants.teams SET parent_id = sqlc.narg(parent_id)
WHERE tenant_id = tenants.current_tenant() AND id = @id;

-- name: ChildTeams :many
-- The teams in a team, directly.
SELECT id FROM tenants.teams WHERE tenant_id = tenants.current_tenant() AND parent_id = @parent_id ORDER BY id;

-- name: CloseTeamGap :exec
-- The teams below one about to be deleted, a level nearer the teams above it, and its own teams given its parent:
-- deleting it takes the rest of its closure rows with it.
WITH lifted AS (
  UPDATE tenants.team_ancestors c SET depth = c.depth - 1
  FROM tenants.team_ancestors below, tenants.team_ancestors above
  WHERE below.tenant_id = tenants.current_tenant() AND below.ancestor_id = @id AND below.depth > 0
    AND above.tenant_id = below.tenant_id AND above.team_id = @id AND above.depth > 0
    AND c.tenant_id = below.tenant_id AND c.team_id = below.team_id AND c.ancestor_id = above.ancestor_id
  RETURNING 1
)
UPDATE tenants.teams t SET parent_id = (SELECT p.parent_id FROM tenants.teams p
                                        WHERE p.tenant_id = t.tenant_id AND p.id = @id),
                           version = t.version + 1
WHERE t.tenant_id = tenants.current_tenant() AND t.parent_id = @id;

-- name: MemberTeamGrants :many
-- What the teams a member is in grant them, and the teams above those: each grant with the team it comes from.
SELECT g.team_id, g.permission, g.reach
FROM tenants.team_members m
JOIN tenants.team_ancestors a ON a.tenant_id = m.tenant_id AND a.team_id = m.team_id
JOIN tenants.team_grants g ON g.tenant_id = a.tenant_id AND g.team_id = a.ancestor_id
WHERE m.tenant_id = tenants.current_tenant() AND m.user_id = @user_id
ORDER BY g.permission, g.team_id;

-- name: MemberTeams :many
-- The teams whose records a member reaches at team level: those they're in, and the teams below those.
SELECT DISTINCT a.team_id
FROM tenants.team_members m
JOIN tenants.team_ancestors a ON a.tenant_id = m.tenant_id AND a.ancestor_id = m.team_id
WHERE m.tenant_id = tenants.current_tenant() AND m.user_id = @user_id
ORDER BY a.team_id;

-- name: MembersTeamGrants :many
-- What every member of the transaction's workspace holds through their teams, by member.
SELECT DISTINCT m.user_id, g.permission, g.reach
FROM tenants.team_members m
JOIN tenants.team_ancestors a ON a.tenant_id = m.tenant_id AND a.team_id = m.team_id
JOIN tenants.team_grants g ON g.tenant_id = a.tenant_id AND g.team_id = a.ancestor_id
WHERE m.tenant_id = tenants.current_tenant();

-- name: PersonMemberships :many
-- Every workspace a person belongs to, with their role and when they joined, the oldest first: run as that person
-- (database.AsUser). For what deleting their account would do, and their export.
SELECT w.id, w.slug, w.name, m.role, m.created_at AS joined_at
FROM tenants.workspaces w
JOIN tenants.memberships m ON m.tenant_id = w.id
WHERE m.user_id = @user_id
ORDER BY m.created_at, w.id;

-- name: DeleteInvitationsToUser :execrows
-- Every invitation to a person's account, in every workspace: run as that person (database.AsUser), who may delete
-- their own. Invitations to an address stay: they're the address's, which someone else may prove later.
DELETE FROM tenants.invitations WHERE user_id = @user_id::uuid;
-- name: LockAccessTokens :exec
-- Holds the transaction's workspace's access tokens until it ends: making one takes it first, so two at once can't
-- both count under the limit and both make one.
SELECT pg_advisory_xact_lock(hashtextextended('tenants.access_tokens:' || tenants.current_tenant()::text, 0));

-- name: WorkingAccessTokenCount :one
-- How many of the transaction's workspace's access tokens work: neither revoked nor expired.
SELECT count(*) FROM tenants.workspace_access_tokens
WHERE tenant_id = tenants.current_tenant() AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now());

-- name: CreateAccessToken :one
-- One of the transaction's workspace's access tokens, kept as its hash.
INSERT INTO tenants.workspace_access_tokens (name, token_hash, token_hint, scopes, created_by, expires_at)
VALUES (@name, @token_hash, @token_hint, @scopes, @created_by, sqlc.narg(expires_at))
RETURNING *;

-- name: AccessTokens :many
-- The transaction's workspace's access tokens that haven't been revoked, expired ones included, the newest first, a
-- page at a time: those after the cursor's token (keyset pagination), LIMIT one past the page.
SELECT * FROM tenants.workspace_access_tokens
WHERE tenant_id = tenants.current_tenant() AND revoked_at IS NULL
  AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: AccessToken :one
-- One of the transaction's workspace's access tokens, by its ID, unless it's revoked.
SELECT * FROM tenants.workspace_access_tokens
WHERE tenant_id = tenants.current_tenant() AND id = @id AND revoked_at IS NULL;

-- name: RevokeAccessToken :one
-- Revokes one of the transaction's workspace's access tokens, returning it: no row when it's revoked already, or isn't
-- the workspace's.
UPDATE tenants.workspace_access_tokens SET revoked_at = now()
WHERE tenant_id = tenants.current_tenant() AND id = @id AND revoked_at IS NULL
RETURNING *;

-- name: AccessTokenNames :many
-- The names of the transaction's workspace's access tokens with these IDs, revoked ones included: for the security
-- log, which names who acted.
SELECT id, name FROM tenants.workspace_access_tokens
WHERE tenant_id = tenants.current_tenant() AND id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY id;

-- name: HoldToken :exec
-- The token the transaction holds, by its hash: what lets it see that token's row alone, whatever its workspace, before
-- anyone knows whose it is (the table's policy).
SELECT set_config('app.token_hash', encode(sqlc.arg(token_hash)::bytea, 'hex'), true);

-- name: LiveAccessToken :one
-- A token by its hash, while it works: neither revoked nor expired. Run holding it (HoldToken).
SELECT id, tenant_id, scopes, created_at, expires_at FROM tenants.workspace_access_tokens
WHERE token_hash = @token_hash AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now());

-- name: ActInTenant :exec
-- The workspace the transaction acts in from here on: what a write to a tenant's row needs.
SELECT set_config('app.tenant_id', sqlc.arg(tenant_id)::uuid::text, true);

-- name: TouchAccessToken :exec
-- Marks a token used, at most once a minute: every request reads the token, few need to write it. Run holding it, in
-- its workspace's tenant (HoldToken, then ActInTenant).
UPDATE tenants.workspace_access_tokens SET last_used_at = now()
WHERE token_hash = @token_hash AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute');

-- Single sign-on (sso.go).

-- name: SSOConnection :one
-- The transaction's workspace's connection, locked until the transaction ends.
SELECT * FROM tenants.sso_connections WHERE tenant_id = current_setting('app.tenant_id')::uuid
FOR UPDATE;

-- name: ResealSSOSecrets :exec
-- The connection's secrets sealed again, under the current key: its client secrets and its signing key, its settings,
-- and whether they're tested, unchanged.
UPDATE tenants.sso_connections
SET client_secret = sqlc.narg(client_secret), pending_client_secret = sqlc.narg(pending_client_secret),
  signing_key = sqlc.narg(signing_key)
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id;

-- name: CreateSSOConnection :one
-- The transaction's workspace's connection, its ID given: its secret, or its key, is sealed with the ID as associated
-- data. A SAML connection has neither: its certificates are public.
INSERT INTO tenants.sso_connections (id, protocol, issuer, client_id, client_auth, client_secret, signing_key,
                                     signing_public_key, signing_key_id, saml_sso_url, saml_certificates)
VALUES (@id, @protocol, @issuer, @client_id, @client_auth, sqlc.narg(client_secret), sqlc.narg(signing_key),
        sqlc.narg(signing_public_key), sqlc.narg(signing_key_id), sqlc.narg(saml_sso_url),
        sqlc.narg(saml_certificates))
RETURNING *;

-- name: SetSSOSigningKey :exec
-- The connection's key, made the first time it proves itself by one: kept from then on.
UPDATE tenants.sso_connections
SET signing_key = @signing_key, signing_public_key = @signing_public_key, signing_key_id = @signing_key_id
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND signing_key IS NULL;

-- name: UpdateSSOConnection :one
-- New settings, untested: a test of them records it again.
UPDATE tenants.sso_connections
SET protocol = @protocol, issuer = @issuer, client_id = @client_id, client_auth = @client_auth,
    client_secret = sqlc.narg(client_secret), saml_sso_url = sqlc.narg(saml_sso_url),
    saml_certificates = sqlc.narg(saml_certificates), pending_protocol = NULL, pending_issuer = NULL,
    pending_client_id = NULL, pending_client_secret = NULL, pending_client_auth = NULL, pending_saml_sso_url = NULL,
    pending_saml_certificates = NULL, tested_at = NULL, tested_by = NULL, last_test = NULL, updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid
RETURNING *;

-- name: SetPendingSSOSettings :one
-- A required connection's new settings, kept beside its own until a test of them succeeds.
UPDATE tenants.sso_connections
SET pending_protocol = @protocol, pending_issuer = @issuer, pending_client_id = sqlc.narg(client_id),
    pending_client_auth = sqlc.narg(client_auth), pending_client_secret = sqlc.narg(client_secret),
    pending_saml_sso_url = sqlc.narg(saml_sso_url), pending_saml_certificates = sqlc.narg(saml_certificates),
    last_test = NULL, updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid
RETURNING *;

-- name: TestedSSOConnection :one
-- A test succeeded: its settings, the pending ones put in place if it tested those, are tested, by this owner.
UPDATE tenants.sso_connections
SET protocol = CASE WHEN pending_issuer IS NULL THEN protocol ELSE coalesce(pending_protocol, 'oidc') END,
    issuer = coalesce(pending_issuer, issuer),
    client_id = CASE WHEN pending_issuer IS NULL THEN client_id ELSE coalesce(pending_client_id, '') END,
    client_auth = CASE WHEN pending_issuer IS NULL THEN client_auth
                       ELSE coalesce(pending_client_auth, 'client_secret') END,
    client_secret = CASE WHEN pending_issuer IS NULL THEN client_secret
                         WHEN pending_protocol = 'saml' THEN ''::bytea ELSE pending_client_secret END,
    saml_sso_url = CASE WHEN pending_issuer IS NULL THEN saml_sso_url ELSE pending_saml_sso_url END,
    saml_certificates = CASE WHEN pending_issuer IS NULL THEN saml_certificates ELSE pending_saml_certificates END,
    pending_protocol = NULL, pending_issuer = NULL, pending_client_id = NULL, pending_client_secret = NULL,
    pending_client_auth = NULL, pending_saml_sso_url = NULL, pending_saml_certificates = NULL, tested_at = now(),
    tested_by = @tested_by, last_test = @last_test, updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id AND updated_at = @version
RETURNING *;

-- name: SetSSOLastTest :execrows
-- A test that failed, as it went step by step: kept on the settings it tested, which it leaves as they are (their
-- version too), and only while they're those.
UPDATE tenants.sso_connections SET last_test = @last_test
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id AND updated_at = @version;

-- name: RequireSSO :exec
-- Whether the transaction's workspace requires single sign-on of its members.
UPDATE tenants.workspaces SET sso_required = @required WHERE id = current_setting('app.tenant_id')::uuid;

-- name: DeleteSSOConnection :execrows
DELETE FROM tenants.sso_connections WHERE tenant_id = current_setting('app.tenant_id')::uuid;

-- name: HasVerifiedDomain :one
-- Whether the transaction's workspace has verified a domain.
SELECT EXISTS (SELECT 1 FROM tenants.domains
               WHERE tenant_id = current_setting('app.tenant_id')::uuid AND verified_at IS NOT NULL);

-- name: MemberIDs :many
-- Every member of the transaction's workspace, by user ID.
SELECT user_id FROM tenants.memberships WHERE tenant_id = current_setting('app.tenant_id')::uuid
ORDER BY user_id;

-- name: SSORequired :one
-- Whether the transaction's workspace requires single sign-on of its members, and its slug.
SELECT sso_required, slug FROM tenants.workspaces WHERE id = current_setting('app.tenant_id')::uuid;

-- name: DeleteRecoveryCodes :exec
-- A person's recovery codes in the transaction's workspace, or everyone's with no person named.
DELETE FROM tenants.sso_recovery_codes
WHERE tenant_id = current_setting('app.tenant_id')::uuid
  AND (sqlc.narg(user_id)::uuid IS NULL OR user_id = sqlc.narg(user_id)::uuid);

-- name: AddRecoveryCodes :exec
INSERT INTO tenants.sso_recovery_codes (user_id, code_hash)
SELECT @user_id::uuid, unnest(@code_hashes::bytea[]);

-- name: RecoveryCodesLeft :one
-- How many unused recovery codes a person has, in the transaction's workspace.
SELECT count(*) FROM tenants.sso_recovery_codes
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND user_id = @user_id AND used_at IS NULL;

-- name: UseRecoveryCode :execrows
-- Spends one of a person's recovery codes: once only.
UPDATE tenants.sso_recovery_codes SET used_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND user_id = @user_id AND code_hash = @code_hash
  AND used_at IS NULL;

-- name: LookUpSSO :exec
-- Acting as no one (no workspace, and a person with no memberships), for this transaction alone, naming the domain
-- an address is at and the slug a link names: what shows the verified domain it's at (the sso_domain policy) and the
-- workspace with that slug (sso_slug), and nothing else.
SELECT set_config('app.user_id', '00000000-0000-0000-0000-000000000000', true),
       set_config('app.sso_domain', sqlc.arg(domain)::text, true),
       set_config('app.sso_slug', sqlc.arg(slug)::text, true);

-- name: SSODomainWorkspaces :many
-- The workspaces with a verified domain the named address's domain is, or is under (LookUpSSO).
SELECT DISTINCT tenant_id FROM tenants.domains
WHERE verified_at IS NOT NULL
  AND (domain = sqlc.arg(domain)::text OR right(sqlc.arg(domain)::text, char_length(domain) + 1) = '.' || domain);

-- name: SSOSlugWorkspace :one
-- The workspace with the named slug (LookUpSSO).
SELECT id FROM tenants.workspaces WHERE slug = sqlc.arg(slug)::text;

-- name: LockWorkspaceTally :exec
-- Holds the install's count of workspaces until the transaction ends: in single-workspace mode, making one takes it
-- first, so two at once can't each find there's none and both make one.
SELECT pg_advisory_xact_lock(hashtextextended('tenants.workspace_tally', 0));

-- name: WorkspaceTotal :one
-- How many workspaces the install has, every tenant's: the count kept beside them (workspace_tally), never their rows.
SELECT coalesce(sum(delta), 0)::bigint AS total FROM tenants.workspace_tally;

-- name: LookUpInvitations :exec
-- For the rest of the transaction, someone without an account yet, whose address is the one named: what shows the
-- invitations to that address (the invitations policy, by app.user_emails), and nothing else of anyone's.
SELECT set_config('app.user_id', '00000000-0000-0000-0000-000000000000', true),
       set_config('app.user_emails', CAST(ARRAY[lower(sqlc.arg(email)::text)] AS text), true);

-- name: AddressInvited :one
-- Whether an invitation that still works is waiting for the address named (LookUpInvitations), in any workspace.
SELECT EXISTS (
  SELECT 1 FROM tenants.invitations WHERE lower(email) = lower(sqlc.arg(email)::text) AND expires_at > now()
) AS invited;

-- name: LookUpSSOKeys :exec
-- Acting as no one, for this transaction alone, naming a connection: what shows its row (the sso_keys policy), to
-- publish its public key, and nothing else.
SELECT set_config('app.user_id', '00000000-0000-0000-0000-000000000000', true),
       set_config('app.sso_connection', sqlc.arg(id)::uuid::text, true);

-- name: SSOPublicKey :one
-- The named connection's public key (LookUpSSOKeys), while it proves itself by its key, or will once a test of pending
-- settings that do succeeds.
SELECT signing_public_key, signing_key_id FROM tenants.sso_connections
WHERE id = @id AND signing_key IS NOT NULL
  AND (client_auth = 'private_key_jwt' OR pending_client_auth = 'private_key_jwt');

-- name: TakeSSOAssertion :execrows
-- A SAML assertion taken, by its issuer and ID, until it expires: none if it was taken already, so each is good once.
INSERT INTO tenants.sso_assertions (issuer, assertion_id, expires_at) VALUES (@issuer, @assertion_id, @expires_at)
ON CONFLICT ON CONSTRAINT sso_assertions_pkey DO NOTHING;

-- name: DeleteExpiredSSOAssertions :exec
-- The transaction's workspace's assertions that have expired, a hundred at a time: they can't be taken again anyway.
DELETE FROM tenants.sso_assertions
WHERE tenant_id = current_setting('app.tenant_id')::uuid
  AND (issuer, assertion_id) IN (SELECT issuer, assertion_id FROM tenants.sso_assertions
                                 WHERE tenant_id = current_setting('app.tenant_id')::uuid AND expires_at <= now()
                                 ORDER BY expires_at LIMIT 100);

-- Directory sync (scim.go).

-- name: CreateSCIMToken :one
INSERT INTO tenants.scim_tokens (name, token_hash, token_hint, created_by)
VALUES (@name, @token_hash, @token_hint, @created_by)
RETURNING *;

-- name: SCIMTokens :many
-- The transaction's workspace's directory sync tokens, the newest first, a page at a time: those after the cursor's
-- token (keyset pagination), LIMIT one past the page.
SELECT * FROM tenants.scim_tokens WHERE tenant_id = current_setting('app.tenant_id')::uuid
  AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: SCIMTokenCount :one
SELECT count(*) FROM tenants.scim_tokens WHERE tenant_id = current_setting('app.tenant_id')::uuid;

-- name: DeleteSCIMToken :one
-- One of the transaction's workspace's directory sync tokens, revoked: none if there's no such token.
DELETE FROM tenants.scim_tokens WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id
RETURNING id;

-- name: UseSCIMToken :one
-- The transaction's workspace's token with this hash, marked used, at most once a minute: no row for none.
UPDATE tenants.scim_tokens
SET last_used_at = CASE WHEN last_used_at IS NULL OR last_used_at < now() - interval '1 minute' THEN now()
                        ELSE last_used_at END
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND token_hash = @token_hash
RETURNING id;

-- name: CreateSCIMUser :one
INSERT INTO tenants.scim_users (user_name, external_id, email, given_name, family_name, display_name, active, user_id)
VALUES (@user_name, sqlc.narg(external_id), @email, sqlc.narg(given_name), sqlc.narg(family_name),
        sqlc.narg(display_name), @active, sqlc.narg(user_id))
RETURNING *;

-- name: SCIMUser :one
-- One of the transaction's workspace's provisioned people, by ID, locked until the transaction ends.
SELECT * FROM tenants.scim_users WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id
FOR UPDATE;

-- name: SCIMUsers :many
-- Every person the transaction's workspace's provider has provisioned, the oldest first.
SELECT * FROM tenants.scim_users WHERE tenant_id = current_setting('app.tenant_id')::uuid
ORDER BY created_at, id;

-- name: UpdateSCIMUser :one
UPDATE tenants.scim_users
SET user_name = @user_name, external_id = sqlc.narg(external_id), email = @email,
    given_name = sqlc.narg(given_name), family_name = sqlc.narg(family_name), display_name = sqlc.narg(display_name),
    active = @active, user_id = sqlc.narg(user_id), updated_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id
RETURNING *;

-- name: DeleteSCIMUser :one
DELETE FROM tenants.scim_users WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id
RETURNING *;

-- name: UnlinkedSCIMUser :one
-- The active person provisioned at this address with no account linked yet, locked until the transaction ends.
SELECT * FROM tenants.scim_users
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND email = lower(@email) AND active AND user_id IS NULL
FOR UPDATE;

-- name: SCIMUserOf :one
-- The person provisioned and linked to this account, if any.
SELECT * FROM tenants.scim_users WHERE tenant_id = current_setting('app.tenant_id')::uuid AND user_id = @user_id;

-- name: DeleteExpiredSCIMTestCredentials :exec
-- The transaction's workspace's test credentials past their minute: none is ever used again.
DELETE FROM tenants.scim_test_credentials
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND expires_at <= now();

-- name: CreateSCIMTestCredential :one
-- A credential for a directory sync test: its hash, kept until it expires.
INSERT INTO tenants.scim_test_credentials (token_hash, created_by, expires_at)
VALUES (@token_hash, @created_by, @expires_at)
RETURNING id;

-- name: UseSCIMTestCredential :one
-- The transaction's workspace's test credential with this hash, if it hasn't expired: no row for none.
SELECT id FROM tenants.scim_test_credentials
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND token_hash = @token_hash AND expires_at > now();

-- name: DeleteSCIMTestCredential :exec
DELETE FROM tenants.scim_test_credentials WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id;

-- name: RecordSCIMRequest :exec
-- A request the workspace's SCIM endpoint answered, as recent activity keeps it: nothing the provider sent.
INSERT INTO tenants.scim_requests (operation, resource_type, status, duration_ms, token_id, test)
VALUES (@operation, @resource_type, @status, @duration_ms, sqlc.narg(token_id), @test);

-- name: PruneSCIMRequests :exec
-- The transaction's workspace's requests past keeping: older than 30 days, or past its newest 50.
DELETE FROM tenants.scim_requests
WHERE tenant_id = current_setting('app.tenant_id')::uuid
  AND (received_at < now() - interval '30 days'
       OR id < (SELECT r.id FROM tenants.scim_requests r
                WHERE r.tenant_id = current_setting('app.tenant_id')::uuid
                ORDER BY r.id DESC OFFSET 49 LIMIT 1));

-- name: SCIMRequests :many
-- The transaction's workspace's recent requests (its last 50, from the last 30 days), the newest first, a page at a
-- time: those after the cursor's request (keyset pagination), LIMIT one past the page.
SELECT * FROM tenants.scim_requests
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND received_at >= now() - interval '30 days'
  AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: Setup :one
-- What the transaction's workspace has set up, for the assistant to say what's left (internal.go's setupEndpoint):
-- its name and plan, its people, its domains, and its single sign-on.
SELECT w.name, w.plan, w.sso_required,
       (SELECT count(*) FROM tenants.memberships m WHERE m.tenant_id = w.id)::bigint AS members,
       (SELECT count(*) FROM tenants.invitations i WHERE i.tenant_id = w.id AND i.expires_at > now())::bigint
         AS open_invitations,
       (SELECT count(*) FROM tenants.domains d WHERE d.tenant_id = w.id)::bigint AS domains,
       (SELECT count(*) FROM tenants.domains d WHERE d.tenant_id = w.id AND d.verified_at IS NOT NULL)::bigint
         AS verified_domains,
       EXISTS (SELECT 1 FROM tenants.sso_connections c WHERE c.tenant_id = w.id) AS sso_configured
FROM tenants.workspaces w
WHERE w.id = tenants.current_tenant();

-- A workspace's export (export.go): each kind of its part, a page at a time by a keyset of its own, in the
-- transaction's workspace. Never a secret: no token's hash, no sealed key, no domain's challenge.

-- name: ExportMembers :many
SELECT user_id, role, created_at FROM tenants.memberships
WHERE tenant_id = tenants.current_tenant() AND (sqlc.narg(after)::uuid IS NULL OR user_id > sqlc.narg(after)::uuid)
ORDER BY user_id
LIMIT @row_limit;

-- name: ExportInvitations :many
SELECT id, email, user_id, role, invited_by, created_at, sent_at, expires_at FROM tenants.invitations
WHERE tenant_id = tenants.current_tenant() AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: ExportTeams :many
SELECT id, slug, name, description, created_at, version FROM tenants.teams
WHERE tenant_id = tenants.current_tenant() AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: ExportTeamMembers :many
SELECT team_id, user_id, role, created_at FROM tenants.team_members
WHERE tenant_id = tenants.current_tenant()
  AND (sqlc.narg(after_team)::uuid IS NULL
       OR (team_id, user_id) > (sqlc.narg(after_team)::uuid, sqlc.narg(after_user)::uuid))
ORDER BY team_id, user_id
LIMIT @row_limit;

-- name: ExportDomains :many
SELECT id, domain, verified_at, joining_enabled, created_at FROM tenants.domains
WHERE tenant_id = tenants.current_tenant() AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: ExportSSOConnections :many
SELECT id, protocol, issuer, client_id, client_auth, saml_sso_url, tested_at, tested_by, created_at, updated_at
FROM tenants.sso_connections
WHERE tenant_id = tenants.current_tenant() AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: ExportAccessTokens :many
SELECT id, name, token_hint, scopes, created_by, created_at, expires_at, last_used_at, revoked_at
FROM tenants.workspace_access_tokens
WHERE tenant_id = tenants.current_tenant() AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: ExportSCIMTokens :many
SELECT id, name, token_hint, created_by, created_at, last_used_at FROM tenants.scim_tokens
WHERE tenant_id = tenants.current_tenant() AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: ExportLegalHolds :many
SELECT * FROM tenants.legal_holds
WHERE tenant_id = tenants.current_tenant() AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: ImportTeamByID :one
-- One of the transaction's workspace's teams, by its ID: what an import's row of it became.
SELECT id, slug, name, description FROM tenants.teams WHERE tenant_id = tenants.current_tenant() AND id = @id;

-- name: ImportTeamBySlug :one
-- One of the transaction's workspace's teams, by its slug: the team an imported row matches, where none was imported.
SELECT id, slug, name, description FROM tenants.teams WHERE tenant_id = tenants.current_tenant() AND slug = @slug;

-- name: LockLegalHolds :exec
-- Holds the transaction's workspace's legal holds until it ends: placing one takes it, and so does removing what one
-- may cover (retention.go), which reads the holds after it, so a hold placed while a batch is removed waits for the
-- batch, and the next batch sees it.
SELECT pg_advisory_xact_lock(hashtextextended('tenants.legal_holds:' || current_setting('app.tenant_id'), 0));

-- name: PlaceLegalHold :one
-- Into the transaction's workspace.
INSERT INTO tenants.legal_holds (name, reason, kinds, placed_by) VALUES (@name, @reason, @kinds, @placed_by)
RETURNING *;

-- name: LegalHolds :many
-- The transaction's workspace's legal holds, the newest first, a page at a time: those after the cursor's (keyset),
-- LIMIT one past the page; in force alone, released alone, or both (null).
SELECT * FROM tenants.legal_holds
WHERE tenant_id = current_setting('app.tenant_id')::uuid
  AND (sqlc.narg(in_force)::boolean IS NULL OR (released_at IS NULL) = sqlc.narg(in_force)::boolean)
  AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: LegalHold :one
-- One of the transaction's workspace's legal holds, by its ID.
SELECT * FROM tenants.legal_holds WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id;

-- name: LegalHoldsInForce :many
-- The transaction's workspace's holds in force: what retention asks for.
SELECT id, kinds FROM tenants.legal_holds
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND released_at IS NULL
ORDER BY id;

-- name: ReleaseLegalHold :one
-- Releases one of the transaction's workspace's holds in force: no row when it's released already, or isn't one.
UPDATE tenants.legal_holds SET released_by = @released_by, released_at = now()
WHERE tenant_id = current_setting('app.tenant_id')::uuid AND id = @id AND released_at IS NULL
RETURNING *;


-- The workspace directory (operators.go): what finds a workspace for the operators' search.

-- name: SearchDirectory :many
-- The workspaces this finds, by their ID, their slug or a verified domain exactly, or their name's start (however
-- it's cased), by ID, a page at a time: those after the cursor's (keyset pagination).
SELECT id, slug, name, created_at FROM tenants.workspace_directory
WHERE (id = sqlc.narg(id)::uuid OR slug = lower(@query) OR lower(@query) = ANY (domains)
       OR lower(name) LIKE replace(replace(replace(lower(@query), '\', '\'), '%', '\%'), '_', '\_') || '%')
  AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @row_limit;

-- name: OperatorWorkspace :one
-- The transaction's workspace, as an operator sees it: with how many members it has.
SELECT w.*, (SELECT count(*) FROM tenants.memberships m WHERE m.tenant_id = w.id)::bigint AS members
FROM tenants.workspaces w WHERE w.id = tenants.current_tenant();

-- name: VerifiedDomains :many
-- The transaction's workspace's domains, each with when it was verified, by name.
SELECT domain, verified_at FROM tenants.domains WHERE tenant_id = tenants.current_tenant() ORDER BY domain;

-- Complimentary grants (complimentary.go).

-- name: EndOpenGrant :exec
-- Ends the transaction's workspace's grant that hasn't ended: now, or when it lapsed if that's passed.
UPDATE tenants.complimentary_grants SET ended_at = least(now(), coalesce(ends_at, now()))
WHERE tenant_id = tenants.current_tenant() AND ended_at IS NULL;

-- name: CreateGrant :one
INSERT INTO tenants.complimentary_grants (kind, reason, granted_by, ends_at)
VALUES (@kind, @reason, sqlc.narg(granted_by), sqlc.narg(ends_at))
RETURNING *;

-- name: Grants :many
-- The transaction's workspace's grants, newest first, a page at a time: those before the cursor's (keyset
-- pagination).
SELECT * FROM tenants.complimentary_grants
WHERE tenant_id = tenants.current_tenant() AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @row_limit;

-- name: Grant :one
-- One of the transaction's workspace's grants, held until the transaction ends.
SELECT * FROM tenants.complimentary_grants WHERE tenant_id = tenants.current_tenant() AND id = @id FOR UPDATE;

-- name: StandingGrant :one
-- The transaction's workspace's standing grant: not ended, and not past its end.
SELECT * FROM tenants.complimentary_grants
WHERE tenant_id = tenants.current_tenant() AND ended_at IS NULL AND (ends_at IS NULL OR ends_at > now());

-- name: SetGrantEnd :one
-- When a grant that hasn't ended lapses, or null for never.
UPDATE tenants.complimentary_grants SET ends_at = sqlc.narg(ends_at)
WHERE tenant_id = tenants.current_tenant() AND id = @id AND ended_at IS NULL
RETURNING *;

-- name: EndGrant :one
-- Ends a grant that hasn't ended, at @ended_at.
UPDATE tenants.complimentary_grants SET ended_at = @ended_at
WHERE tenant_id = tenants.current_tenant() AND id = @id AND ended_at IS NULL
RETURNING *;
-- name: PresentMembers :many
-- Those of ids who are members of the transaction's workspace: for a field naming a member (objects and records).
SELECT user_id FROM tenants.memberships
WHERE tenant_id = tenants.current_tenant() AND user_id = ANY(@ids::uuid[]);

-- name: PresentTeams :many
-- Those of ids that are the transaction's workspace's teams: for a field naming a team.
SELECT id FROM tenants.teams
WHERE tenant_id = tenants.current_tenant() AND id = ANY(@ids::uuid[]);
-- name: ExpectPurges :exec
-- A deleted workspace's purge, owed by each of these services.
INSERT INTO tenants.workspace_purges (workspace_id, service)
SELECT @workspace_id::uuid, unnest(@services::text[])
ON CONFLICT DO NOTHING;

-- name: ConfirmPurge :exec
-- A service has purged a deleted workspace: the first confirmation stands.
INSERT INTO tenants.workspace_purges (workspace_id, service, purged_at) VALUES (@workspace_id, @service, now())
ON CONFLICT (workspace_id, service) DO UPDATE SET purged_at = coalesce(tenants.workspace_purges.purged_at, now());

-- name: UnconfirmedPurges :many
-- The purges owed since before a time, oldest first.
SELECT * FROM tenants.workspace_purges WHERE purged_at IS NULL AND deleted_at < @before
ORDER BY deleted_at, workspace_id, service LIMIT 100;

-- name: Roles :many
-- The transaction's workspace's own roles, by name, each with how many members hold it.
SELECT r.id, r.key, r.name, r.description, r.published_version, r.version, r.created_at, r.updated_at,
       (SELECT count(*) FROM tenants.memberships m
        WHERE m.tenant_id = r.tenant_id AND m.role_id = r.id)::bigint AS member_count
FROM tenants.roles r
WHERE r.tenant_id = tenants.current_tenant()
ORDER BY lower(r.name), r.id;

-- name: RoleByKey :one
-- One of the transaction's workspace's own roles, by its key, as Roles shows it.
SELECT r.id, r.key, r.name, r.description, r.published_version, r.version, r.created_at, r.updated_at,
       (SELECT count(*) FROM tenants.memberships m
        WHERE m.tenant_id = r.tenant_id AND m.role_id = r.id)::bigint AS member_count
FROM tenants.roles r
WHERE r.tenant_id = tenants.current_tenant() AND r.key = @key;

-- name: RoleCreateDigest :one
-- What the transaction's workspace's role with this ID was made with: null for one made without a digest.
SELECT create_digest FROM tenants.roles WHERE tenant_id = tenants.current_tenant() AND id = @id;

-- name: CreateRole :one
-- Into the transaction's workspace, with the ID given, or a new one: a client may name what it creates.
INSERT INTO tenants.roles (id, key, name, description, create_digest)
VALUES (coalesce(sqlc.narg(id)::uuid, uuidv7()), @key, @name, sqlc.narg(description), @create_digest)
RETURNING id, key, name, description, published_version, version, created_at, updated_at;

-- name: UpdateRole :one
-- A role's new name or description, each left as it is when not given; set_description says whether description is
-- given, null removing it. touch alone makes the role's next version, for a change to its draft. Given the version
-- expected (If-Match), only a role still at it changes, and none comes back otherwise.
UPDATE tenants.roles
SET name = coalesce(sqlc.narg(name), name),
    description = CASE WHEN @set_description::boolean THEN sqlc.narg(description) ELSE description END,
    version = version + 1, updated_at = now()
WHERE tenant_id = tenants.current_tenant() AND id = @id
  AND (sqlc.narg(expected)::integer IS NULL OR version = sqlc.narg(expected)::integer)
RETURNING id, key, name, description, published_version, version, created_at, updated_at;

-- name: PublishRole :one
-- A role's draft published, as published_by: its version is what members with the role get from now on. Given the
-- version expected (If-Match), only a role still at it; none comes back without a draft, or otherwise.
WITH draft AS (
  UPDATE tenants.role_versions v SET published_at = now(), published_by = @published_by
  WHERE v.tenant_id = tenants.current_tenant() AND v.role_id = @id AND v.published_at IS NULL
    AND EXISTS (SELECT 1 FROM tenants.roles r WHERE r.tenant_id = v.tenant_id AND r.id = v.role_id
                AND (sqlc.narg(expected)::integer IS NULL OR r.version = sqlc.narg(expected)::integer))
  RETURNING v.version
)
UPDATE tenants.roles r
SET published_version = (SELECT version FROM draft), version = r.version + 1, updated_at = now()
WHERE r.tenant_id = tenants.current_tenant() AND r.id = @id AND EXISTS (SELECT 1 FROM draft)
RETURNING id, key, name, description, published_version, version, created_at, updated_at;

-- name: DeleteRole :execrows
-- A role and its versions; given the version expected (If-Match), only a role still at it. A role a member holds is
-- the database's memberships_tenant_id_role_id_fkey.
DELETE FROM tenants.roles WHERE tenant_id = tenants.current_tenant() AND id = @id
  AND (sqlc.narg(expected)::integer IS NULL OR version = sqlc.narg(expected)::integer);

-- name: RoleVersions :many
-- A role's published version and its draft, when it has them, the latest first.
SELECT v.version, v.grants, v.created_at, v.published_at, v.published_by
FROM tenants.role_versions v
JOIN tenants.roles r ON r.tenant_id = v.tenant_id AND r.id = v.role_id
WHERE v.tenant_id = tenants.current_tenant() AND v.role_id = @role_id
  AND (v.published_at IS NULL OR v.version = r.published_version)
ORDER BY v.version DESC;

-- name: SaveRoleDraft :exec
-- A role's draft's grants: the draft changed when it has one, or made, the version after its latest, when it hasn't.
INSERT INTO tenants.role_versions (role_id, version, grants)
SELECT @role_id, coalesce(max(version), 0) + 1, @grants FROM tenants.role_versions
WHERE tenant_id = tenants.current_tenant() AND role_id = @role_id
ON CONFLICT (tenant_id, role_id, version) DO NOTHING;

-- name: UpdateRoleDraft :execrows
-- The grants of a role's draft, when it has one.
UPDATE tenants.role_versions SET grants = @grants
WHERE tenant_id = tenants.current_tenant() AND role_id = @role_id AND published_at IS NULL;

-- name: MemberRoleGrants :one
-- What a member's custom role grants them: its published version's grants. No row for a built-in role.
SELECT r.key, v.grants
FROM tenants.memberships m
JOIN tenants.roles r ON r.tenant_id = m.tenant_id AND r.id = m.role_id
JOIN tenants.role_versions v ON v.tenant_id = r.tenant_id AND v.role_id = r.id AND v.version = r.published_version
WHERE m.tenant_id = tenants.current_tenant() AND m.user_id = @user_id;

-- name: RoleHolders :one
-- How many of the transaction's workspace's members hold the role with this ID.
SELECT count(*) FROM tenants.memberships WHERE tenant_id = tenants.current_tenant() AND role_id = @role_id;

-- name: PublishedRoles :many
-- The transaction's workspace's own roles that have a published version, each with its grants.
SELECT r.id, r.key, v.grants
FROM tenants.roles r
JOIN tenants.role_versions v ON v.tenant_id = r.tenant_id AND v.role_id = r.id AND v.version = r.published_version
WHERE r.tenant_id = tenants.current_tenant();

-- name: MemberRoleCounts :many
-- How many of the transaction's workspace's members hold each role, by its key.
SELECT role, count(*)::bigint AS members FROM tenants.memberships
WHERE tenant_id = tenants.current_tenant()
GROUP BY role;

-- name: RoleKey :one
-- The key of the transaction's workspace's role with this ID.
SELECT key FROM tenants.roles WHERE tenant_id = tenants.current_tenant() AND id = @id;
