-- The domains a workspace proves it owns (docs/engineering/workspaces.md#verified-domains): an owner adds one, publishes
-- the TXT record it's given, and verifies it. A domain may be added by any number of workspaces, each with its own
-- record, but verified by only one at a time.
--
-- Expand only: the code before this one reads neither table.

-- +goose Up
CREATE TABLE tenants.domains (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT NULLIF(current_setting('app.tenant_id', true), '')::uuid,
  -- Lowercased ASCII, as DNS compares it: an internationalized domain in its punycode (xn--) form.
  domain text NOT NULL,
  -- The value its TXT record must hold: random, and the workspace's own, so no other workspace's record proves it.
  token text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  -- When its record was found: null until then.
  verified_at timestamptz,
  CONSTRAINT domains_pkey PRIMARY KEY (id),
  CONSTRAINT domains_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants.workspaces (id) ON DELETE CASCADE,
  CONSTRAINT domains_domain_check CHECK (char_length(domain) BETWEEN 4 AND 253
    AND domain ~ '^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$'),
  CONSTRAINT domains_token_check CHECK (token ~ '^[a-z2-7]{32}$')
);

-- One row a domain in a workspace; its domains, by name.
CREATE UNIQUE INDEX domains_tenant_id_domain_key ON tenants.domains (tenant_id, domain);

ALTER TABLE tenants.domains ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants.domains FORCE ROW LEVEL SECURITY;

-- Seen and written only from its workspace.
CREATE POLICY tenant_isolation ON tenants.domains
  USING (tenant_id = tenants.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- The verified domains: one row a domain, so a second workspace can't verify one that's verified. Global, as a domain
-- is, and like held_slugs: only the domain, never whose it is (that's domains', under row-level security). Its rows
-- follow domains' alone, by the trigger below, so no path can verify a domain without claiming it, or remove a
-- verified one and leave it claimed.
CREATE TABLE tenants.claimed_domains (
  domain text NOT NULL,
  CONSTRAINT claimed_domains_pkey PRIMARY KEY (domain)
);

-- +goose StatementBegin
CREATE FUNCTION tenants.claim_domain() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP IN ('UPDATE', 'DELETE') AND OLD.verified_at IS NOT NULL THEN
    DELETE FROM tenants.claimed_domains WHERE domain = OLD.domain;
  END IF;
  IF TG_OP IN ('INSERT', 'UPDATE') AND NEW.verified_at IS NOT NULL THEN
    -- Another workspace's claim is a unique violation of claimed_domains_pkey: the caller says it's taken.
    INSERT INTO tenants.claimed_domains (domain) VALUES (NEW.domain);
  END IF;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER domains_claim AFTER INSERT OR UPDATE OF domain, verified_at OR DELETE ON tenants.domains
  FOR EACH ROW EXECUTE FUNCTION tenants.claim_domain();

-- +goose Down
DROP TRIGGER domains_claim ON tenants.domains;
DROP FUNCTION tenants.claim_domain();
DROP TABLE tenants.claimed_domains;
DROP TABLE tenants.domains;
