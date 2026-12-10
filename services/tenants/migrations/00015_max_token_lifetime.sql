-- A workspace's maximum token lifetime (docs/engineering/workspaces.md#maximum-token-lifetime): how long a token may
-- be made to work and still reach the workspace, its own access tokens and its members' personal access tokens and
-- apps' grants alike. Whole days, 1 to 366; null for none, as every workspace starts. Only its owners set it.
--
-- Expand only: a new nullable column, which the code before this one never reads.

-- +goose Up
ALTER TABLE tenants.workspaces ADD COLUMN max_token_lifetime interval;
ALTER TABLE tenants.workspaces ADD CONSTRAINT workspaces_max_token_lifetime_check
  CHECK (max_token_lifetime IS NULL OR (
    max_token_lifetime = make_interval(days => extract(day FROM max_token_lifetime)::int)
    AND max_token_lifetime BETWEEN interval '1 day' AND interval '366 days'));

-- +goose Down
ALTER TABLE tenants.workspaces DROP COLUMN max_token_lifetime;
