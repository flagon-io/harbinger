-- Files, their versions and what they're attached to (docs/engineering/records-life.md#files-and-attachments). The
-- bytes are in the private bucket, under a key the service makes (<workspace>/<file>/<version>), never a name a person
-- chose; these tables keep the key, never an address.
--
-- Every row follows offline-ready writes (docs/engineering/architecture.md#offline-ready-writes): a file's ID may be
-- the client's, version bumps with each change to it (its versions' and its attachments' included), a delete is a
-- tombstone (deleted_at), and change_xid, the transaction that last wrote the row, orders the changes feed.

-- +goose Up
CREATE TABLE files.files (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  -- As people see it, renamed freely: never part of a key.
  name text NOT NULL,
  -- The version people see: null until the first is checked and ready.
  current_version_id uuid,
  created_by uuid,
  updated_by uuid,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  -- In the trash: out of every list, its bytes deleted by the sweep 30 days later.
  deleted_at timestamptz,
  -- The create's fingerprint (httpapi.CreateDigest): the same create sent again with its ID is told from another.
  create_digest bytea,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT files_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT files_name_check CHECK (char_length(name) BETWEEN 1 AND 255),
  CONSTRAINT files_version_check CHECK (version >= 1)
);

CREATE INDEX files_tenant_id_change_xid_idx ON files.files (tenant_id, change_xid, id);
CREATE INDEX files_tenant_id_deleted_at_idx ON files.files (tenant_id, deleted_at) WHERE deleted_at IS NOT NULL;

ALTER TABLE files.files ENABLE ROW LEVEL SECURITY;
ALTER TABLE files.files FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON files.files
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TABLE files.versions (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  file_id uuid NOT NULL,
  number integer NOT NULL,
  -- Where its bytes are in the private bucket: <workspace>/<file>/<version>.
  key text NOT NULL,
  size bigint NOT NULL,
  -- As declared; found_type is what its first bytes say it is, once it's checked.
  content_type text NOT NULL,
  found_type text,
  -- The SHA-256 the uploader declared, if any, and the one of what arrived.
  declared_sha256 bytea,
  sha256 bytea,
  -- uploading, checking, ready or rejected; and the scan's pending, clean, infected or skipped.
  state text NOT NULL DEFAULT 'uploading',
  scan text NOT NULL DEFAULT 'pending',
  -- Why it was rejected, for the uploader: never the file's contents.
  rejected_reason text,
  -- When a photo was taken, as the phone said.
  captured_at timestamptz,
  uploaded_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  checked_at timestamptz,
  CONSTRAINT versions_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT versions_tenant_id_file_id_number_key UNIQUE (tenant_id, file_id, number),
  CONSTRAINT versions_file_id_fkey FOREIGN KEY (tenant_id, file_id) REFERENCES files.files (tenant_id, id)
    ON DELETE CASCADE,
  CONSTRAINT versions_number_check CHECK (number >= 1),
  CONSTRAINT versions_size_check CHECK (size >= 0),
  CONSTRAINT versions_key_check CHECK (char_length(key) BETWEEN 1 AND 300),
  CONSTRAINT versions_content_type_check CHECK (char_length(content_type) BETWEEN 3 AND 255),
  CONSTRAINT versions_declared_sha256_check CHECK (octet_length(declared_sha256) = 32),
  CONSTRAINT versions_sha256_check CHECK (octet_length(sha256) = 32),
  CONSTRAINT versions_state_check CHECK (state IN ('uploading', 'checking', 'ready', 'rejected')),
  CONSTRAINT versions_scan_check CHECK (scan IN ('pending', 'clean', 'infected', 'skipped')),
  CONSTRAINT versions_rejected_reason_check CHECK (char_length(rejected_reason) <= 300)
);

-- The sweep's: uploads never completed.
CREATE INDEX versions_tenant_id_state_created_at_idx ON files.versions (tenant_id, state, created_at)
  WHERE state = 'uploading';

ALTER TABLE files.versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE files.versions FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON files.versions
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- What a file is attached to: a record, by its object's key and its ID, bare, as a reference is stored. The record is
-- its owner's; this is a reference, never a foreign key. record_prefix writes the ID back as it came (job_...).
CREATE TABLE files.attachments (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  file_id uuid NOT NULL,
  object_key text NOT NULL,
  record_id uuid NOT NULL,
  record_prefix text NOT NULL,
  -- '' for the record's files; a file field's key for that field.
  field_key text NOT NULL DEFAULT '',
  attached_by uuid,
  attached_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT attachments_pkey PRIMARY KEY (tenant_id, object_key, record_id, field_key, file_id),
  CONSTRAINT attachments_file_id_fkey FOREIGN KEY (tenant_id, file_id) REFERENCES files.files (tenant_id, id)
    ON DELETE CASCADE,
  CONSTRAINT attachments_object_key_check CHECK (object_key ~ '^[a-z][a-z0-9_]{0,39}\.[a-z][a-z0-9_]{0,39}$'),
  CONSTRAINT attachments_record_prefix_check CHECK (record_prefix ~ '^[a-z]([a-z_]{0,61}[a-z])?$'),
  CONSTRAINT attachments_field_key_check CHECK (char_length(field_key) <= 100)
);

CREATE INDEX attachments_tenant_id_file_id_idx ON files.attachments (tenant_id, file_id);

ALTER TABLE files.attachments ENABLE ROW LEVEL SECURITY;
ALTER TABLE files.attachments FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON files.attachments
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Idempotency keys (internal/idempotency): a POST's key, claimed in the transaction of its write, and its answer.
CREATE TABLE files.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON files.idempotency_keys (tenant_id, created_at);

ALTER TABLE files.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE files.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON files.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE files.idempotency_keys;
DROP TABLE files.attachments;
DROP TABLE files.versions;
DROP TABLE files.files;
