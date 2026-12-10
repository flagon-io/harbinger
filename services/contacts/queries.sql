-- name: CreateContact :one
-- A contact with this ID already there (a create retried with its client-made ID, or an ID taken) inserts nothing:
-- no row comes back, and the caller reads what's there.
INSERT INTO contacts.contacts (id, kind, name, title, organization_id, website, owner_id, create_digest, created_by,
  updated_by)
VALUES (@id, @kind, @name, sqlc.narg(title), sqlc.narg(organization_id), sqlc.narg(website), sqlc.narg(owner_id),
  @create_digest, sqlc.narg(created_by), sqlc.narg(created_by))
ON CONFLICT (tenant_id, id) DO NOTHING
RETURNING *;

-- name: GetContact :one
-- Trashed ones too: the caller decides what a tombstone answers.
SELECT * FROM contacts.contacts WHERE id = @id;

-- name: LockContact :one
SELECT * FROM contacts.contacts WHERE id = @id FOR UPDATE;

-- name: SaveContact :one
-- Every change to a contact is this one write: its fields as they now stand, its version bumped, and the transaction
-- recorded for the changes feed.
UPDATE contacts.contacts
SET name = @name, title = sqlc.narg(title), organization_id = sqlc.narg(organization_id),
    website = sqlc.narg(website), owner_id = sqlc.narg(owner_id), updated_by = sqlc.narg(updated_by),
    version = version + 1, updated_at = now(), change_xid = pg_current_xact_id()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: TrashContact :one
UPDATE contacts.contacts
SET deleted_at = now(), updated_by = sqlc.narg(updated_by), version = version + 1, updated_at = now(),
    change_xid = pg_current_xact_id()
WHERE id = @id AND deleted_at IS NULL
RETURNING *;

-- name: ListContacts :many
-- By name, then ID: a page starts after the cursor's (lower(name), id), so the index answers each page. q matches a
-- name anywhere in it, or an email address from its start, case aside.
SELECT * FROM contacts.contacts c
WHERE c.deleted_at IS NULL
  AND (sqlc.narg(kind)::text IS NULL OR c.kind = sqlc.narg(kind)::text)
  AND (sqlc.narg(organization_id)::uuid IS NULL OR c.organization_id = sqlc.narg(organization_id)::uuid)
  AND (cardinality(@ids::uuid[]) = 0 OR c.id = ANY(@ids::uuid[]))
  AND (sqlc.narg(q)::text IS NULL
    OR strpos(lower(c.name), lower(sqlc.narg(q)::text)) > 0
    OR EXISTS (SELECT 1 FROM contacts.contact_emails e
               WHERE e.contact_id = c.id AND starts_with(lower(e.address), lower(sqlc.narg(q)::text))))
  AND (sqlc.narg(after_name)::text IS NULL
    OR (lower(c.name), c.id) > (sqlc.narg(after_name)::text, sqlc.narg(after_id)::uuid))
ORDER BY lower(c.name), c.id
LIMIT @row_limit;

-- name: ContactChanges :many
-- The changes feed: every contact written since the cursor, tombstones too, in the order of the transactions that
-- wrote them, and only those older than every transaction still running, so nothing can commit behind the cursor.
SELECT * FROM contacts.contacts c
WHERE c.change_xid < pg_snapshot_xmin(pg_current_snapshot())
  AND (sqlc.narg(after_xid)::xid8 IS NULL OR (c.change_xid, c.id) > (sqlc.narg(after_xid)::xid8, sqlc.narg(after_id)::uuid))
ORDER BY c.change_xid, c.id
LIMIT @row_limit;

-- name: ListEmails :many
SELECT * FROM contacts.contact_emails WHERE contact_id = ANY(@contact_ids::uuid[]) ORDER BY contact_id, position;

-- name: ListPhones :many
SELECT * FROM contacts.contact_phones WHERE contact_id = ANY(@contact_ids::uuid[]) ORDER BY contact_id, position;

-- name: ClearEmails :exec
DELETE FROM contacts.contact_emails WHERE contact_id = @contact_id;

-- name: ClearPhones :exec
DELETE FROM contacts.contact_phones WHERE contact_id = @contact_id;

-- name: AddEmail :exec
INSERT INTO contacts.contact_emails (contact_id, position, address, label)
VALUES (@contact_id, @position, @address, sqlc.narg(label));

-- name: AddPhone :exec
INSERT INTO contacts.contact_phones (contact_id, position, number, label)
VALUES (@contact_id, @position, @number, sqlc.narg(label));

-- name: LookupContacts :many
-- For other services, through the client: the contacts of these IDs, trashed ones too, which they say are gone.
SELECT id, kind, name, deleted_at FROM contacts.contacts WHERE id = ANY(@ids::uuid[]);

-- name: SeedContact :execrows
-- A seeded contact (internal/seed), as written: made when it's missing; with reset, put back over whatever was changed
-- since, out of the trash. Otherwise nothing changes, and no row is affected.
INSERT INTO contacts.contacts AS c (id, kind, name, title, create_digest)
VALUES (@id, @kind, @name, sqlc.narg(title), @create_digest)
ON CONFLICT (tenant_id, id) DO UPDATE
SET kind = EXCLUDED.kind, name = EXCLUDED.name, title = EXCLUDED.title, organization_id = NULL, website = NULL,
    owner_id = NULL, custom_fields = '{}', deleted_at = NULL, updated_by = NULL, version = c.version + 1,
    updated_at = now(), change_xid = pg_current_xact_id()
WHERE @reset::boolean;

-- name: ExportContacts :many
-- A page of the workspace's contacts for its export, organizations first, so an import makes each before the people
-- in it: a page after the cursor's (kind, id).
SELECT * FROM contacts.contacts
WHERE deleted_at IS NULL
  AND (sqlc.narg(after_kind)::text IS NULL OR (kind, id) > (sqlc.narg(after_kind)::text, sqlc.narg(after_id)::uuid))
ORDER BY kind, id
LIMIT @row_limit;
