-- Who acted, when it's no person: a workspace's own access token (tenants.workspace_access_tokens), acting as the
-- workspace itself. An entry names it by ID, as it names a person or an app, never by its name or the token; whoever
-- reads the log asks tenants for its name.
--
-- Expand only: a nullable column the code before this one never writes or reads.

-- +goose Up
ALTER TABLE securitylog.user_events ADD COLUMN actor_workspace_access_token_id uuid;
ALTER TABLE securitylog.workspace_events ADD COLUMN actor_workspace_access_token_id uuid;

-- +goose Down
ALTER TABLE securitylog.workspace_events DROP COLUMN actor_workspace_access_token_id;
ALTER TABLE securitylog.user_events DROP COLUMN actor_workspace_access_token_id;
