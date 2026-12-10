-- How many workspaces the install has, for single-workspace mode (WORKSPACE_MODE=single,
-- docs/engineering/workspaces.md#single-workspace-mode): there, making a workspace is refused once there's one. No
-- transaction sees every workspace (each is seen from itself, or by its members), so the install keeps its own count:
-- a row for every workspace made (+1) and every one deleted (-1), whose sum is how many there are. Install-wide, as
-- held_slugs is: a number, and when, never whose. Rows are only ever added, so making workspaces at once never waits on
-- a count; single-workspace mode takes a lock of its own before reading it.
--
-- Kept by triggers whatever the mode, so an install that turns single-workspace mode on later counts the workspaces it
-- already has, which the migration counts first. It counts as the owner, past row-level security for that statement
-- alone: the policy is forced again before the transaction ends.
--
-- Expand only: a new table, filled by triggers the code before this one never sees.

-- +goose Up
CREATE TABLE tenants.workspace_tally (
  id uuid NOT NULL DEFAULT uuidv7(),
  delta integer NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT workspace_tally_pkey PRIMARY KEY (id),
  CONSTRAINT workspace_tally_delta_check CHECK (delta <> 0)
);

-- +goose StatementBegin
CREATE FUNCTION tenants.tally_workspace() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO tenants.workspace_tally (delta) VALUES (CASE TG_OP WHEN 'INSERT' THEN 1 ELSE -1 END);
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER workspaces_tally AFTER INSERT OR DELETE ON tenants.workspaces
  FOR EACH ROW EXECUTE FUNCTION tenants.tally_workspace();

ALTER TABLE tenants.workspaces NO FORCE ROW LEVEL SECURITY;
INSERT INTO tenants.workspace_tally (delta) SELECT count(*) FROM tenants.workspaces HAVING count(*) > 0;
ALTER TABLE tenants.workspaces FORCE ROW LEVEL SECURITY;

-- +goose Down
DROP TRIGGER workspaces_tally ON tenants.workspaces;
DROP FUNCTION tenants.tally_workspace();
DROP TABLE tenants.workspace_tally;
