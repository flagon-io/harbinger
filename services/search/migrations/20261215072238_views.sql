-- Saved views (docs/engineering/filters.md#saved-views): how a person comes back to an object's list, its filter, sort,
-- columns, grouping and layout, kept as one definition. A view is a member's own, a team's, or the workspace's. It's
-- offline-ready (docs/engineering/architecture.md#offline-ready-writes): a client-made ID, a version, soft deletes and
-- a changes feed.

-- +goose Up

CREATE TABLE search.views (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL,
  object text NOT NULL,
  -- Whose it is: a member's (owner_id the member), a team's (owner_id the team), or the workspace's (no owner_id).
  owner_kind text NOT NULL,
  owner_id uuid,
  name text NOT NULL,
  definition jsonb NOT NULL,
  -- The member who made it: who may change a shared view without views:share.
  created_by uuid,
  version bigint NOT NULL DEFAULT 1,
  create_digest bytea,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  changed_xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT views_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT views_owner_kind_check CHECK (owner_kind IN ('member', 'team', 'workspace')),
  CONSTRAINT views_owner_id_check CHECK ((owner_kind = 'workspace') = (owner_id IS NULL)),
  CONSTRAINT views_object_check CHECK (char_length(object) BETWEEN 1 AND 200),
  CONSTRAINT views_name_check CHECK (char_length(name) BETWEEN 1 AND 100),
  CONSTRAINT views_definition_check CHECK (jsonb_typeof(definition) = 'object')
);

-- An object's views, oldest first, as the list reads them; and the changes feed.
CREATE INDEX views_tenant_id_object_idx ON search.views (tenant_id, object, created_at, id) WHERE deleted_at IS NULL;
CREATE INDEX views_tenant_id_changed_idx ON search.views (tenant_id, changed_xact, id);

-- +goose StatementBegin
CREATE FUNCTION search.touch() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.changed_xact := pg_current_xact_id();
  NEW.updated_at := now();
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER views_touch BEFORE UPDATE ON search.views
  FOR EACH ROW EXECUTE FUNCTION search.touch();

-- Idempotency keys (internal/idempotency), the tenant's as every answer is.
CREATE TABLE search.idempotency_keys (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  key bytea NOT NULL,
  fingerprint bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz,
  status smallint,
  headers jsonb,
  body bytea,
  CONSTRAINT idempotency_keys_pkey PRIMARY KEY (tenant_id, key),
  CONSTRAINT idempotency_keys_key_check CHECK (octet_length(key) = 32),
  CONSTRAINT idempotency_keys_fingerprint_check CHECK (octet_length(fingerprint) = 32)
);

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON search.idempotency_keys (tenant_id, created_at);

ALTER TABLE search.views ENABLE ROW LEVEL SECURITY;
ALTER TABLE search.views FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON search.views
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Whose views a transaction reaches, beside its tenant's: the workspace's, its member's own, and their teams' (theirs
-- and those below them), by the settings database.InTenant sets from the request's access, read through the record
-- level's functions (internal/recordaccess), so a transaction begun without them is refused rather than shown every
-- view. A personal view is its maker's alone, whatever anyone's role; and a view is made or moved only to an owner the
-- transaction reaches, so nobody makes one for a team they aren't in.
CREATE POLICY views_owner ON search.views AS RESTRICTIVE
  USING ((SELECT search.record_reach()) IS NOT NULL AND (owner_kind = 'workspace'
    OR (owner_kind = 'member' AND owner_id = (SELECT search.current_member_id()))
    OR (owner_kind = 'team' AND owner_id = ANY ((SELECT search.current_team_ids())::uuid[]))))
  WITH CHECK ((SELECT search.record_reach()) IS NOT NULL AND (owner_kind = 'workspace'
    OR (owner_kind = 'member' AND owner_id = (SELECT search.current_member_id()))
    OR (owner_kind = 'team' AND owner_id = ANY ((SELECT search.current_team_ids())::uuid[]))));

ALTER TABLE search.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE search.idempotency_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON search.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE search.idempotency_keys;
DROP TABLE search.views;
DROP FUNCTION search.touch();
