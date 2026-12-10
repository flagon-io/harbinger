-- name: Head :one
-- The workspace's latest revision's number, 0 before its first.
SELECT coalesce((SELECT revision FROM objects.heads), 0)::bigint AS revision;

-- name: EnsureHead :exec
-- The workspace's row in heads, made the first time it changes its configuration.
INSERT INTO objects.heads (revision) VALUES (0) ON CONFLICT (tenant_id) DO NOTHING;

-- name: LockHead :one
-- Takes the workspace's row's lock, which every change to its configuration holds to its end: changes are serialized,
-- and the revision numbers they take have no gap.
SELECT revision FROM objects.heads FOR UPDATE;

-- name: SetHead :exec
UPDATE objects.heads SET revision = @revision;

-- name: Definitions :many
-- The workspace's definitions, each at its current version: those of objects (by key) and those of fields on them
-- (keyed <object>.<field>).
SELECT d.kind, d.key, d.owner, d.version, d.archived, v.spec, v.revision
FROM objects.definitions d
JOIN objects.definition_versions v ON v.tenant_id = d.tenant_id AND v.kind = d.kind AND v.key = d.key
  AND v.version = d.version
WHERE d.object = ANY(@objects::text[])
ORDER BY d.kind DESC, d.key;

-- name: ObjectKeys :many
-- The keys of the workspace's own objects (custom and configured apps'), archived ones included, a page at a time.
SELECT key, archived FROM objects.definitions
WHERE kind = 'object' AND (sqlc.narg(after)::text IS NULL OR key > sqlc.narg(after)::text)
ORDER BY key
LIMIT @row_limit;

-- name: CountObjects :one
-- How many objects the workspace defines itself, archived ones included: the limit counts them all.
SELECT count(*) FROM objects.definitions WHERE kind = 'object' AND owner = 'workspace';

-- name: CreateRevision :one
INSERT INTO objects.revisions (number, source, message, created_by)
VALUES (@number, @source, @message, sqlc.narg(created_by))
RETURNING *;

-- name: CreateDefinition :exec
INSERT INTO objects.definitions (kind, key, object, owner, version, archived)
VALUES (@kind, @key, @object, @owner, 1, @archived);

-- name: SetDefinition :exec
UPDATE objects.definitions SET version = @version, archived = @archived WHERE kind = @kind AND key = @key;

-- name: CreateDefinitionVersion :exec
INSERT INTO objects.definition_versions (kind, key, version, revision, action, archived, spec)
VALUES (@kind, @key, @version, @revision, @action, @archived, @spec);

-- name: Revisions :many
-- The workspace's revisions, newest first, a page at a time.
SELECT * FROM objects.revisions
WHERE sqlc.narg(before)::bigint IS NULL OR number < sqlc.narg(before)::bigint
ORDER BY number DESC
LIMIT @row_limit;

-- name: Revision :one
SELECT * FROM objects.revisions WHERE id = @id;

-- name: RevisionByNumber :one
SELECT * FROM objects.revisions WHERE number = @number;

-- name: RevisionChanges :many
-- The versions a revision made, by kind and key.
SELECT kind, key, version, action, archived, spec FROM objects.definition_versions
WHERE revision = @revision
ORDER BY kind DESC, key;

-- name: DefinitionsAt :many
-- The workspace's whole configuration as of a revision: each definition's latest version at or before it, a page at
-- a time by kind and key. Archived ones are in it, as archived.
SELECT DISTINCT ON (v.kind, v.key) v.kind, v.key, d.owner, v.version, v.archived, v.spec, v.revision
FROM objects.definition_versions v
JOIN objects.definitions d ON d.tenant_id = v.tenant_id AND d.kind = v.kind AND d.key = v.key
WHERE v.revision <= @revision
  AND (sqlc.narg(after_kind)::text IS NULL
       OR (v.kind, v.key) > (sqlc.narg(after_kind)::text, sqlc.narg(after_key)::text))
ORDER BY v.kind, v.key, v.version DESC
LIMIT @row_limit;

-- name: AllDefinitionsAt :many
-- As DefinitionsAt, every one: what a revert applies.
SELECT DISTINCT ON (v.kind, v.key) v.kind, v.key, d.owner, v.version, v.archived, v.spec, v.revision
FROM objects.definition_versions v
JOIN objects.definitions d ON d.tenant_id = v.tenant_id AND d.kind = v.kind AND d.key = v.key
WHERE v.revision <= @revision
ORDER BY v.kind, v.key, v.version DESC;

-- name: AllDefinitions :many
-- Every one of the workspace's definitions at its current version: what an import's prune and a revert compare.
SELECT d.kind, d.key, d.owner, d.version, d.archived, v.spec, v.revision
FROM objects.definitions d
JOIN objects.definition_versions v ON v.tenant_id = d.tenant_id AND v.kind = d.kind AND v.key = d.key
  AND v.version = d.version
ORDER BY d.kind DESC, d.key;
