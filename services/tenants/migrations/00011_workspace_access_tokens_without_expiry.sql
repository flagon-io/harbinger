-- A workspace access token may have no expiration (docs/engineering/workspaces.md#access-tokens): one made that way
-- has no expires_at and works until it's revoked. One with an expiration still ends at most 366 days after it's made.
--
-- Expand only: it relaxes a check, so whatever the code before this one writes is still allowed.

-- +goose Up
ALTER TABLE tenants.workspace_access_tokens ALTER COLUMN expires_at DROP NOT NULL;
ALTER TABLE tenants.workspace_access_tokens DROP CONSTRAINT workspace_access_tokens_expires_at_check;
ALTER TABLE tenants.workspace_access_tokens ADD CONSTRAINT workspace_access_tokens_expires_at_check
  CHECK (expires_at IS NULL OR (expires_at > created_at AND expires_at <= created_at + interval '366 days'));

-- +goose Down
DELETE FROM tenants.workspace_access_tokens WHERE expires_at IS NULL;
ALTER TABLE tenants.workspace_access_tokens DROP CONSTRAINT workspace_access_tokens_expires_at_check;
ALTER TABLE tenants.workspace_access_tokens ADD CONSTRAINT workspace_access_tokens_expires_at_check
  CHECK (expires_at > created_at AND expires_at <= created_at + interval '366 days');
ALTER TABLE tenants.workspace_access_tokens ALTER COLUMN expires_at SET NOT NULL;
