-- Installations (docs/engineering/apps.md#installable-apps): an app on a workspace, acting as itself, within the
-- installation scopes of the version an owner or admin accepted; and the requests waiting for one: a member asking
-- for an app to be installed, or a newer version asking for more than its installation accepted.
--
-- Both are a workspace's, isolated by row-level security as every tenant-owned table is. They're also seen by the app
-- they're of, acting as itself (app.app_id, set as a version is published, and later by the app's own credential), so
-- a new version reaches every installation it changes: never another app's, and never written outside its tenant.

-- +goose Up

-- The app a transaction acts as, or NULL: set with set_config('app.app_id', ..., true), never by a caller.
-- +goose StatementBegin
CREATE FUNCTION apps.acting_app() RETURNS uuid
LANGUAGE sql STABLE AS $$ SELECT NULLIF(current_setting('app.app_id', true), '')::uuid $$;
-- +goose StatementEnd

CREATE TABLE apps.installations (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  app_id uuid NOT NULL,
  -- The version accepted, and what it asked of the workspace then: its installation scopes and events.
  app_version_id uuid NOT NULL,
  scopes text[] NOT NULL,
  events text[] NOT NULL DEFAULT '{}',
  status text NOT NULL DEFAULT 'active',
  installed_by uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  suspended_at timestamptz,
  CONSTRAINT installations_pkey PRIMARY KEY (tenant_id, id),
  -- An app is installed on a workspace once.
  CONSTRAINT installations_tenant_id_app_id_key UNIQUE (tenant_id, app_id),
  CONSTRAINT installations_app_id_fkey FOREIGN KEY (app_id) REFERENCES apps.apps (id),
  CONSTRAINT installations_app_version_fkey FOREIGN KEY (app_version_id, app_id)
    REFERENCES apps.app_versions (id, app_id),
  CONSTRAINT installations_status_check CHECK (status IN ('active', 'suspended')
                                               AND (status = 'suspended') = (suspended_at IS NOT NULL))
);

CREATE INDEX installations_app_id_idx ON apps.installations (app_id, tenant_id);

ALTER TABLE apps.installations ENABLE ROW LEVEL SECURITY;
ALTER TABLE apps.installations FORCE ROW LEVEL SECURITY;

-- Seen in its tenant, or by its app acting as itself; written only in its tenant. With neither set, a query errors.
CREATE POLICY tenant_isolation ON apps.installations
  USING (CASE WHEN apps.acting_app() IS NOT NULL THEN app_id = apps.acting_app()
              ELSE tenant_id = current_setting('app.tenant_id')::uuid END)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TABLE apps.installation_requests (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  -- install: a member asks for the app; upgrade: a newer version of an installed one asks for more.
  kind text NOT NULL,
  app_id uuid NOT NULL,
  -- The version to accept: the app's current one when a member asked, the newer one for an upgrade.
  app_version_id uuid NOT NULL,
  installation_id uuid,
  -- The member who asked; NULL for an upgrade, which the app asks.
  requested_by uuid,
  status text NOT NULL DEFAULT 'pending',
  decided_by uuid,
  decided_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT installation_requests_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT installation_requests_app_version_fkey FOREIGN KEY (app_version_id, app_id)
    REFERENCES apps.app_versions (id, app_id),
  CONSTRAINT installation_requests_installation_fkey FOREIGN KEY (tenant_id, installation_id)
    REFERENCES apps.installations (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT installation_requests_kind_check CHECK (kind IN ('install', 'upgrade')
    AND (kind = 'upgrade') = (installation_id IS NOT NULL)
    AND (kind = 'install') = (requested_by IS NOT NULL)),
  CONSTRAINT installation_requests_status_check CHECK (status IN ('pending', 'approved', 'declined')
    AND (status = 'pending') = (decided_at IS NULL))
);

-- One pending request an app, of each kind: a member asking again finds theirs, and a newer version replaces an older
-- one's.
CREATE UNIQUE INDEX installation_requests_install_key ON apps.installation_requests (tenant_id, app_id)
  WHERE status = 'pending' AND kind = 'install';
CREATE UNIQUE INDEX installation_requests_upgrade_key ON apps.installation_requests (tenant_id, installation_id)
  WHERE status = 'pending' AND kind = 'upgrade';
CREATE INDEX installation_requests_tenant_id_id_idx ON apps.installation_requests (tenant_id, id DESC)
  WHERE status = 'pending';

ALTER TABLE apps.installation_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE apps.installation_requests FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON apps.installation_requests
  USING (CASE WHEN apps.acting_app() IS NOT NULL THEN app_id = apps.acting_app()
              ELSE tenant_id = current_setting('app.tenant_id')::uuid END)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Idempotency keys (internal/idempotency) for the service's creating POSTs. A key claimed in a workspace is that
-- workspace's row, under row-level security, as its answer is the workspace's data; one claimed outside any (an app a
-- person registers) has no tenant_id, and is seen only outside any. The key is already a hash of its caller's scope,
-- their workspace included, so the primary key needs no tenant_id.
CREATE TABLE apps.idempotency_keys (
  tenant_id uuid DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  key bytea NOT NULL,
  fingerprint bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz,
  status smallint,
  headers jsonb,
  body bytea,
  CONSTRAINT idempotency_keys_pkey PRIMARY KEY (key),
  CONSTRAINT idempotency_keys_key_check CHECK (octet_length(key) = 32),
  CONSTRAINT idempotency_keys_fingerprint_check CHECK (octet_length(fingerprint) = 32)
);

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON apps.idempotency_keys (tenant_id, created_at);

ALTER TABLE apps.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE apps.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON apps.idempotency_keys
  USING (tenant_id IS NOT DISTINCT FROM NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id IS NOT DISTINCT FROM NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE apps.idempotency_keys;
DROP TABLE apps.installation_requests;
DROP TABLE apps.installations;
DROP FUNCTION apps.acting_app();
