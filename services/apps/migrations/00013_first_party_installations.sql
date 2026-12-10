-- Installing first-party apps (docs/engineering/marketplace.md#harbingers-own-apps): an installation says how it came,
-- and the configuration version it installed. An app installed because another requires it came as a requirement,
-- and removing it waits until nothing installed requires it. Its configuration is versioned data, which an
-- installation records the version of; until the objects and fields design applies one, recording it is all
-- installing does. A member's request says where they found the app, which its installation keeps once approved.

-- +goose Up
ALTER TABLE apps.installations
  -- marketplace: chosen from the workspace's Add apps; link: from the install link its owner shares; own_workspace:
  -- the workspace's own app; requirement: brought by another app installed with it.
  ADD COLUMN via text NOT NULL DEFAULT 'link',
  ADD COLUMN configuration_version integer,
  ADD CONSTRAINT installations_via_check CHECK (via IN ('marketplace', 'link', 'own_workspace', 'requirement')),
  ADD CONSTRAINT installations_configuration_version_check CHECK (configuration_version >= 1);

ALTER TABLE apps.installation_requests
  -- Where the member asking found the app: Add apps (marketplace), or its owner's install link.
  ADD COLUMN via text NOT NULL DEFAULT 'link',
  ADD CONSTRAINT installation_requests_via_check CHECK (via IN ('marketplace', 'link'));

-- An installation made before this one came by the link, or was its own workspace's: set across every workspace, as
-- the table's owner, with row-level security forced again before the migration ends.
ALTER TABLE apps.installations NO FORCE ROW LEVEL SECURITY;
UPDATE apps.installations i SET via = 'own_workspace'
FROM apps.apps a
WHERE a.id = i.app_id AND a.owner_kind = 'workspace' AND a.owner_id = i.tenant_id;
ALTER TABLE apps.installations FORCE ROW LEVEL SECURITY;

-- +goose Down
ALTER TABLE apps.installation_requests
  DROP COLUMN via;
ALTER TABLE apps.installations
  DROP COLUMN configuration_version,
  DROP COLUMN via;
