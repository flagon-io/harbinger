-- Why a workflow is paused when it wasn't a person's choice: owner_left, its owner no longer a member, so it starts
-- nothing until an owner or admin turns it back on and owns it. Null when a person paused it, or it's active.

-- +goose Up
ALTER TABLE workflows.workflows ADD COLUMN paused_reason text,
  ADD CONSTRAINT workflows_paused_reason_check CHECK (paused_reason IN ('owner_left'));

-- +goose Down
ALTER TABLE workflows.workflows DROP COLUMN paused_reason;
