-- The sales service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 00001_sales.sql.
-- Sales: pipelines and the deals that move through their stages (docs/product/core-and-apps.md, Sales). A deal names
-- its customer and contacts by ID, checked through Customers' and Contacts' clients, never a key into their schemas.
-- A pipeline's stages are a status field's settings (key, label, category: open, won or lost), kept on the pipeline;
-- a deal's stage is a stage's key. A deal's value is money as the core keeps it: an integer count of the currency's
-- minor unit, and the currency, always together. Every table is offline-ready, as Contacts' are
-- (docs/engineering/architecture.md#offline-ready-writes).
CREATE TABLE sales.pipelines (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  name text NOT NULL,
  stages jsonb NOT NULL,
  version integer NOT NULL DEFAULT 1,
  create_digest bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  created_by uuid,
  updated_by uuid,
  deleted_at timestamptz,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT pipelines_pkey PRIMARY KEY (id),
  CONSTRAINT pipelines_name_check CHECK (char_length(name) BETWEEN 1 AND 100),
  CONSTRAINT pipelines_stages_check CHECK (jsonb_typeof(stages) = 'array' AND jsonb_array_length(stages) BETWEEN 1 AND 50),
  CONSTRAINT pipelines_version_check CHECK (version >= 1)
);
CREATE INDEX pipelines_tenant_id_id_idx ON sales.pipelines (tenant_id, id) WHERE deleted_at IS NULL;
CREATE INDEX pipelines_tenant_id_change_xid_idx ON sales.pipelines (tenant_id, change_xid, id);

ALTER TABLE sales.pipelines ENABLE ROW LEVEL SECURITY;
ALTER TABLE sales.pipelines FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sales.pipelines
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TABLE sales.deals (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  name text NOT NULL,
  pipeline_id uuid NOT NULL,
  stage text NOT NULL,
  value_amount bigint,
  value_currency char(3),
  expected_close_on date,
  customer_id uuid,
  owner_id uuid,
  description text,
  custom_fields jsonb NOT NULL DEFAULT '{}',
  stage_changed_at timestamptz NOT NULL DEFAULT now(),
  version integer NOT NULL DEFAULT 1,
  create_digest bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  created_by uuid,
  updated_by uuid,
  deleted_at timestamptz,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT deals_pkey PRIMARY KEY (id),
  CONSTRAINT deals_pipeline_id_fkey FOREIGN KEY (pipeline_id) REFERENCES sales.pipelines (id),
  CONSTRAINT deals_name_check CHECK (char_length(name) BETWEEN 1 AND 200),
  CONSTRAINT deals_value_check CHECK ((value_amount IS NULL) = (value_currency IS NULL)
    AND (value_amount IS NULL OR value_amount >= 0) AND (value_currency IS NULL OR value_currency ~ '^[A-Z]{3}$')),
  CONSTRAINT deals_description_check CHECK (description IS NULL OR char_length(description) BETWEEN 1 AND 10000),
  CONSTRAINT deals_custom_fields_check CHECK (jsonb_typeof(custom_fields) = 'object' AND pg_column_size(custom_fields) <= 262144),
  CONSTRAINT deals_version_check CHECK (version >= 1)
);
CREATE INDEX deals_tenant_id_id_idx ON sales.deals (tenant_id, id) WHERE deleted_at IS NULL;
CREATE INDEX deals_tenant_id_pipeline_id_stage_idx ON sales.deals (tenant_id, pipeline_id, stage) WHERE deleted_at IS NULL;
CREATE INDEX deals_tenant_id_customer_id_idx ON sales.deals (tenant_id, customer_id) WHERE customer_id IS NOT NULL;
CREATE INDEX deals_tenant_id_change_xid_idx ON sales.deals (tenant_id, change_xid, id);

ALTER TABLE sales.deals ENABLE ROW LEVEL SECURITY;
ALTER TABLE sales.deals FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sales.deals
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A deal's contacts, in its order.
CREATE TABLE sales.deal_contacts (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  deal_id uuid NOT NULL,
  contact_id uuid NOT NULL,
  position smallint NOT NULL,
  CONSTRAINT deal_contacts_pkey PRIMARY KEY (tenant_id, deal_id, contact_id),
  CONSTRAINT deal_contacts_deal_id_fkey FOREIGN KEY (deal_id) REFERENCES sales.deals (id) ON DELETE CASCADE
);
CREATE INDEX deal_contacts_tenant_id_contact_id_idx ON sales.deal_contacts (tenant_id, contact_id);

ALTER TABLE sales.deal_contacts ENABLE ROW LEVEL SECURITY;
ALTER TABLE sales.deal_contacts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sales.deal_contacts
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TABLE sales.idempotency_keys (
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
CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON sales.idempotency_keys (tenant_id, created_at);

ALTER TABLE sales.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE sales.idempotency_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sales.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 00002_ids_in_their_workspace.sql.
-- A pipeline's and a deal's ID is unique in its workspace, as every other tenant-owned row's is, rather than across
-- them: a client names the ID of what it creates (offline, or an import keeping its source's), and an ID another
-- workspace holds is then no concern of this one's, and never told. Each primary key leads with the workspace, and
-- finds a pipeline or deal by its workspace and ID in place of the indexes that did; deals and their contacts
-- reference what they belong to by both.
--
-- Checking the new keys reads every workspace's rows, which row-level security forced on the owner would refuse: it's
-- lifted for this migration's statements alone, as for any migration that reads across workspaces.
ALTER TABLE sales.pipelines NO FORCE ROW LEVEL SECURITY;
ALTER TABLE sales.deals NO FORCE ROW LEVEL SECURITY;
ALTER TABLE sales.deal_contacts NO FORCE ROW LEVEL SECURITY;
ALTER TABLE sales.deal_contacts DROP CONSTRAINT deal_contacts_deal_id_fkey;
ALTER TABLE sales.deals DROP CONSTRAINT deals_pipeline_id_fkey;
ALTER TABLE sales.pipelines DROP CONSTRAINT pipelines_pkey;
ALTER TABLE sales.pipelines ADD CONSTRAINT pipelines_pkey PRIMARY KEY (tenant_id, id);
ALTER TABLE sales.deals DROP CONSTRAINT deals_pkey;
ALTER TABLE sales.deals ADD CONSTRAINT deals_pkey PRIMARY KEY (tenant_id, id);
ALTER TABLE sales.deals ADD CONSTRAINT deals_pipeline_id_fkey
  FOREIGN KEY (tenant_id, pipeline_id) REFERENCES sales.pipelines (tenant_id, id);
ALTER TABLE sales.deal_contacts ADD CONSTRAINT deal_contacts_deal_id_fkey
  FOREIGN KEY (tenant_id, deal_id) REFERENCES sales.deals (tenant_id, id) ON DELETE CASCADE;
DROP INDEX sales.pipelines_tenant_id_id_idx;
DROP INDEX sales.deals_tenant_id_id_idx;
ALTER TABLE sales.pipelines FORCE ROW LEVEL SECURITY;
ALTER TABLE sales.deals FORCE ROW LEVEL SECURITY;
ALTER TABLE sales.deal_contacts FORCE ROW LEVEL SECURITY;
