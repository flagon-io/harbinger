-- +goose Up

-- Each service's purge of a deleted workspace (internal/purge): a row for every service that holds workspaces' data,
-- made with the deletion, confirmed by the service once it's emptied the workspace out of its schema. The workspace is
-- gone, so it belongs to none: the platform's record that it's gone everywhere.
CREATE TABLE tenants.workspace_purges (
  workspace_id uuid NOT NULL,
  service      text NOT NULL,
  deleted_at   timestamptz NOT NULL DEFAULT now(),
  purged_at    timestamptz,
  CONSTRAINT workspace_purges_pkey PRIMARY KEY (workspace_id, service)
);

-- The deletions some service hasn't confirmed, oldest first.
CREATE INDEX workspace_purges_deleted_at_idx ON tenants.workspace_purges (deleted_at) WHERE purged_at IS NULL;

-- +goose Down
DROP TABLE tenants.workspace_purges;
