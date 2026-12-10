-- Apps registered by their team (docs/engineering/apps.md#the-registry): a workspace owns one, never a person, says
-- where it may be installed, and changes it as a draft version, which publishing makes its current one. Its OAuth
-- client is confidential, and proves itself with a client secret (hbk_), two live at a time so one can rotate.
--
-- Expand only: the code before this one never writes a registered app, a deleted one or a secret.

-- +goose Up
ALTER TABLE apps.apps
  -- Where it may be installed: only on the workspace that owns it, or on any workspace.
  ADD COLUMN visibility text NOT NULL DEFAULT 'private',
  -- The person who registered it, as its security log entry names them.
  ADD COLUMN created_by uuid,
  ADD COLUMN deleted_at timestamptz,
  ADD CONSTRAINT apps_visibility_check CHECK (visibility IN ('private', 'public')),
  -- An app its team registers is a workspace's: it outlives whoever made it.
  ADD CONSTRAINT apps_registered_owner_check CHECK (source <> 'registered' OR owner_kind = 'workspace');

-- A deleted app keeps its row, and its slug, for good: its published versions are what grants and installations
-- accepted, and a slug freed would let someone else take the name people trusted.
ALTER TABLE apps.apps DROP CONSTRAINT apps_status_check;
ALTER TABLE apps.apps ADD CONSTRAINT apps_status_check CHECK (status IN ('active', 'suspended', 'deleted')
  AND (status = 'deleted') = (deleted_at IS NOT NULL));

-- An owner's apps, the newest first.
CREATE INDEX apps_owner_idx ON apps.apps (owner_kind, owner_id, id DESC) WHERE status <> 'deleted';

-- At most one draft an app: what its owner is changing, until they publish it.
CREATE UNIQUE INDEX app_versions_draft_key ON apps.app_versions (app_id) WHERE state = 'draft';

-- What an installation's version is held to: one of its app's.
ALTER TABLE apps.app_versions ADD CONSTRAINT app_versions_id_app_id_key UNIQUE (id, app_id);

-- A confidential client's secrets, kept as their SHA-256, with the last four characters as a hint. Never more than
-- two live (checked as one is made, the client's row locked): the one in use, and the one replacing it.
CREATE TABLE apps.client_secrets (
  id uuid NOT NULL DEFAULT uuidv7(),
  client_id uuid NOT NULL,
  secret_hash bytea NOT NULL,
  secret_hint text NOT NULL,
  created_by uuid NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_used_at timestamptz,
  revoked_at timestamptz,
  CONSTRAINT client_secrets_pkey PRIMARY KEY (id),
  CONSTRAINT client_secrets_client_id_fkey FOREIGN KEY (client_id) REFERENCES apps.clients (id),
  CONSTRAINT client_secrets_secret_hash_key UNIQUE (secret_hash),
  CONSTRAINT client_secrets_secret_hash_check CHECK (octet_length(secret_hash) = 32)
);

CREATE INDEX client_secrets_client_id_idx ON apps.client_secrets (client_id, id DESC);

-- +goose Down
DROP TABLE apps.client_secrets;
ALTER TABLE apps.app_versions DROP CONSTRAINT app_versions_id_app_id_key;
DROP INDEX apps.app_versions_draft_key;
DROP INDEX apps.apps_owner_idx;
ALTER TABLE apps.apps DROP CONSTRAINT apps_status_check;
ALTER TABLE apps.apps ADD CONSTRAINT apps_status_check CHECK (status IN ('active', 'suspended'));
ALTER TABLE apps.apps DROP CONSTRAINT apps_registered_owner_check;
ALTER TABLE apps.apps DROP COLUMN deleted_at, DROP COLUMN created_by, DROP COLUMN visibility;
