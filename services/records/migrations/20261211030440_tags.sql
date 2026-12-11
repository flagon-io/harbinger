-- +goose Up

-- A workspace's tags (docs/engineering/records-life.md#tags-owners-and-statuses): a name unique in the workspace,
-- case aside, among those not deleted; a color from the design system's palette; a description; archived or not.
-- Archiving hides a tag from pickers and keeps it on records. Offline-ready writes' columns: a version bumped by each
-- write, the transaction that last wrote it for the changes feed, and a tombstone once deleted.
--
-- Expand only: new tables, which no code before this one reads.
CREATE TABLE records.tags (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL,
  name text NOT NULL,
  color text NOT NULL DEFAULT 'gray',
  description text NOT NULL DEFAULT '',
  archived boolean NOT NULL DEFAULT false,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  created_by uuid,
  updated_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  CONSTRAINT tags_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT tags_name_check CHECK (char_length(name) BETWEEN 1 AND 60 AND name = btrim(name)),
  CONSTRAINT tags_color_check CHECK (color IN ('gray', 'red', 'orange', 'amber', 'yellow', 'green', 'teal', 'blue',
    'indigo', 'violet', 'pink')),
  CONSTRAINT tags_description_check CHECK (char_length(description) <= 500),
  CONSTRAINT tags_version_check CHECK (version >= 1)
);

-- A name is the workspace's once, case aside: a deleted tag gives its name back.
CREATE UNIQUE INDEX tags_tenant_id_name_key ON records.tags (tenant_id, lower(name)) WHERE deleted_at IS NULL;
-- The changes feed, in the order of the transactions that wrote the rows.
CREATE INDEX tags_tenant_id_change_xid_idx ON records.tags (tenant_id, change_xid, id);

ALTER TABLE records.tags ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.tags FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON records.tags
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Which tags are on which records, of any object, by reference: the object's key and the record's ID, as a record's
-- life names a record. The record is its owner's row, perhaps in another database, so no foreign key reaches it: the
-- owner's readable check, asked as a tag is applied, keeps the reference true. A row is a set's member, added and
-- removed, never changed.
CREATE TABLE records.record_tags (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  object_key text NOT NULL,
  record_id uuid NOT NULL,
  tag_id uuid NOT NULL,
  applied_by uuid,
  applied_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT record_tags_pkey PRIMARY KEY (tenant_id, object_key, record_id, tag_id),
  CONSTRAINT record_tags_tag_fkey FOREIGN KEY (tenant_id, tag_id) REFERENCES records.tags (tenant_id, id)
);

-- The records a tag is on, by object: a list filtered by a tag.
CREATE INDEX record_tags_tenant_id_tag_id_idx ON records.record_tags (tenant_id, tag_id, object_key, record_id);

ALTER TABLE records.record_tags ENABLE ROW LEVEL SECURITY;
ALTER TABLE records.record_tags FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON records.record_tags
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
