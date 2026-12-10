-- The workspace directory (docs/engineering/operators.md#the-api): what finds a workspace for the operators' search,
-- and nothing more: its ID, slug and name, when it was made, and its verified domains. Global, as claimed_domains is,
-- since a workspace is seen only from itself or by its members, and the search reads across them: no other row of a
-- workspace's is read that way. Its rows follow workspaces' and domains' alone, by the triggers below, in the
-- transaction that makes, renames, re-addresses or deletes a workspace, or verifies or removes a domain, so no path can
-- change one and leave the directory behind.
--
-- The backfill reads as the owner, past row-level security for those statements alone: the policies are forced again
-- before the transaction ends.
--
-- Expand only: a new table, filled by triggers the code before this one never sees.

-- +goose Up
CREATE TABLE tenants.workspace_directory (
  id uuid NOT NULL,
  slug text NOT NULL,
  name text NOT NULL,
  created_at timestamptz NOT NULL,
  -- Its verified domains, by name.
  domains text[] NOT NULL DEFAULT '{}',
  CONSTRAINT workspace_directory_pkey PRIMARY KEY (id)
);

CREATE INDEX workspace_directory_slug_idx ON tenants.workspace_directory (slug);
CREATE INDEX workspace_directory_name_idx ON tenants.workspace_directory (lower(name) text_pattern_ops);
CREATE INDEX workspace_directory_domains_idx ON tenants.workspace_directory USING gin (domains);

-- +goose StatementBegin
CREATE FUNCTION tenants.list_workspace() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    DELETE FROM tenants.workspace_directory WHERE id = OLD.id;
  ELSE
    INSERT INTO tenants.workspace_directory (id, slug, name, created_at)
    VALUES (NEW.id, NEW.slug, NEW.name, NEW.created_at)
    ON CONFLICT (id) DO UPDATE SET slug = excluded.slug, name = excluded.name;
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER workspaces_directory AFTER INSERT OR UPDATE OF slug, name OR DELETE ON tenants.workspaces
  FOR EACH ROW EXECUTE FUNCTION tenants.list_workspace();

-- A workspace's verified domains, read again whenever one changes: from the workspace's own transaction, which sees
-- its domains.
-- +goose StatementBegin
CREATE FUNCTION tenants.list_workspace_domains() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  workspace uuid := CASE TG_OP WHEN 'DELETE' THEN OLD.tenant_id ELSE NEW.tenant_id END;
BEGIN
  UPDATE tenants.workspace_directory
  SET domains = coalesce((SELECT array_agg(d.domain ORDER BY d.domain) FROM tenants.domains d
                          WHERE d.tenant_id = workspace AND d.verified_at IS NOT NULL), '{}')
  WHERE id = workspace;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER domains_directory AFTER INSERT OR UPDATE OF domain, verified_at OR DELETE ON tenants.domains
  FOR EACH ROW EXECUTE FUNCTION tenants.list_workspace_domains();

ALTER TABLE tenants.workspaces NO FORCE ROW LEVEL SECURITY;
ALTER TABLE tenants.domains NO FORCE ROW LEVEL SECURITY;
INSERT INTO tenants.workspace_directory (id, slug, name, created_at, domains)
SELECT w.id, w.slug, w.name, w.created_at,
       coalesce((SELECT array_agg(d.domain ORDER BY d.domain) FROM tenants.domains d
                 WHERE d.tenant_id = w.id AND d.verified_at IS NOT NULL), '{}')
FROM tenants.workspaces w;
ALTER TABLE tenants.domains FORCE ROW LEVEL SECURITY;
ALTER TABLE tenants.workspaces FORCE ROW LEVEL SECURITY;

-- +goose Down
DROP TRIGGER domains_directory ON tenants.domains;
DROP FUNCTION tenants.list_workspace_domains();
DROP TRIGGER workspaces_directory ON tenants.workspaces;
DROP FUNCTION tenants.list_workspace();
DROP TABLE tenants.workspace_directory;
