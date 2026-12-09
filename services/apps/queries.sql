-- name: ClientByClientID :one
-- A client by the client_id it sends, with its app and the app's current version.
SELECT c.id, c.client_id, c.client_type, c.metadata_fetched_at, c.metadata_expires_at,
       a.id AS app_id, a.name, a.source, a.verified, a.status, v.id AS version_id, v.manifest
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
INSERT INTO apps.clients (app_id, client_id, client_type, token_endpoint_auth_method, metadata_fetched_at,
                          metadata_expires_at)
VALUES (@app_id, @client_id, 'public', 'none', now(), @expires_at)
ON CONFLICT (client_id) DO UPDATE SET metadata_fetched_at = now(), metadata_expires_at = excluded.metadata_expires_at,
                                      updated_at = now()
RETURNING id;

-- name: DeleteRedirectURIs :exec
DELETE FROM apps.redirect_uris WHERE client_id = @client_id;

-- name: AddRedirectURI :exec
INSERT INTO apps.redirect_uris (client_id, uri) VALUES (@client_id, @uri) ON CONFLICT DO NOTHING;
