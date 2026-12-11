-- +goose Up

-- Comments on records (docs/engineering/records-life.md#comments-mentions-and-notes): a message in a thread on a record
-- of any object, or a reply to one (threads are one level deep: thread_id is the thread's first comment). A record is
-- named by reference, its object's key and its ID: it's its owner's row, perhaps in another database, so no foreign key
-- reaches it, and the owner's readable check, asked before anything is written or read, keeps it true.
--
-- A comment is append-only, as what records that something happened is
-- (docs/engineering/architecture.md#offline-ready-writes): an edit is a new revision, kept in comment_revisions, and
-- the comment shows its latest; a deletion leaves it in its thread as deleted, its body and revisions cleared. body is
-- the latest revision's, CommonMark, with mentions as links to mention:user_… or mention:team_….
CREATE TABLE activity.comments (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL,
  object_key text NOT NULL,
  record_id uuid NOT NULL,
  thread_id uuid,
  -- A person, or null for a workspace's own token.
  author_id uuid,
  body text NOT NULL,
  revision integer NOT NULL DEFAULT 1,
  edited_at timestamptz,
  deleted_at timestamptz,
  deleted_by uuid,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT comments_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT comments_thread_fkey FOREIGN KEY (tenant_id, thread_id) REFERENCES activity.comments (tenant_id, id),
  CONSTRAINT comments_body_check CHECK (char_length(body) <= 20000 AND (deleted_at IS NOT NULL OR body <> '')),
  CONSTRAINT comments_revision_check CHECK (revision >= 1),
  CONSTRAINT comments_version_check CHECK (version >= 1)
);

-- A record's comments, oldest first, and its timeline, newest first.
CREATE INDEX comments_tenant_id_record_idx ON activity.comments (tenant_id, object_key, record_id, created_at, id);
-- The changes feed, in the order of the transactions that wrote the rows.
CREATE INDEX comments_tenant_id_change_xid_idx ON activity.comments (tenant_id, change_xid, id);

CREATE TABLE activity.comment_revisions (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  comment_id uuid NOT NULL,
  revision integer NOT NULL,
  body text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT comment_revisions_pkey PRIMARY KEY (tenant_id, comment_id, revision),
  CONSTRAINT comment_revisions_comment_fkey FOREIGN KEY (tenant_id, comment_id)
    REFERENCES activity.comments (tenant_id, id)
);

-- Who each comment mentions, read out of its body on every revision: a member (user) or a team.
CREATE TABLE activity.mentions (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  comment_id uuid NOT NULL,
  kind text NOT NULL,
  mentioned uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT mentions_pkey PRIMARY KEY (tenant_id, comment_id, kind, mentioned),
  CONSTRAINT mentions_comment_fkey FOREIGN KEY (tenant_id, comment_id) REFERENCES activity.comments (tenant_id, id),
  CONSTRAINT mentions_kind_check CHECK (kind IN ('user', 'team'))
);

-- Where someone was mentioned, newest first.
CREATE INDEX mentions_tenant_id_mentioned_idx ON activity.mentions (tenant_id, kind, mentioned, created_at DESC,
  comment_id);

-- Entries on a record's timeline: something that happened to it or around it, from another service's event (a task
-- made or completed on it), each once, by the event's ID.
CREATE TABLE activity.entries (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL,
  event_id uuid NOT NULL,
  type text NOT NULL,
  actor_id uuid,
  object_key text NOT NULL,
  record_id uuid NOT NULL,
  data jsonb NOT NULL DEFAULT '{}',
  occurred_at timestamptz NOT NULL,
  CONSTRAINT entries_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT entries_data_check CHECK (jsonb_typeof(data) = 'object' AND octet_length(data::text) <= 16384)
);

-- An event applied twice adds nothing.
CREATE UNIQUE INDEX entries_tenant_id_event_id_key ON activity.entries (tenant_id, event_id);
-- A record's timeline, newest first.
CREATE INDEX entries_tenant_id_record_idx ON activity.entries (tenant_id, object_key, record_id, occurred_at, id);

ALTER TABLE activity.comments ENABLE ROW LEVEL SECURITY;
ALTER TABLE activity.comments FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON activity.comments
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE activity.comment_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE activity.comment_revisions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON activity.comment_revisions
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE activity.mentions ENABLE ROW LEVEL SECURITY;
ALTER TABLE activity.mentions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON activity.mentions
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE activity.entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE activity.entries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON activity.entries
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Idempotency keys (internal/idempotency): a write's key, claimed in the transaction of its write, and once it has
-- answered, its answer, for a retry with the same key to get again rather than run twice. Kept for 24 hours. Neither
-- the key nor a body is kept: hashes of them.
CREATE TABLE activity.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON activity.idempotency_keys (tenant_id, created_at);

ALTER TABLE activity.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE activity.idempotency_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON activity.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
