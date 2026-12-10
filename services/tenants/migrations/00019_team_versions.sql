-- Teams are offline-ready (docs/engineering/architecture.md#offline-ready-writes). A team's version: 1 as it's made,
-- and one more with each change to it, so a client that worked offline knows whether the team it changed is still the
-- one it read, and an export says which of a team's versions it holds. Existing teams start at 1. Its create digest:
-- the create's fingerprint, so a create retried with its client-made ID is told apart from another naming the same ID;
-- none for a team made before.

-- +goose Up
ALTER TABLE tenants.teams ADD COLUMN version integer NOT NULL DEFAULT 1,
  ADD COLUMN create_digest bytea,
  ADD CONSTRAINT teams_version_check CHECK (version >= 1);

-- +goose Down
ALTER TABLE tenants.teams DROP COLUMN create_digest, DROP COLUMN version;
