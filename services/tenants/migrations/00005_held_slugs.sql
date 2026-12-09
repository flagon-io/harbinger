-- +goose Up
-- The slugs held while they redirect: no other workspace may take one until held_until, so none receives the traffic
-- meant for the workspace that had it. Global, as a slug is: only the slug and when it's free, never whose it was, so
-- it holds nothing of any tenant's (who had it is slug_redirects', under row-level security).
CREATE TABLE tenants.held_slugs (
  slug text NOT NULL,
  held_until timestamptz NOT NULL,
  CONSTRAINT held_slugs_pkey PRIMARY KEY (slug)
);

CREATE INDEX held_slugs_held_until_idx ON tenants.held_slugs (held_until);

-- A workspace can't take a held slug, whatever path makes or renames it: refused as a taken slug is.
-- +goose StatementBegin
CREATE FUNCTION tenants.check_slug_held() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM tenants.held_slugs h WHERE h.slug = NEW.slug AND h.held_until > now()) THEN
    RAISE EXCEPTION 'the slug % is held', NEW.slug
      USING ERRCODE = 'unique_violation', CONSTRAINT = 'workspaces_slug_key';
  END IF;
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER workspaces_slug_held_insert BEFORE INSERT ON tenants.workspaces
  FOR EACH ROW EXECUTE FUNCTION tenants.check_slug_held();
CREATE TRIGGER workspaces_slug_held_update BEFORE UPDATE OF slug ON tenants.workspaces
  FOR EACH ROW WHEN (OLD.slug IS DISTINCT FROM NEW.slug) EXECUTE FUNCTION tenants.check_slug_held();

-- +goose Down
DROP TRIGGER workspaces_slug_held_update ON tenants.workspaces;
DROP TRIGGER workspaces_slug_held_insert ON tenants.workspaces;
DROP FUNCTION tenants.check_slug_held();
DROP TABLE tenants.held_slugs;
