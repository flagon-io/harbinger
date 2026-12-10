-- Every connection can be tested (docs/engineering/architecture.md#every-connection-can-be-tested):
--
--   - A single sign-on connection's last test, passed or failed, as the steps it checked: each step's name, whether it
--     passed, why and what to fix, in our words, never the provider's answer. Settings changing clears it.
--   - The short-lived credentials a directory sync test makes, to call the workspace's own SCIM endpoint as its
--     provider would: kept only as their hashes, for a minute, and only for reading.
--   - Each workspace's recent directory sync requests: when, what (the operation and the resource type), how it ended
--     and by which token. Never a name, an address or an attribute. The newest 50, from the last 30 days.
--
-- Expand only: a new column the code before never reads, and new tables.

-- +goose Up
ALTER TABLE tenants.sso_connections ADD COLUMN last_test jsonb;

CREATE TABLE tenants.scim_test_credentials (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  token_hash bytea NOT NULL,
  created_by uuid NOT NULL,
  expires_at timestamptz NOT NULL,
  CONSTRAINT scim_test_credentials_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT scim_test_credentials_token_hash_key UNIQUE (tenant_id, token_hash),
  CONSTRAINT scim_test_credentials_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id)
    ON DELETE CASCADE,
  CONSTRAINT scim_test_credentials_token_hash_check CHECK (octet_length(token_hash) = 32)
);

ALTER TABLE tenants.scim_test_credentials ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.scim_test_credentials FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tenants.scim_test_credentials
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A workspace's recent directory sync requests. token_id names the token that made one (no foreign key: a revoked
-- token's requests stay, saying so), null for a test's; test, whether Harbinger's own test made it.
CREATE TABLE tenants.scim_requests (
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  received_at timestamptz NOT NULL DEFAULT now(),
  operation text NOT NULL,
  resource_type text NOT NULL,
  status integer NOT NULL,
  duration_ms integer NOT NULL,
  token_id uuid,
  test boolean NOT NULL DEFAULT false,
  CONSTRAINT scim_requests_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT scim_requests_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id)
    ON DELETE CASCADE,
  CONSTRAINT scim_requests_operation_check
    CHECK (operation IN ('create', 'replace', 'patch', 'deactivate', 'delete', 'list', 'get', 'other')),
  CONSTRAINT scim_requests_resource_type_check
    CHECK (resource_type IN ('User', 'Group', 'Schema', 'ResourceType', 'ServiceProviderConfig', 'Other')),
  CONSTRAINT scim_requests_status_check CHECK (status BETWEEN 100 AND 599),
  CONSTRAINT scim_requests_duration_ms_check CHECK (duration_ms >= 0),
  CONSTRAINT scim_requests_by_check CHECK (test = (token_id IS NULL))
);

CREATE INDEX scim_requests_received_at_idx ON tenants.scim_requests (tenant_id, received_at);

ALTER TABLE tenants.scim_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.scim_requests FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tenants.scim_requests
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE tenants.scim_requests;
DROP TABLE tenants.scim_test_credentials;
ALTER TABLE tenants.sso_connections DROP COLUMN last_test;
