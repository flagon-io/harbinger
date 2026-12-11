-- +goose Up

-- Tasks (docs/engineering/records-life.md#tasks): work for a member, due on a day or by a time, on a record of any
-- object or on none. Its status is one of the task pipeline's stages: to do and doing are open, done and won't do
-- closed, which sets completed_at. A record is named by reference, its object's key and its ID, as a record's life
-- names one: it's its owner's row, perhaps in another database, so no foreign key reaches it, and the owner's
-- readable check, asked as the task is made, keeps it true.
--
-- due_key is when it's due, for ordering: due_at, or the end of due_on (in UTC, until the workspace's own time zone is
-- read here), or the last day there is (9999-12-31) for a task with no due, so undated tasks come last.
--
-- Offline-ready writes' columns: a client's ID, a version bumped by each write, the transaction that last wrote it for
-- the changes feed, and a tombstone once deleted.
CREATE TABLE tasks.tasks (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL,
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'todo',
  object_key text,
  record_id uuid,
  -- Its assignee, a member: the record level's owner.
  owner_id uuid,
  due_on date,
  due_at timestamptz,
  due_key timestamptz NOT NULL DEFAULT '9999-12-31 00:00:00+00',
  completed_at timestamptz,
  completed_by uuid,
  created_by uuid,
  updated_by uuid,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  CONSTRAINT tasks_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT tasks_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
  CONSTRAINT tasks_description_check CHECK (char_length(description) <= 10000),
  CONSTRAINT tasks_status_check CHECK (status IN ('todo', 'doing', 'done', 'wont_do')),
  CONSTRAINT tasks_completed_check CHECK ((completed_at IS NULL) = (status IN ('todo', 'doing'))),
  CONSTRAINT tasks_due_check CHECK (due_on IS NULL OR due_at IS NULL),
  CONSTRAINT tasks_record_check CHECK ((object_key IS NULL) = (record_id IS NULL)),
  CONSTRAINT tasks_version_check CHECK (version >= 1)
);

-- A member's tasks, soonest due first.
CREATE INDEX tasks_tenant_id_owner_id_idx ON tasks.tasks (tenant_id, owner_id, due_key, id) WHERE deleted_at IS NULL;
-- A record's tasks.
CREATE INDEX tasks_tenant_id_record_idx ON tasks.tasks (tenant_id, object_key, record_id, due_key, id)
  WHERE deleted_at IS NULL;
-- Every task, soonest due first.
CREATE INDEX tasks_tenant_id_due_key_idx ON tasks.tasks (tenant_id, due_key, id) WHERE deleted_at IS NULL;
-- The changes feed, in the order of the transactions that wrote the rows.
CREATE INDEX tasks_tenant_id_change_xid_idx ON tasks.tasks (tenant_id, change_xid, id);

ALTER TABLE tasks.tasks ENABLE ROW LEVEL SECURITY;
ALTER TABLE tasks.tasks FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tasks.tasks
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Idempotency keys (internal/idempotency): a write's key, claimed in the transaction of its write, and once it has
-- answered, its answer, for a retry with the same key to get again rather than run twice. Kept for 24 hours. Neither
-- the key nor a body is kept: hashes of them.
CREATE TABLE tasks.idempotency_keys (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  key bytea NOT NULL,
  fingerprint bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz,
  status smallint,
  headers jsonb,
  body bytea,
  CONSTRAINT idempotency_keys_pkey PRIMARY KEY (tenant_id, key),
  CONSTRAINT idempotency_keys_key_check CHECK (octet_length(key) = 32),
  CONSTRAINT idempotency_keys_fingerprint_check CHECK (octet_length(fingerprint) = 32)
);

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON tasks.idempotency_keys (tenant_id, created_at);

ALTER TABLE tasks.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE tasks.idempotency_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tasks.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
