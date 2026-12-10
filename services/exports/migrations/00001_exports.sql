-- A workspace's exports: each time an owner asks for everything the workspace holds, the archive the job builds
-- (build.go), where it stands, and where its archive is kept in the bucket until it expires.
--
--   queued    asked for, its job waiting
--   building  its job reading every part, kinds_done of kinds_total so far, rows_written rows
--   ready     its archive in the bucket at object_key, size_bytes long, downloadable until expires_at
--   failed    its job gave up: error says why, in words an owner reads
--   expired   past expires_at: its archive deleted, the row kept as the record that it was made
--
-- One is queued or building at a time per workspace (exports_building_key). Every row is the tenant's, isolated as
-- every tenant-owned table's is.

-- +goose Up
CREATE TABLE exports.exports (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  requested_by uuid NOT NULL,
  state text NOT NULL DEFAULT 'queued',
  kinds_done integer NOT NULL DEFAULT 0,
  kinds_total integer NOT NULL DEFAULT 0,
  rows_written bigint NOT NULL DEFAULT 0,
  object_key text,
  size_bytes bigint,
  error text,
  created_at timestamptz NOT NULL DEFAULT now(),
  started_at timestamptz,
  completed_at timestamptz,
  expires_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT exports_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT exports_state_check CHECK (state IN ('queued', 'building', 'ready', 'failed', 'expired')),
  CONSTRAINT exports_ready_check CHECK ((state = 'ready') = (object_key IS NOT NULL)
                                       AND (state = 'ready') = (size_bytes IS NOT NULL)),
  CONSTRAINT exports_expires_check CHECK ((state IN ('ready', 'expired')) = (expires_at IS NOT NULL)),
  CONSTRAINT exports_error_check CHECK ((state = 'failed') = (error IS NOT NULL) AND char_length(error) <= 500),
  CONSTRAINT exports_progress_check CHECK (kinds_done BETWEEN 0 AND kinds_total AND rows_written >= 0)
);

-- One export being made at a time in a workspace.
CREATE UNIQUE INDEX exports_building_key ON exports.exports (tenant_id) WHERE state IN ('queued', 'building');

ALTER TABLE exports.exports ENABLE ROW LEVEL SECURITY;
ALTER TABLE exports.exports FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON exports.exports
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Idempotency keys (internal/idempotency), the tenant's, as services/example's are.
CREATE TABLE exports.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON exports.idempotency_keys (tenant_id, created_at);

ALTER TABLE exports.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE exports.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON exports.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE exports.idempotency_keys;
DROP TABLE exports.exports;
