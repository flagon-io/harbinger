-- Legal holds (docs/engineering/compliance.md#retention-and-legal-hold): a workspace's owners keep what a hold covers
-- past its retention, every kind it names or, naming none, everything the workspace keeps, until they release it. A
-- hold is never deleted, so the workspace keeps its record of what was held, by whom, why and until when; it goes only
-- with the workspace, which can't be deleted while a hold is in force: a trigger refuses it, whoever asks.
--
-- And each workspace's retention job (tenants.retention, in the service's queue): made with the workspace, by a
-- trigger, so every way a workspace is made has one; and for every workspace already made, here. Its first turn is a
-- random time in the next day, and the runner spreads its turns after that (jobs.Next).
--
-- Expand only: a new table, and triggers the code before this one never sees.

-- +goose Up
CREATE TABLE tenants.legal_holds (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  -- What it's for, as the workspace's owners name it: a matter, a request.
  name text NOT NULL,
  -- Why it's placed, in the owner's words.
  reason text NOT NULL,
  -- The kinds of kept data it holds (internal/retention); none is everything.
  kinds text[] NOT NULL DEFAULT '{}',
  placed_by uuid NOT NULL,
  placed_at timestamptz NOT NULL DEFAULT now(),
  released_by uuid,
  released_at timestamptz,
  CONSTRAINT legal_holds_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT legal_holds_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id) ON DELETE CASCADE,
  CONSTRAINT legal_holds_name_check CHECK (name = btrim(name) AND char_length(name) BETWEEN 1 AND 100),
  CONSTRAINT legal_holds_reason_check CHECK (reason = btrim(reason) AND char_length(reason) BETWEEN 1 AND 1000),
  CONSTRAINT legal_holds_kinds_check CHECK (cardinality(kinds) <= 20
    AND array_to_string(kinds, ',') ~ '^([a-z][a-z_]*[a-z](,[a-z][a-z_]*[a-z])*)?$'),
  CONSTRAINT legal_holds_released_check CHECK ((released_at IS NULL) = (released_by IS NULL)
    AND (released_at IS NULL OR released_at >= placed_at))
);

-- A workspace's holds in force: what retention asks for, before every batch it removes.
CREATE INDEX legal_holds_in_force_idx ON tenants.legal_holds (tenant_id, id) WHERE released_at IS NULL;

ALTER TABLE tenants.legal_holds ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.legal_holds FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON tenants.legal_holds
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A workspace with a hold in force isn't deleted: its owner, an account's deletion or anything else that asks gets
-- this error, by its constraint's name, and the workspace stays.
-- +goose StatementBegin
CREATE FUNCTION tenants.refuse_held_deletion() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM tenants.legal_holds h WHERE h.tenant_id = OLD.id AND h.released_at IS NULL) THEN
    RAISE EXCEPTION 'workspace % has a legal hold in force', OLD.id
      USING ERRCODE = 'restrict_violation', CONSTRAINT = 'workspaces_legal_hold';
  END IF;
  RETURN OLD;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER workspaces_legal_hold BEFORE DELETE ON tenants.workspaces
  FOR EACH ROW EXECUTE FUNCTION tenants.refuse_held_deletion();

-- +goose StatementBegin
CREATE FUNCTION tenants.schedule_retention() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO tenants.jobs (kind, key, payload, every, run_at)
  VALUES ('tenants.retention', NEW.id::text, jsonb_build_object('workspace_id', NEW.id), interval '1 day',
          now() + random() * interval '1 day')
  ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER workspaces_retention AFTER INSERT ON tenants.workspaces
  FOR EACH ROW EXECUTE FUNCTION tenants.schedule_retention();

-- Every workspace already made, read as the owner past row-level security for this statement alone: the policy is
-- forced again before the transaction ends.
ALTER TABLE tenants.workspaces NO FORCE ROW LEVEL SECURITY;
INSERT INTO tenants.jobs (kind, key, payload, every, run_at)
SELECT 'tenants.retention', w.id::text, jsonb_build_object('workspace_id', w.id), interval '1 day',
       now() + random() * interval '1 day'
FROM tenants.workspaces w
ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
ALTER TABLE tenants.workspaces FORCE ROW LEVEL SECURITY;

-- +goose Down
DELETE FROM tenants.jobs WHERE kind = 'tenants.retention';
DROP TRIGGER workspaces_retention ON tenants.workspaces;
DROP FUNCTION tenants.schedule_retention();
DROP TRIGGER workspaces_legal_hold ON tenants.workspaces;
DROP FUNCTION tenants.refuse_held_deletion();
DROP TABLE tenants.legal_holds;
