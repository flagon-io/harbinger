-- Complimentary grants (docs/engineering/operators.md#complimentary-capacity): capacity an install's operators give a
-- workspace without payment, each with a reason, who granted it (null for the command line), when it starts and when it
-- lapses (null: never), and when it ended, by an operator or by lapsing. A workspace has at most one standing grant:
-- making one ends the one before. The record of every grant is kept; nothing is deleted but with the workspace.
--
-- The workspace keeps its standing grant's kind (complimentary, as before) and now its end (complimentary_ends_at), so
-- what it's entitled to is read with the workspace, and a grant lapses at its end by the clock, whether or not the
-- lapse job has run yet. The job then ends the grant and moves the plan.
--
-- The backfill reads as the owner, past row-level security for those statements alone: the policies are forced again
-- before the transaction ends. Each workspace with a grant gets its row, with no end.
--
-- Expand only: a new table, and a nullable column the code before this one never reads; it reads complimentary as
-- before, which this keeps.

-- +goose Up
CREATE TABLE tenants.complimentary_grants (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  kind text NOT NULL,
  -- The operator's words for why: shown to operators, never to the workspace.
  reason text NOT NULL,
  -- The operator who granted it, or null when the command line did.
  granted_by uuid,
  starts_at timestamptz NOT NULL DEFAULT now(),
  -- When it lapses on its own; null for never.
  ends_at timestamptz,
  -- When it stopped standing: ended by an operator, replaced, or lapsed. Null while it stands.
  ended_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT complimentary_grants_pkey PRIMARY KEY (id),
  CONSTRAINT complimentary_grants_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id)
    ON DELETE CASCADE,
  CONSTRAINT complimentary_grants_kind_check CHECK (kind IN ('pay_as_you_go', 'unlimited')),
  CONSTRAINT complimentary_grants_reason_check CHECK (char_length(btrim(reason)) BETWEEN 1 AND 500),
  CONSTRAINT complimentary_grants_ends_at_check CHECK (ends_at IS NULL OR ends_at > starts_at)
);

-- A workspace's grants, newest first; at most one not ended.
CREATE INDEX complimentary_grants_tenant_id_id_idx ON tenants.complimentary_grants (tenant_id, id);
CREATE UNIQUE INDEX complimentary_grants_tenant_id_open_key ON tenants.complimentary_grants (tenant_id)
  WHERE ended_at IS NULL;

ALTER TABLE tenants.complimentary_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.complimentary_grants FORCE ROW LEVEL SECURITY;

-- Seen and written only from its workspace.
CREATE POLICY tenant_isolation ON tenants.complimentary_grants
  USING (tenant_id = tenants.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER TABLE tenants.workspaces ADD COLUMN complimentary_ends_at timestamptz;

ALTER TABLE tenants.workspaces NO FORCE ROW LEVEL SECURITY;
ALTER TABLE tenants.complimentary_grants NO FORCE ROW LEVEL SECURITY;
INSERT INTO tenants.complimentary_grants (tenant_id, kind, reason)
SELECT id, complimentary, 'Granted before grants kept a reason' FROM tenants.workspaces WHERE complimentary IS NOT NULL;
ALTER TABLE tenants.complimentary_grants FORCE ROW LEVEL SECURITY;
ALTER TABLE tenants.workspaces FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE tenants.workspaces DROP COLUMN complimentary_ends_at;
DROP TABLE tenants.complimentary_grants;
