-- A pipeline's and a deal's ID is unique in its workspace, as every other tenant-owned row's is, rather than across
-- them: a client names the ID of what it creates (offline, or an import keeping its source's), and an ID another
-- workspace holds is then no concern of this one's, and never told. Each primary key leads with the workspace, and
-- finds a pipeline or deal by its workspace and ID in place of the indexes that did; deals and their contacts
-- reference what they belong to by both.
--
-- Checking the new keys reads every workspace's rows, which row-level security forced on the owner would refuse: it's
-- lifted for this migration's statements alone, as for any migration that reads across workspaces.

-- +goose Up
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

-- +goose Down
ALTER TABLE sales.pipelines NO FORCE ROW LEVEL SECURITY;
ALTER TABLE sales.deals NO FORCE ROW LEVEL SECURITY;
ALTER TABLE sales.deal_contacts NO FORCE ROW LEVEL SECURITY;
CREATE INDEX pipelines_tenant_id_id_idx ON sales.pipelines (tenant_id, id) WHERE deleted_at IS NULL;
CREATE INDEX deals_tenant_id_id_idx ON sales.deals (tenant_id, id) WHERE deleted_at IS NULL;
ALTER TABLE sales.deal_contacts DROP CONSTRAINT deal_contacts_deal_id_fkey;
ALTER TABLE sales.deals DROP CONSTRAINT deals_pipeline_id_fkey;
ALTER TABLE sales.deals DROP CONSTRAINT deals_pkey;
ALTER TABLE sales.deals ADD CONSTRAINT deals_pkey PRIMARY KEY (id);
ALTER TABLE sales.pipelines DROP CONSTRAINT pipelines_pkey;
ALTER TABLE sales.pipelines ADD CONSTRAINT pipelines_pkey PRIMARY KEY (id);
ALTER TABLE sales.deals ADD CONSTRAINT deals_pipeline_id_fkey
  FOREIGN KEY (pipeline_id) REFERENCES sales.pipelines (id);
ALTER TABLE sales.deal_contacts ADD CONSTRAINT deal_contacts_deal_id_fkey
  FOREIGN KEY (deal_id) REFERENCES sales.deals (id) ON DELETE CASCADE;
ALTER TABLE sales.pipelines FORCE ROW LEVEL SECURITY;
ALTER TABLE sales.deals FORCE ROW LEVEL SECURITY;
ALTER TABLE sales.deal_contacts FORCE ROW LEVEL SECURITY;
