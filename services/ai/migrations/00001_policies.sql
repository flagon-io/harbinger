-- A workspace's AI policy: whether its members have the assistant. A workspace without a row has the default, on; its
-- owners turn it off. The rows are the tenant's, isolated as every tenant-owned table's are.

-- +goose Up
CREATE TABLE ai.policies (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  assistant_enabled boolean NOT NULL DEFAULT true,
  -- The owner who last changed it.
  updated_by uuid NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT policies_pkey PRIMARY KEY (tenant_id)
);

ALTER TABLE ai.policies ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai.policies FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON ai.policies
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE ai.policies;
