-- Webhooks are offline-ready (docs/engineering/architecture.md#offline-ready-writes). A webhook's version: 1 as it's
-- made, and one more with each change to it, so a client that worked offline knows whether the webhook it changed is
-- still the one it read, and an export says which of its versions it holds. Existing webhooks start at 1. Its create
-- digest: the add's fingerprint, so an add retried with its client-made ID is told apart from another naming the same
-- ID; none for a webhook added before.
--
-- A webhook's ID is unique in its workspace, as every other tenant-owned row's is, rather than across them: a client
-- may name the ID of what it creates (offline, or an import keeping its source's), and an ID another workspace holds
-- is then no concern of this one's, and never told. The workspace and ID's unique index, which deliveries and secrets
-- already reference, becomes the primary key.

-- +goose Up
ALTER TABLE webhooks.endpoints ADD COLUMN version integer NOT NULL DEFAULT 1,
  ADD COLUMN create_digest bytea,
  ADD CONSTRAINT endpoints_version_check CHECK (version >= 1);
ALTER TABLE webhooks.endpoints DROP CONSTRAINT endpoints_pkey;
ALTER TABLE webhooks.endpoints ADD CONSTRAINT endpoints_pkey PRIMARY KEY USING INDEX endpoints_tenant_id_id_key;

-- +goose Down
ALTER TABLE webhooks.secrets DROP CONSTRAINT secrets_endpoint_fkey;
ALTER TABLE webhooks.deliveries DROP CONSTRAINT deliveries_endpoint_fkey;
ALTER TABLE webhooks.endpoints DROP CONSTRAINT endpoints_pkey;
ALTER TABLE webhooks.endpoints ADD CONSTRAINT endpoints_pkey PRIMARY KEY (id);
CREATE UNIQUE INDEX endpoints_tenant_id_id_key ON webhooks.endpoints (tenant_id, id);
ALTER TABLE webhooks.secrets ADD CONSTRAINT secrets_endpoint_fkey FOREIGN KEY (tenant_id, endpoint_id)
  REFERENCES webhooks.endpoints (tenant_id, id) ON DELETE CASCADE;
ALTER TABLE webhooks.deliveries ADD CONSTRAINT deliveries_endpoint_fkey FOREIGN KEY (tenant_id, endpoint_id)
  REFERENCES webhooks.endpoints (tenant_id, id) ON DELETE CASCADE;
ALTER TABLE webhooks.endpoints DROP COLUMN create_digest, DROP COLUMN version;
