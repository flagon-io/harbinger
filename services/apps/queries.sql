-- name: ClientByClientID :one
-- A client by the client_id it sends, with its app and the app's current version.
SELECT c.id, c.client_id, c.client_type, c.metadata_fetched_at, c.metadata_expires_at, c.metadata_attempted_at,
       c.metadata_imported, a.id AS app_id, a.name, a.source, a.verified, a.status, v.id AS version_id, v.manifest
FROM apps.clients c
JOIN apps.apps a ON a.id = c.app_id
JOIN apps.app_versions v ON v.id = a.current_version_id
WHERE c.client_id = @client_id;

-- name: RedirectURIs :many
SELECT uri FROM apps.redirect_uris WHERE client_id = @client_id ORDER BY uri;

-- name: PutMetadataApp :one
-- A metadata-document client's app, by its slug, which is its client_id's: renamed when its document is.
INSERT INTO apps.apps (slug, name, owner_kind, source)
VALUES (@slug, @name, 'platform', 'metadata_document')
ON CONFLICT (slug) DO UPDATE SET name = excluded.name, updated_at = now()
RETURNING id;

-- name: PutPublishedVersion :exec
-- A version, published as it's recorded, unless the app has it already (a document that changes back is the version
-- it was), and made the app's current one.
WITH put AS (
  INSERT INTO apps.app_versions (app_id, version, manifest, state, published_at)
  VALUES (@app_id, @version, @manifest, 'published', now())
  ON CONFLICT (app_id, version) DO NOTHING
  RETURNING id
)
UPDATE apps.apps a
SET current_version_id = coalesce((SELECT id FROM put),
      (SELECT v.id FROM apps.app_versions v WHERE v.app_id = @app_id AND v.version = @version)),
    updated_at = now()
WHERE a.id = @app_id;

-- name: PutMetadataClient :one
-- A client's document, fetched, or imported by an operator: an imported copy has no expiry, since it's never fresh.
INSERT INTO apps.clients (app_id, client_id, client_type, token_endpoint_auth_method, metadata_fetched_at,
                          metadata_expires_at, metadata_imported)
VALUES (@app_id, @client_id, 'public', 'none', now(), @expires_at, @imported)
ON CONFLICT (client_id) DO UPDATE SET metadata_fetched_at = now(), metadata_expires_at = excluded.metadata_expires_at,
                                      metadata_attempted_at = NULL, metadata_imported = excluded.metadata_imported,
                                      updated_at = now()
RETURNING id;

-- name: MarkMetadataAttempt :exec
-- A refresh that failed for a reason saying nothing about the client: its host refused us or didn't answer.
UPDATE apps.clients SET metadata_attempted_at = now(), updated_at = now() WHERE client_id = @client_id;

-- name: ForgetMetadata :exec
-- A document gone (404, 410) or no longer valid: the copy kept, fetched or imported, never stands in again, whatever
-- its host says next.
UPDATE apps.clients
SET metadata_fetched_at = NULL, metadata_expires_at = NULL, metadata_attempted_at = NULL, metadata_imported = false,
    updated_at = now()
WHERE client_id = @client_id;

-- name: DeleteRedirectURIs :exec
DELETE FROM apps.redirect_uris WHERE client_id = @client_id;

-- name: AddRedirectURI :exec
INSERT INTO apps.redirect_uris (client_id, uri) VALUES (@client_id, @uri) ON CONFLICT DO NOTHING;

-- name: CreateAuthorizationRequest :one
-- As its person (database.AsUser).
INSERT INTO apps.authorization_requests (client_id, app_version_id, redirect_uri, scopes, resource, state,
                                         code_challenge)
VALUES (@client_id, @app_version_id, @redirect_uri, @scopes, @resource, sqlc.narg(state), @code_challenge)
RETURNING id, expires_at;

-- name: LockAuthorizationRequest :one
-- A live request of the person's (database.AsUser), held until the decision's transaction ends.
SELECT * FROM apps.authorization_requests WHERE id = @id AND expires_at > now() FOR UPDATE;

-- name: DeleteAuthorizationRequest :exec
DELETE FROM apps.authorization_requests WHERE id = @id;

-- name: LiveAuthorization :one
-- The person's live grant to a client (database.AsUser), held until the transaction ends.
SELECT * FROM apps.authorizations
WHERE user_id = @user_id AND client_id = @client_id AND revoked_at IS NULL
FOR UPDATE;

-- name: AuthorizationWorkspaces :many
SELECT tenant_id FROM apps.authorization_workspaces WHERE authorization_id = @authorization_id ORDER BY tenant_id;

-- name: CreateAuthorization :one
INSERT INTO apps.authorizations (client_id, app_version_id, scopes, workspace_mode)
VALUES (@client_id, @app_version_id, @scopes, @workspace_mode)
RETURNING id;

-- name: UpdateAuthorization :exec
UPDATE apps.authorizations
SET scopes = @scopes, workspace_mode = @workspace_mode, app_version_id = @app_version_id, updated_at = now()
WHERE id = @id;

-- name: AddAuthorizationWorkspace :execrows
INSERT INTO apps.authorization_workspaces (tenant_id, authorization_id, user_id, client_id)
VALUES (@tenant_id, @authorization_id, @user_id, @client_id)
ON CONFLICT DO NOTHING;

-- name: CreateAuthorizationCode :exec
INSERT INTO apps.authorization_codes (code_hash, authorization_id, user_id, client_id, redirect_uri, code_challenge,
                                      scopes, resource)
VALUES (@code_hash, @authorization_id, @user_id, @client_id, @redirect_uri, @code_challenge, @scopes, @resource);

-- name: LockCode :one
-- A code by its hash, whoever's it is, held until the exchange's transaction ends.
SELECT * FROM apps.authorization_codes WHERE code_hash = @code_hash FOR UPDATE;

-- name: UseCode :exec
UPDATE apps.authorization_codes SET used_at = now(), family_id = @family_id WHERE id = @id;

-- name: LiveAuthorizationByID :one
-- As its person (database.AsUser).
SELECT * FROM apps.authorizations WHERE id = @id AND revoked_at IS NULL;

-- name: CreateTokenFamily :one
INSERT INTO apps.token_families (authorization_id, user_id, client_id, resource)
VALUES (@authorization_id, @user_id, @client_id, @resource)
RETURNING id;

-- name: RevokeTokenFamily :exec
UPDATE apps.token_families SET revoked_at = now() WHERE id = @id AND revoked_at IS NULL;

-- name: RemoveGrantWorkspace :many
-- As the person (database.AsUser): the workspace taken from every grant of theirs that reached it, as when they leave
-- it; the live grants it was taken from, and whether each now reaches no workspace at all.
WITH removed AS (
  DELETE FROM apps.authorization_workspaces
  WHERE user_id = current_setting('app.user_id')::uuid AND tenant_id = @tenant_id
  RETURNING authorization_id
)
SELECT a.id, a.client_id, (a.workspace_mode = 'selected' AND NOT EXISTS (
  SELECT 1 FROM apps.authorization_workspaces w WHERE w.authorization_id = a.id AND w.tenant_id <> @tenant_id
))::boolean AS reaches_none
FROM removed r
JOIN apps.authorizations a ON a.id = r.authorization_id
WHERE a.revoked_at IS NULL
ORDER BY a.id;

-- name: RevokeTokenFamilies :exec
-- Every live family under a grant.
UPDATE apps.token_families SET revoked_at = now() WHERE authorization_id = @authorization_id AND revoked_at IS NULL;

-- name: CreateAccessToken :exec
INSERT INTO apps.access_tokens (token_hash, family_id, scopes) VALUES (@token_hash, @family_id, @scopes);

-- name: CreateRefreshToken :exec
INSERT INTO apps.refresh_tokens (token_hash, family_id, scopes) VALUES (@token_hash, @family_id, @scopes);

-- name: ClientByID :one
SELECT c.client_id, c.client_type, a.name FROM apps.clients c JOIN apps.apps a ON a.id = c.app_id WHERE c.id = @id;

-- name: LiveAccessToken :one
-- A live access token by its hash, whoever's it is: unexpired, its family not revoked, its app active (a suspended or
-- deleted app's tokens stop at once). With when it expires and when its family began: a workspace's maximum token
-- lifetime holds the family's age to it (auth.Principal.WithinLifetime).
SELECT t.id, t.scopes, t.expires_at, f.authorization_id, f.user_id, f.resource, f.created_at AS family_created_at,
       c.app_id
FROM apps.access_tokens t
JOIN apps.token_families f ON f.id = t.family_id
JOIN apps.clients c ON c.id = f.client_id
JOIN apps.apps a ON a.id = c.app_id
WHERE t.token_hash = @token_hash AND t.expires_at > now() AND f.revoked_at IS NULL AND a.status = 'active';

-- name: LockRefreshToken :one
-- A refresh token by its hash, whoever's it is, with its family, both held until the transaction ends.
SELECT r.id, r.scopes, r.expires_at, r.used_at, f.id AS family_id, f.authorization_id, f.user_id, f.client_id,
       f.resource, f.revoked_at
FROM apps.refresh_tokens r
JOIN apps.token_families f ON f.id = r.family_id
WHERE r.token_hash = @token_hash
FOR UPDATE OF r, f;

-- name: UseRefreshToken :exec
UPDATE apps.refresh_tokens SET used_at = now() WHERE id = @id;

-- name: AccessTokenFamily :one
-- An access token by its hash, live or not, with whose it is.
SELECT t.id, f.id AS family_id, f.user_id, f.client_id
FROM apps.access_tokens t
JOIN apps.token_families f ON f.id = t.family_id
WHERE t.token_hash = @token_hash;

-- name: ExpireAccessToken :execrows
UPDATE apps.access_tokens SET expires_at = now() WHERE id = @id AND expires_at > now();

-- Authorized apps (docs/engineering/apps.md#settings-and-admin-surfaces): a person's grants as they see them, and the
-- grants reaching a workspace as its owners and admins do.

-- name: AuthorizedApps :many
-- The person's live grants (database.AsUser), with their apps and the workspaces each reaches, a page at a time, in
-- the order sort names: granted (newest first), last_used (most recently first, never used last) or name (A to Z).
-- A page starts after the cursor's grant (keyset pagination), by the same key the list is sorted by.
SELECT g.id, g.scopes, g.workspace_mode, g.created_at, g.last_used_at, c.client_id, a.id AS app_id, a.name,
       a.verified, a.source, lower(a.name)::text AS sort_name,
       coalesce(g.last_used_at, 'epoch'::timestamptz)::timestamptz AS sort_used,
       ARRAY(SELECT w.tenant_id FROM apps.authorization_workspaces w WHERE w.authorization_id = g.id
             ORDER BY w.tenant_id)::uuid[] AS workspaces
FROM apps.authorizations g
JOIN apps.clients c ON c.id = g.client_id
JOIN apps.apps a ON a.id = c.app_id
WHERE g.user_id = current_setting('app.user_id')::uuid AND g.revoked_at IS NULL
  AND (sqlc.narg(after_id)::uuid IS NULL OR CASE sqlc.arg(sort)::text
    WHEN 'name' THEN (lower(a.name), g.id) > (sqlc.narg(after_name)::text, sqlc.narg(after_id)::uuid)
    WHEN 'last_used' THEN (coalesce(g.last_used_at, 'epoch'::timestamptz), g.id) <
                          (sqlc.narg(after_used)::timestamptz, sqlc.narg(after_id)::uuid)
    ELSE g.id < sqlc.narg(after_id)::uuid END)
ORDER BY CASE WHEN sqlc.arg(sort)::text = 'name' THEN lower(a.name) END,
         CASE WHEN sqlc.arg(sort)::text = 'last_used' THEN coalesce(g.last_used_at, 'epoch'::timestamptz) END DESC,
         CASE WHEN sqlc.arg(sort)::text = 'name' THEN g.id END,
         CASE WHEN sqlc.arg(sort)::text <> 'name' THEN g.id END DESC
LIMIT @row_limit;

-- name: AuthorizedApp :one
-- One of the person's live grants (database.AsUser), as AuthorizedApps has it.
SELECT g.id, g.scopes, g.workspace_mode, g.created_at, g.last_used_at, c.client_id, a.id AS app_id, a.name,
       a.verified, a.source,
       ARRAY(SELECT w.tenant_id FROM apps.authorization_workspaces w WHERE w.authorization_id = g.id
             ORDER BY w.tenant_id)::uuid[] AS workspaces
FROM apps.authorizations g
JOIN apps.clients c ON c.id = g.client_id
JOIN apps.apps a ON a.id = c.app_id
WHERE g.id = @id AND g.user_id = current_setting('app.user_id')::uuid AND g.revoked_at IS NULL;

-- name: LockAuthorizationByID :one
-- One of the person's live grants (database.AsUser), held until the transaction ends.
SELECT * FROM apps.authorizations
WHERE id = @id AND user_id = current_setting('app.user_id')::uuid AND revoked_at IS NULL
FOR UPDATE;

-- name: NarrowAuthorization :exec
UPDATE apps.authorizations SET scopes = @scopes, workspace_mode = @workspace_mode, updated_at = now() WHERE id = @id;

-- name: RevokeAuthorization :exec
UPDATE apps.authorizations SET revoked_at = now(), updated_at = now() WHERE id = @id AND revoked_at IS NULL;

-- name: DeleteAuthorizationWorkspace :execrows
DELETE FROM apps.authorization_workspaces WHERE authorization_id = @authorization_id AND tenant_id = @tenant_id;

-- name: NarrowAccessTokens :exec
-- The live tokens under a grant keep only the scopes it still holds: narrowing a grant narrows what was issued under
-- it for good, so growing the grant again later never widens a token issued before.
UPDATE apps.access_tokens t
SET scopes = ARRAY(SELECT s FROM unnest(t.scopes) s WHERE s = ANY(@scopes::text[]) ORDER BY s)
FROM apps.token_families f
WHERE f.id = t.family_id AND f.authorization_id = @authorization_id AND t.expires_at > now()
  AND NOT t.scopes <@ @scopes::text[];

-- name: NarrowRefreshTokens :exec
UPDATE apps.refresh_tokens t
SET scopes = ARRAY(SELECT s FROM unnest(t.scopes) s WHERE s = ANY(@scopes::text[]) ORDER BY s)
FROM apps.token_families f
WHERE f.id = t.family_id AND f.authorization_id = @authorization_id AND t.used_at IS NULL
  AND t.expires_at > now() AND NOT t.scopes <@ @scopes::text[];

-- name: TouchAuthorization :exec
-- A grant's last use, to the minute: written at most once a minute, however often its tokens are used.
UPDATE apps.authorizations SET last_used_at = now()
WHERE id = @id AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute');

-- name: SetMembers :exec
-- The transaction's workspace's members, as tenants named them, for the grants to every workspace that reach it.
SELECT set_config('app.member_ids', @member_ids::text, true);

-- name: WorkspaceAuthorizedApps :many
-- The live grants reaching the transaction's workspace (database.InTenant, SetMembers first): by its row, or to every
-- workspace of a member's. Each with the resources its tokens were ever issued for (api, mcp), and, given one, only
-- those issued for it. By app name, then app, then grant, so an app's grants are together, a page at a time.
SELECT g.id, g.user_id, g.scopes, g.workspace_mode, g.created_at, g.last_used_at, c.client_id, a.id AS app_id,
       a.name, a.verified, a.source, lower(a.name)::text AS sort_name,
       ARRAY(SELECT DISTINCT f.resource FROM apps.token_families f WHERE f.authorization_id = g.id
             ORDER BY f.resource)::text[] AS resources
FROM apps.authorizations g
JOIN apps.clients c ON c.id = g.client_id
JOIN apps.apps a ON a.id = c.app_id
WHERE g.revoked_at IS NULL
  AND (EXISTS (SELECT 1 FROM apps.authorization_workspaces w
               WHERE w.authorization_id = g.id AND w.tenant_id = apps.current_tenant())
       OR (g.workspace_mode = 'all' AND g.user_id = ANY (apps.current_members())))
  AND (sqlc.narg(resource)::text IS NULL
       OR EXISTS (SELECT 1 FROM apps.token_families f
                  WHERE f.authorization_id = g.id AND f.resource = sqlc.narg(resource)::text))
  AND (sqlc.narg(after_id)::uuid IS NULL
       OR (lower(a.name), a.id, g.id) > (sqlc.narg(after_name)::text, sqlc.narg(after_app_id)::uuid,
                                        sqlc.narg(after_id)::uuid))
ORDER BY lower(a.name), a.id, g.id
LIMIT @row_limit;

-- name: WorkspaceAuthorizedApp :one
-- One live grant reaching the transaction's workspace, as WorkspaceAuthorizedApps has it.
SELECT g.id, g.user_id, g.client_id, g.workspace_mode
FROM apps.authorizations g
WHERE g.id = @id AND g.revoked_at IS NULL
  AND (EXISTS (SELECT 1 FROM apps.authorization_workspaces w
               WHERE w.authorization_id = g.id AND w.tenant_id = apps.current_tenant())
       OR (g.workspace_mode = 'all' AND g.user_id = ANY (apps.current_members())));
-- name: PersonGrants :many
-- Every grant a person has made, revoked ones included, the oldest first, with its app's name and the workspaces it
-- reaches (none for one reaching all of theirs): as that person (database.AsUser), for their export.
SELECT a.id, a.client_id, ap.name AS app_name, a.scopes, a.workspace_mode, a.created_at, a.updated_at,
       a.last_used_at, a.revoked_at,
       coalesce((SELECT array_agg(w.tenant_id ORDER BY w.tenant_id) FROM apps.authorization_workspaces w
                 WHERE w.authorization_id = a.id), '{}')::uuid[] AS workspaces
FROM apps.authorizations a
JOIN apps.clients c ON c.id = a.client_id
JOIN apps.apps ap ON ap.id = c.app_id
WHERE a.user_id = current_setting('app.user_id')::uuid
ORDER BY a.id;

-- name: RevokePersonGrants :many
-- Every live grant of a person's, revoked: as that person (database.AsUser), when they delete their account. The
-- grants it revoked.
UPDATE apps.authorizations SET revoked_at = now(), updated_at = now()
WHERE user_id = current_setting('app.user_id')::uuid AND revoked_at IS NULL
RETURNING id;

-- name: DeletePersonGrantWorkspaces :exec
-- The workspaces every grant of a person's reached, so none shows in a workspace's list: as that person.
DELETE FROM apps.authorization_workspaces WHERE user_id = current_setting('app.user_id')::uuid;

-- name: DeletePersonAuthorizationRequests :exec
-- Every request waiting for a person's decision: as that person.
DELETE FROM apps.authorization_requests WHERE user_id = current_setting('app.user_id')::uuid;
-- Registered apps (registered.go, secrets.go): a workspace's own apps, their versions and their client
-- secrets. None is tenant-owned: who may see and change one is its owner, checked in Go before any of these runs.

-- name: CreateRegisteredApp :one
INSERT INTO apps.apps (slug, name, owner_kind, owner_id, source, visibility, created_by)
VALUES (@slug, @name, @owner_kind, @owner_id, 'registered', @visibility, @created_by)
RETURNING id;

-- name: CreateRegisteredClient :exec
-- A registered app's one client: confidential, proving itself with a client secret. Its client_id is its own ID, as
-- the API writes it.
INSERT INTO apps.clients (id, app_id, client_id, client_type, token_endpoint_auth_method)
VALUES (@id, @app_id, @client_id, 'confidential', 'client_secret_basic');

-- name: RegisteredApp :one
-- A registered app that isn't deleted, with its client.
SELECT a.id, a.slug, a.name, a.owner_kind, a.owner_id, a.visibility, a.status, a.verified, a.current_version_id,
       a.created_at, a.updated_at, c.id AS client_row_id, c.client_id
FROM apps.apps a
JOIN apps.clients c ON c.app_id = a.id
WHERE a.id = @id AND a.source = 'registered' AND a.status <> 'deleted';

-- name: OwnerApps :many
-- An owner's registered apps, the newest first, a page at a time.
SELECT a.id, a.slug, a.name, a.owner_kind, a.owner_id, a.visibility, a.status, a.verified, a.current_version_id,
       a.created_at, a.updated_at, c.id AS client_row_id, c.client_id
FROM apps.apps a
JOIN apps.clients c ON c.app_id = a.id
WHERE a.owner_kind = @owner_kind AND a.owner_id = @owner_id AND a.source = 'registered' AND a.status <> 'deleted'
  AND (sqlc.narg(after)::uuid IS NULL OR a.id < sqlc.narg(after)::uuid)
ORDER BY a.id DESC
LIMIT @lim;

-- name: AppVersion :one
SELECT * FROM apps.app_versions WHERE id = @id AND app_id = @app_id;

-- name: AppVersions :many
-- An app's versions, the newest first, a page at a time.
SELECT * FROM apps.app_versions
WHERE app_id = @app_id AND (sqlc.narg(after)::uuid IS NULL OR id < sqlc.narg(after)::uuid)
ORDER BY id DESC
LIMIT @lim;

-- name: WorkingVersions :many
-- What an owner sees of each of their apps: its draft, if it has one, and its current version.
SELECT v.* FROM apps.app_versions v
WHERE v.app_id = ANY(@app_ids::uuid[])
  AND (v.state = 'draft' OR v.id IN (SELECT a.current_version_id FROM apps.apps a WHERE a.id = ANY(@app_ids::uuid[])));

-- name: LockDraft :one
SELECT * FROM apps.app_versions WHERE app_id = @app_id AND state = 'draft' FOR UPDATE;

-- name: LockRegisteredApp :one
-- Held until the transaction ends: one change to an app at a time.
SELECT id, current_version_id FROM apps.apps WHERE id = @id AND status <> 'deleted' FOR UPDATE;

-- name: NextVersion :one
-- The number the app's next version takes: one past its highest.
SELECT (coalesce(max(version::bigint), 0) + 1)::bigint
FROM apps.app_versions WHERE app_id = @app_id AND version ~ '^[0-9]{1,15}$';

-- name: CreateDraft :one
INSERT INTO apps.app_versions (app_id, version, manifest) VALUES (@app_id, @version, @manifest) RETURNING *;

-- name: UpdateDraft :one
UPDATE apps.app_versions SET manifest = @manifest WHERE id = @id AND state = 'draft' RETURNING *;

-- name: PublishDraft :one
UPDATE apps.app_versions SET state = 'published', published_at = now()
WHERE id = @id AND app_id = @app_id AND state = 'draft'
RETURNING *;

-- name: MakeCurrent :exec
-- A version published: the app's current one, its name the version's.
UPDATE apps.apps SET current_version_id = @version_id, name = @name, updated_at = now() WHERE id = @id;

-- name: SetVisibility :exec
UPDATE apps.apps SET visibility = @visibility, updated_at = now() WHERE id = @id;

-- name: DeleteApp :exec
UPDATE apps.apps SET status = 'deleted', deleted_at = now(), updated_at = now() WHERE id = @id;

-- name: LockClient :one
SELECT id FROM apps.clients WHERE id = @id FOR UPDATE;

-- name: LiveClientSecrets :many
SELECT * FROM apps.client_secrets WHERE client_id = @client_id AND revoked_at IS NULL ORDER BY id DESC;

-- name: CreateClientSecret :one
INSERT INTO apps.client_secrets (client_id, secret_hash, secret_hint, created_by)
VALUES (@client_id, @secret_hash, @secret_hint, @created_by)
RETURNING *;

-- name: RevokeClientSecret :execrows
UPDATE apps.client_secrets SET revoked_at = now() WHERE id = @id AND client_id = @client_id AND revoked_at IS NULL;

-- name: RevokeClientSecrets :exec
UPDATE apps.client_secrets SET revoked_at = now() WHERE client_id = @client_id AND revoked_at IS NULL;

-- name: ClientSecretMatches :one
-- Whether secret_hash is a live secret of the client: what the token endpoint checks, noting its use.
WITH used AS (
  UPDATE apps.client_secrets SET last_used_at = now()
  WHERE client_id = @client_id AND secret_hash = @secret_hash AND revoked_at IS NULL
  RETURNING id
)
SELECT EXISTS (SELECT 1 FROM used)::boolean;

-- Installations (installations.go): in a workspace's tenant (database.InTenant), or as the app they're of (asApp).

-- name: InstallableApp :one
-- An active app a workspace may install with a published version, registered or first-party, by its slug.
SELECT a.id, a.slug, a.name, a.owner_kind, a.owner_id, a.visibility, a.verified, v.id AS version_id, v.version,
       v.manifest, a.source
FROM apps.apps a
JOIN apps.app_versions v ON v.id = a.current_version_id
WHERE a.slug = @slug AND a.source IN ('registered', 'first_party') AND a.status = 'active';

-- name: InstallableAppByID :one
SELECT a.id, a.slug, a.name, a.owner_kind, a.owner_id, a.visibility, a.verified, v.id AS version_id, v.version,
       v.manifest, a.source
FROM apps.apps a
JOIN apps.app_versions v ON v.id = a.current_version_id
WHERE a.id = @id AND a.source IN ('registered', 'first_party') AND a.status = 'active';

-- name: PublicApps :many
-- The apps any workspace may install, first-party and registered, the newest first, a page at a time. The
-- first-party apps named unlisted, the foundation apps every workspace has, are part of Harbinger, never listed as apps.
SELECT a.id, a.slug, a.name, a.owner_kind, a.owner_id, a.visibility, a.verified, v.id AS version_id, v.version,
       v.manifest, a.source
FROM apps.apps a
JOIN apps.app_versions v ON v.id = a.current_version_id
WHERE a.source IN ('registered', 'first_party') AND a.status = 'active' AND a.visibility = 'public'
  AND v.manifest ? 'installation'
  AND NOT (a.source = 'first_party' AND a.slug = ANY (@unlisted::text[]))
  AND (sqlc.narg(after)::uuid IS NULL OR a.id < sqlc.narg(after)::uuid)
ORDER BY a.id DESC
LIMIT @lim;

-- name: CreateInstallation :one
INSERT INTO apps.installations (app_id, app_version_id, scopes, events, installed_by, via, configuration_version)
VALUES (@app_id, @app_version_id, @scopes, @events, @installed_by, @via, sqlc.narg(configuration_version))
RETURNING id;

-- name: Installations :many
-- The workspace's installations, the newest first, a page at a time, with their apps and the versions accepted.
SELECT i.id, i.app_id, i.app_version_id, i.scopes, i.events, i.status, i.installed_by, i.created_at, i.updated_at,
       i.suspended_at, a.slug, a.name, a.status AS app_status, a.verified, v.version, v.manifest, i.via,
       i.configuration_version, a.source
FROM apps.installations i
JOIN apps.apps a ON a.id = i.app_id
JOIN apps.app_versions v ON v.id = i.app_version_id
WHERE (sqlc.narg(after)::uuid IS NULL OR i.id < sqlc.narg(after)::uuid)
ORDER BY i.id DESC
LIMIT @lim;

-- name: Installation :one
SELECT i.id, i.app_id, i.app_version_id, i.scopes, i.events, i.status, i.installed_by, i.created_at, i.updated_at,
       i.suspended_at, a.slug, a.name, a.status AS app_status, a.verified, v.version, v.manifest, i.via,
       i.configuration_version, a.source
FROM apps.installations i
JOIN apps.apps a ON a.id = i.app_id
JOIN apps.app_versions v ON v.id = i.app_version_id
WHERE i.id = @id;

-- name: Installed :one
-- Whether the app is installed on the workspace.
SELECT EXISTS (SELECT 1 FROM apps.installations WHERE app_id = @app_id)::boolean;

-- name: InstalledVersion :one
-- The version of the app the workspace's installation of it accepted: none when it isn't installed.
SELECT v.version
FROM apps.installations i
JOIN apps.app_versions v ON v.id = i.app_version_id
WHERE i.app_id = @app_id;

-- name: InstalledApps :many
-- The workspace's installed apps that are on: active, of an active app, by slug.
SELECT a.slug
FROM apps.installations i
JOIN apps.apps a ON a.id = i.app_id
WHERE i.status = 'active' AND a.status = 'active'
ORDER BY a.slug;

-- name: InstalledTools :many
-- The workspace's installations that are on and whose accepted version adds tools, with that version's manifest: the
-- tools the workspace accepted, by app slug.
SELECT i.id, i.app_id, i.app_version_id, i.scopes, a.slug, a.name, v.manifest
FROM apps.installations i
JOIN apps.apps a ON a.id = i.app_id
JOIN apps.app_versions v ON v.id = i.app_version_id
WHERE i.status = 'active' AND a.status = 'active' AND jsonb_array_length(COALESCE(v.manifest -> 'tools', '[]')) > 0
ORDER BY a.slug;

-- name: InstalledToolsOf :one
-- The workspace's installation of the app with this slug, when it's on, with its accepted version's manifest: what a
-- call to one of its tools reads.
SELECT i.id, i.app_id, i.app_version_id, i.scopes, a.slug, a.name, v.manifest
FROM apps.installations i
JOIN apps.apps a ON a.id = i.app_id
JOIN apps.app_versions v ON v.id = i.app_version_id
WHERE a.slug = @slug AND i.status = 'active' AND a.status = 'active';

-- name: InstalledRequirements :many
-- Every installation in the workspace with what its accepted version requires, by slug: what removing one asks.
SELECT i.id, a.slug, a.name, COALESCE(ARRAY(SELECT r ->> 'app' FROM jsonb_array_elements(v.manifest -> 'requires') r),
       '{}')::text[] AS requires
FROM apps.installations i
JOIN apps.apps a ON a.id = i.app_id
JOIN apps.app_versions v ON v.id = i.app_version_id
ORDER BY a.slug;

-- name: LockInstallations :exec
-- Holds the workspace's installations still while some are made or removed together: one install or removal at a
-- time a workspace, so what's required is never removed under an install that needs it.
SELECT pg_advisory_xact_lock(hashtextextended('apps.installations:' || current_setting('app.tenant_id'), 0));

-- name: LockInstallation :one
SELECT * FROM apps.installations WHERE id = @id FOR UPDATE;

-- name: SetInstallationStatus :exec
UPDATE apps.installations
SET status = @status::text, suspended_at = CASE WHEN @status::text = 'suspended' THEN now() END, updated_at = now()
WHERE id = @id;

-- name: UpgradeInstallation :exec
UPDATE apps.installations
SET app_version_id = @app_version_id, scopes = @scopes, events = @events,
    configuration_version = sqlc.narg(configuration_version), updated_at = now()
WHERE id = @id;

-- name: DeleteInstallation :execrows
DELETE FROM apps.installations WHERE id = @id;

-- name: RequestInstall :one
-- A member's request for an app, or the one already pending, which asking again finds: fresh says which.
INSERT INTO apps.installation_requests (kind, app_id, app_version_id, requested_by, via)
VALUES ('install', @app_id, @app_version_id, @requested_by, @via)
ON CONFLICT (tenant_id, app_id) WHERE status = 'pending' AND kind = 'install'
DO UPDATE SET updated_at = now()
RETURNING id, (created_at = updated_at) AS fresh;

-- name: PendingRequests :many
-- The workspace's pending requests, the newest first, a page at a time, with their apps, the versions asked for and,
-- for an upgrade, what its installation holds now.
SELECT r.id, r.kind, r.app_id, r.app_version_id, r.installation_id, r.requested_by, r.status, r.created_at,
       r.updated_at, a.slug, a.name, a.verified, v.version, v.manifest, i.scopes AS installed_scopes,
       iv.manifest AS installed_manifest
FROM apps.installation_requests r
JOIN apps.apps a ON a.id = r.app_id
JOIN apps.app_versions v ON v.id = r.app_version_id
LEFT JOIN apps.installations i ON i.tenant_id = r.tenant_id AND i.id = r.installation_id
LEFT JOIN apps.app_versions iv ON iv.id = i.app_version_id
WHERE r.status = 'pending' AND a.status = 'active'
  AND (sqlc.narg(after)::uuid IS NULL OR r.id < sqlc.narg(after)::uuid)
ORDER BY r.id DESC
LIMIT @lim;

-- name: InstallationRequest :one
SELECT r.id, r.kind, r.app_id, r.app_version_id, r.installation_id, r.requested_by, r.status, r.created_at,
       r.updated_at, a.slug, a.name, a.verified, v.version, v.manifest, i.scopes AS installed_scopes,
       iv.manifest AS installed_manifest
FROM apps.installation_requests r
JOIN apps.apps a ON a.id = r.app_id
JOIN apps.app_versions v ON v.id = r.app_version_id
LEFT JOIN apps.installations i ON i.tenant_id = r.tenant_id AND i.id = r.installation_id
LEFT JOIN apps.app_versions iv ON iv.id = i.app_version_id
WHERE r.id = @id;

-- name: LockInstallationRequest :one
SELECT * FROM apps.installation_requests WHERE id = @id AND status = 'pending' FOR UPDATE;

-- name: DecideInstallationRequest :exec
UPDATE apps.installation_requests
SET status = @status, decided_by = @decided_by, decided_at = now(), updated_at = now()
WHERE id = @id;

-- name: SettleInstallRequests :exec
-- An app installed: a member's pending request for it is answered.
UPDATE apps.installation_requests
SET status = 'approved', decided_by = @decided_by, decided_at = now(), updated_at = now()
WHERE app_id = @app_id AND kind = 'install' AND status = 'pending';

-- name: AppInstallations :many
-- As the app (asApp): every installation of it not at this version, in whichever workspace, with the version it's at.
SELECT i.tenant_id, i.id, i.app_version_id, v.version, i.scopes, i.events, i.installed_by
FROM apps.installations i
JOIN apps.app_versions v ON v.id = i.app_version_id
WHERE i.app_version_id <> @app_version_id
ORDER BY i.tenant_id, i.id;

-- name: RequestUpgrade :exec
-- In the installation's tenant, as its app: a newer version asking for more, replacing an older one's request.
INSERT INTO apps.installation_requests (kind, app_id, app_version_id, installation_id)
VALUES ('upgrade', @app_id, @app_version_id, @installation_id)
ON CONFLICT (tenant_id, installation_id) WHERE status = 'pending' AND kind = 'upgrade'
DO UPDATE SET app_version_id = excluded.app_version_id, updated_at = now();

-- name: DropPendingUpgrade :exec
DELETE FROM apps.installation_requests
WHERE installation_id = @installation_id AND kind = 'upgrade' AND status = 'pending';

-- name: LockSeededApp :exec
-- Holds a seeded app's lock until the transaction ends: two seedings at once take turns over it.
SELECT pg_advisory_xact_lock(hashtextextended('apps.seed:' || @id::text, 0));

-- name: AddSeededApp :execrows
-- A seeded app, by its fixed ID, unless it's there: 0 rows when it is.
INSERT INTO apps.apps (id, slug, name, owner_kind, owner_id, source, visibility, created_by)
VALUES (@id, @slug, @name, 'workspace', @owner_id, 'registered', @visibility, @created_by)
ON CONFLICT (id) DO NOTHING;

-- name: PutSeededApp :exec
-- A seeded app as written: undeleted, active, its owner's, its visibility restored.
INSERT INTO apps.apps (id, slug, name, owner_kind, owner_id, source, visibility, created_by)
VALUES (@id, @slug, @name, 'workspace', @owner_id, 'registered', @visibility, @created_by)
ON CONFLICT (id) DO UPDATE
SET slug = excluded.slug, name = excluded.name, owner_kind = excluded.owner_kind, owner_id = excluded.owner_id,
    source = excluded.source, visibility = excluded.visibility, created_by = excluded.created_by, verified = false,
    status = 'active', deleted_at = NULL, updated_at = now();

-- name: AddSeededClient :exec
-- A seeded app's client, its client_id put back as written.
INSERT INTO apps.clients (id, app_id, client_id, client_type, token_endpoint_auth_method)
VALUES (@id, @app_id, @client_id, 'confidential', 'client_secret_basic')
ON CONFLICT (id) DO UPDATE SET client_id = excluded.client_id, updated_at = now();

-- name: AddSeededVersion :exec
-- A seeded app's version 1, published, unless it's there: once published, it never changes.
INSERT INTO apps.app_versions (id, app_id, version, manifest, state, published_at)
VALUES (@id, @app_id, '1', @manifest, 'published', now())
ON CONFLICT (id) DO NOTHING;

-- name: DeleteDrafts :exec
DELETE FROM apps.app_versions WHERE app_id = @app_id AND state = 'draft';

-- name: AddSeededInstallation :exec
-- In its tenant: a seeded installation, unless the app is installed there already.
INSERT INTO apps.installations (id, app_id, app_version_id, scopes, events, installed_by)
VALUES (@id, @app_id, @app_version_id, @scopes, @events, @installed_by)
ON CONFLICT DO NOTHING;

-- name: PutSeededInstallation :exec
-- In its tenant: a seeded installation as written, active, holding the version and scopes it was seeded with.
INSERT INTO apps.installations (id, app_id, app_version_id, scopes, events, installed_by)
VALUES (@id, @app_id, @app_version_id, @scopes, @events, @installed_by)
ON CONFLICT (tenant_id, id) DO UPDATE
SET app_version_id = excluded.app_version_id, scopes = excluded.scopes, events = excluded.events,
    installed_by = excluded.installed_by, status = 'active', suspended_at = NULL, updated_at = now();

-- name: DeleteAppInstallationsExcept :exec
-- In a tenant: the app's installation there, unless it's the one kept (NULL keeps none).
DELETE FROM apps.installations WHERE app_id = @app_id AND id IS DISTINCT FROM sqlc.narg(keep)::uuid;

-- name: DeleteAppRequests :exec
-- In a tenant: every request there for the app, pending or decided.
DELETE FROM apps.installation_requests WHERE app_id = @app_id;

-- name: AddSeededRequest :exec
-- In its tenant: a member's seeded request, unless the app is installed there, or a request for it is pending.
INSERT INTO apps.installation_requests (id, kind, app_id, app_version_id, requested_by)
SELECT @id, 'install', @app_id, @app_version_id, @requested_by
WHERE NOT EXISTS (SELECT 1 FROM apps.installations WHERE app_id = @app_id)
ON CONFLICT DO NOTHING;

-- name: SetupPlan :one
-- In a tenant: its setup plan.
SELECT * FROM apps.setup_plans;

-- name: PutSetupPlan :one
-- In a tenant: its setup plan, saved, replacing the one it had.
INSERT INTO apps.setup_plans (start, bundles, apps, answers, source, saved_by)
VALUES (@start, @bundles::text[], @apps::text[], @answers, @source, @saved_by)
ON CONFLICT (tenant_id) DO UPDATE
SET start = excluded.start, bundles = excluded.bundles, apps = excluded.apps, answers = excluded.answers,
    source = excluded.source, saved_by = excluded.saved_by, saved_at = now()
RETURNING *;

-- name: ListingCategories :many
-- The install's categories, in order, each with how many listings the catalog shows in it.
SELECT c.slug, c.name, c.summary, count(l.app_id)::int AS listings
FROM apps.categories c
LEFT JOIN (
  SELECT pl.app_id, pl.categories
  FROM apps.listings pl
  JOIN apps.apps a ON a.id = pl.app_id
  WHERE pl.state = 'published' AND a.status = 'active' AND a.visibility = 'public'
) l ON c.slug = ANY (l.categories)
GROUP BY c.slug, c.name, c.summary, c.position
ORDER BY c.position;

-- name: CatalogListings :many
-- The catalog's published listings, matching the words (a tsquery) and the category when they're given, each with its
-- app's current version, ranked against the words. The caller filters further, orders and pages them.
SELECT l.app_id, l.name, l.summary, l.description, l.categories, l.featured_at, l.installations,
       l.first_published_at, a.slug, a.owner_kind, a.owner_id, a.verified, a.source, v.manifest,
       (CASE WHEN sqlc.narg(words)::text IS NULL THEN 0
             ELSE ts_rank(l.search, to_tsquery('english', sqlc.narg(words)::text)) END)::real AS rank
FROM apps.listings l
JOIN apps.apps a ON a.id = l.app_id
JOIN apps.app_versions v ON v.id = a.current_version_id
WHERE l.state = 'published' AND a.status = 'active' AND a.visibility = 'public'
  AND (sqlc.narg(words)::text IS NULL OR l.search @@ to_tsquery('english', sqlc.narg(words)::text))
  AND (sqlc.narg(category)::text IS NULL OR l.categories @> ARRAY[sqlc.narg(category)::text])
  AND (NOT @featured::boolean OR l.featured_at IS NOT NULL)
ORDER BY l.app_id
LIMIT @lim;

-- name: CreateListingRevision :one
-- In the publisher's tenant: a revision submitted for review.
INSERT INTO apps.listing_revisions (app_id, name, summary, description, categories, submitted_by)
VALUES (@app_id, @name, @summary, @description, @categories, @submitted_by)
RETURNING id;

-- name: ListingRevisions :many
-- In the publisher's tenant: an app's listing revisions, the newest first.
SELECT id, app_id, state, name, summary, description, categories, submitted_by, reasons, decided_at, created_at
FROM apps.listing_revisions
WHERE app_id = @app_id
ORDER BY id DESC
LIMIT @lim;

-- name: ListingRevision :one
-- In the publisher's tenant: one revision.
SELECT id, app_id, state, name, summary, description, categories, submitted_by, reasons, decided_at, created_at
FROM apps.listing_revisions
WHERE id = @id;

-- name: PutListingInReview :one
-- The app's listing, made unlisted if it has none, waiting on the revision just submitted. inserted says it's new.
INSERT INTO apps.listings (app_id, in_review_revision_id)
VALUES (@app_id, @revision_id)
ON CONFLICT (app_id) DO UPDATE SET in_review_revision_id = excluded.in_review_revision_id, updated_at = now()
RETURNING (xmax = 0)::boolean AS inserted;

-- name: CountInstallations :exec
-- A new listing's installations, counted once: its app's, seen across workspaces as the app acting as itself
-- (app.app_id), which installations' policy allows. From then on the count is kept as installations change.
UPDATE apps.listings SET installations = (SELECT count(*) FROM apps.installations i WHERE i.app_id = @app_id)
WHERE app_id = @app_id;

-- name: ListingQueue :many
-- The revisions waiting for review, the longest-waiting first, with the app and the workspace that submitted each.
SELECT l.app_id, l.in_review_revision_id::uuid AS revision_id, l.state, l.updated_at, a.slug, a.owner_id
FROM apps.listings l
JOIN apps.apps a ON a.id = l.app_id
WHERE l.in_review_revision_id IS NOT NULL
ORDER BY l.updated_at, l.app_id;

-- name: ListingInReview :one
-- The listing waiting on this revision, with the workspace that owns its app.
SELECT l.app_id, a.owner_id, a.slug
FROM apps.listings l
JOIN apps.apps a ON a.id = l.app_id
WHERE l.in_review_revision_id = @revision_id;

-- name: DecideListingRevision :one
-- In the publisher's tenant: the operator's decision on a revision in review.
UPDATE apps.listing_revisions SET state = @state, reasons = @reasons, decided_at = now()
WHERE id = @id AND state = 'in_review'
RETURNING id, app_id, name, summary, description, categories;

-- name: SupersedeListingRevisions :exec
-- In the publisher's tenant: the app's revisions published before this one.
UPDATE apps.listing_revisions SET state = 'superseded'
WHERE app_id = @app_id AND state = 'published' AND id <> @keep;

-- name: PublishListing :exec
UPDATE apps.listings
SET state = 'published', name = @name, summary = @summary, description = @description, categories = @categories,
    published_revision_id = @revision_id, in_review_revision_id = NULL,
    first_published_at = coalesce(first_published_at, now()), updated_at = now()
WHERE app_id = @app_id;

-- name: ClearListingReview :exec
UPDATE apps.listings SET in_review_revision_id = NULL, updated_at = now()
WHERE app_id = @app_id AND in_review_revision_id = @revision_id;

-- name: FeatureListing :execrows
-- Features the app's published listing on the catalog's home, or stops featuring it.
UPDATE apps.listings l
SET featured_at = CASE WHEN @featured::boolean THEN coalesce(l.featured_at, now()) END, updated_at = now()
FROM apps.apps a
WHERE a.id = l.app_id AND a.slug = @slug AND l.state = 'published';

-- Installation tokens (installtokens.go): minted by the app, as itself (app.app_id) to find its installation, then in
-- the installation's tenant; found by the edge holding the token (HoldToken), then in its tenant.

-- name: AppInstallation :one
-- As its app (app.app_id): its installation with this ID, in whichever workspace, while it's on: active, of an active
-- app.
SELECT i.tenant_id, i.id, i.scopes
FROM apps.installations i
JOIN apps.apps a ON a.id = i.app_id
WHERE i.id = @id AND i.status = 'active' AND a.status = 'active';

-- name: ActAsNoApp :exec
-- The transaction no longer acts as an app: what follows is in a tenant alone.
SELECT set_config('app.app_id', '', true);

-- name: ActInTenant :exec
-- The workspace the transaction acts in from here on: what a write to a tenant's row needs.
SELECT set_config('app.tenant_id', sqlc.arg(tenant_id)::uuid::text, true);

-- name: SweepInstallationTokens :exec
-- In its tenant: the installation's tokens that have expired, which nothing finds again.
DELETE FROM apps.installation_tokens WHERE installation_id = @installation_id AND expires_at <= now();

-- name: CreateInstallationToken :one
INSERT INTO apps.installation_tokens (installation_id, token_hash, scopes)
VALUES (@installation_id, @token_hash, @scopes)
RETURNING id, expires_at;

-- name: HoldToken :exec
-- The token the transaction holds, by its hash: what lets it see that token's row alone, whatever its workspace, before
-- anyone knows whose it is (the table's policy).
SELECT set_config('app.token_hash', encode(sqlc.arg(token_hash)::bytea, 'hex'), true);

-- name: LiveInstallationToken :one
-- An installation token by its hash, while it works: unexpired. Run holding it (HoldToken).
SELECT id, tenant_id, installation_id, scopes, created_at, expires_at FROM apps.installation_tokens
WHERE token_hash = @token_hash AND expires_at > now();

-- name: LiveInstallation :one
-- In its tenant: the installation, while it's on (active, of an active app), with its app's slug, the scopes it holds
-- now and its accepted version's manifest.
SELECT i.app_id, a.slug, i.scopes, v.manifest
FROM apps.installations i
JOIN apps.apps a ON a.id = i.app_id
JOIN apps.app_versions v ON v.id = i.app_version_id
WHERE i.id = @id AND i.status = 'active' AND a.status = 'active';

-- name: InstalledPermissions :many
-- The workspace's installations that are on and whose accepted version declares permissions of its own, with that
-- version's manifest: what the workspace's roles and teams may grant, by app slug.
SELECT a.slug, v.manifest
FROM apps.installations i
JOIN apps.apps a ON a.id = i.app_id
JOIN apps.app_versions v ON v.id = i.app_version_id
WHERE i.status = 'active' AND a.status = 'active' AND jsonb_array_length(COALESCE(v.manifest -> 'permissions', '[]')) > 0
ORDER BY a.slug;
