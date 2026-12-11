-- Who acted, when a workflow did (services/workflows): the workflow, its run, and the member who owns it, whose role
-- bounded what it could do. The owner didn't act, so they aren't actor_user_id: an entry names the workflow as who
-- did it, and its owner beside it.
--
-- Expand only: nullable columns the code before this one never writes or reads.

-- +goose Up
ALTER TABLE securitylog.user_events ADD COLUMN actor_workflow_id uuid;
ALTER TABLE securitylog.user_events ADD COLUMN actor_workflow_run_id uuid;
ALTER TABLE securitylog.user_events ADD COLUMN actor_workflow_owner_id uuid;
ALTER TABLE securitylog.workspace_events ADD COLUMN actor_workflow_id uuid;
ALTER TABLE securitylog.workspace_events ADD COLUMN actor_workflow_run_id uuid;
ALTER TABLE securitylog.workspace_events ADD COLUMN actor_workflow_owner_id uuid;
