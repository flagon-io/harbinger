-- The catalog service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 20261210190338_items.sql.
-- Items: what a business sells, a service it performs or a product it supplies, each with its price
-- (docs/engineering/time-place-money.md#amounts). A price is a rate: an exact decimal of the currency's minor units per
-- one unit, with its currency and unit, never a float. It carries its tax behavior and its tax code from the start,
-- since every price says whether tax is in it and every item what it is to a tax provider
-- (docs/engineering/time-place-money.md#tax), though nothing computes tax yet.
CREATE TABLE catalog.items (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  kind text NOT NULL,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  -- The price of one unit: minor units, up to 12 places, its currency and its unit (internal/money's Rate).
  unit_price_amount numeric(30, 12) NOT NULL,
  unit_price_currency char(3) NOT NULL,
  unit text NOT NULL,
  tax_behavior text NOT NULL DEFAULT 'exclusive',
  tax_code text NOT NULL DEFAULT 'general',
  -- How long a service usually takes, in whole seconds: what scheduling one books by default. None for a product.
  duration bigint,
  active boolean NOT NULL DEFAULT true,
  -- Offline-ready writes' columns (docs/engineering/architecture.md#offline-ready-writes): the version, bumped by each
  -- write; once deleted, when, a tombstone the feed reports; and the transaction that last wrote it, the feed's order.
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  deleted_at timestamptz,
  created_by uuid,
  updated_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  -- An ID is unique in its workspace, never across them: another's holding it is never a conflict, nor revealed.
  CONSTRAINT items_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT items_kind_check CHECK (kind IN ('service', 'product')),
  CONSTRAINT items_name_check CHECK (char_length(name) BETWEEN 1 AND 200),
  CONSTRAINT items_description_check CHECK (char_length(description) <= 2000),
  CONSTRAINT items_unit_price_amount_check CHECK (unit_price_amount >= 0),
  CONSTRAINT items_unit_price_currency_check CHECK (unit_price_currency ~ '^[A-Z]{3}$'),
  CONSTRAINT items_unit_check CHECK (unit ~ '^[a-z][a-z_]{0,39}$'),
  CONSTRAINT items_tax_behavior_check CHECK (tax_behavior IN ('exclusive', 'inclusive')),
  CONSTRAINT items_tax_code_check CHECK (char_length(tax_code) BETWEEN 1 AND 100),
  CONSTRAINT items_duration_check CHECK (duration IS NULL OR (duration > 0 AND duration <= 2592000)),
  CONSTRAINT items_version_check CHECK (version >= 1)
);

-- The catalog by name, a page at a time: tenant_id leads.
CREATE INDEX items_tenant_id_name_idx ON catalog.items (tenant_id, lower(name), id) WHERE deleted_at IS NULL;
-- The changes feed, in the order of the transactions that wrote the rows.
CREATE INDEX items_tenant_id_change_xid_idx ON catalog.items (tenant_id, change_xid, id);

ALTER TABLE catalog.items ENABLE ROW LEVEL SECURITY;
ALTER TABLE catalog.items FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON catalog.items
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 20261210190339_idempotency_keys.sql.
-- Idempotency keys (internal/idempotency): a POST's key, claimed in the transaction of its write, and once it has
-- answered, its answer, for a retry with the same key to get again rather than run twice. Kept for 24 hours, cleared a
-- few at a time as keys are claimed. The key is a SHA-256 of the caller's scope and their key, and the fingerprint one
-- of their key and their request: neither the key nor a body is kept.
--
-- An answer is the tenant's data, so the rows are the tenant's, isolated as every tenant-owned table's are: tenant_id
-- leading every index, and row-level security enabled and forced. Copy this for a service whose writes are a
-- tenant's; one whose writes belong to no tenant yet (a sign-up, a new workspace) drops tenant_id and the policy, as
-- services/tenants' does. Either way the primary key is idempotency_keys_pkey, which a claim names.
--
-- Expand only: the code before this one never reads the table.
CREATE TABLE catalog.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON catalog.idempotency_keys (tenant_id, created_at);

ALTER TABLE catalog.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE catalog.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON catalog.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
