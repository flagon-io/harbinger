-- The customers service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 00001_customers.sql.
-- Customers: the commercial relationship, an account held by a person or an organization, its places, and the
-- contacts who hold roles on it (docs/product/core-and-apps.md#foundation-apps). Contacts are the contacts service's:
-- a customer names them by ID, checked through its client, never a foreign key into its schema. Every table is
-- offline-ready (docs/engineering/architecture.md#offline-ready-writes), as contacts' is: a client-made ID, a version,
-- a tombstone for a delete, and the transaction that last wrote the row for the changes feed.
CREATE TABLE customers.customers (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  -- Who holds it: a person or organization contact, and which, copied from the contact when it's made.
  contact_id uuid NOT NULL,
  kind text NOT NULL,
  name text NOT NULL,
  currency char(3),
  owner_id uuid,
  custom_fields jsonb NOT NULL DEFAULT '{}',
  version integer NOT NULL DEFAULT 1,
  create_digest bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  created_by uuid,
  updated_by uuid,
  deleted_at timestamptz,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT customers_pkey PRIMARY KEY (id),
  CONSTRAINT customers_kind_check CHECK (kind IN ('person', 'organization')),
  CONSTRAINT customers_name_check CHECK (char_length(name) BETWEEN 1 AND 200),
  CONSTRAINT customers_currency_check CHECK (currency IS NULL OR currency ~ '^[A-Z]{3}$'),
  CONSTRAINT customers_custom_fields_check CHECK (jsonb_typeof(custom_fields) = 'object' AND pg_column_size(custom_fields) <= 262144),
  CONSTRAINT customers_version_check CHECK (version >= 1)
);
CREATE INDEX customers_tenant_id_name_idx ON customers.customers (tenant_id, lower(name), id) WHERE deleted_at IS NULL;
CREATE INDEX customers_tenant_id_contact_id_idx ON customers.customers (tenant_id, contact_id);
CREATE INDEX customers_tenant_id_change_xid_idx ON customers.customers (tenant_id, change_xid, id);

ALTER TABLE customers.customers ENABLE ROW LEVEL SECURITY;
ALTER TABLE customers.customers FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON customers.customers
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A customer's places: where work happens for it, apart from where its bills go, each with its own notes. The address
-- is structured as the core's address type is (docs/engineering/time-place-money.md#addresses): the country leads,
-- then lines and the administrative levels, as entered.
CREATE TABLE customers.places (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  customer_id uuid NOT NULL,
  label text NOT NULL,
  country char(2) NOT NULL,
  lines text[] NOT NULL,
  dependent_locality text,
  locality text,
  region text,
  postal_code text,
  sorting_code text,
  notes text,
  version integer NOT NULL DEFAULT 1,
  create_digest bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  created_by uuid,
  updated_by uuid,
  deleted_at timestamptz,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT places_pkey PRIMARY KEY (id),
  CONSTRAINT places_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES customers.customers (id),
  CONSTRAINT places_label_check CHECK (char_length(label) BETWEEN 1 AND 100),
  CONSTRAINT places_country_check CHECK (country ~ '^[A-Z]{2}$'),
  CONSTRAINT places_lines_check CHECK (cardinality(lines) BETWEEN 1 AND 5),
  CONSTRAINT places_notes_check CHECK (notes IS NULL OR char_length(notes) BETWEEN 1 AND 2000),
  CONSTRAINT places_version_check CHECK (version >= 1)
);
CREATE INDEX places_tenant_id_customer_id_idx ON customers.places (tenant_id, customer_id, id);
CREATE INDEX places_tenant_id_change_xid_idx ON customers.places (tenant_id, change_xid, id);

ALTER TABLE customers.places ENABLE ROW LEVEL SECURITY;
ALTER TABLE customers.places FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON customers.places
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A contact's role on a customer. Created and removed, never changed: a different role is another row.
CREATE TABLE customers.roles (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  customer_id uuid NOT NULL,
  contact_id uuid NOT NULL,
  role text NOT NULL,
  version integer NOT NULL DEFAULT 1,
  create_digest bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  created_by uuid,
  updated_by uuid,
  deleted_at timestamptz,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT roles_pkey PRIMARY KEY (id),
  CONSTRAINT roles_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES customers.customers (id),
  CONSTRAINT roles_role_check CHECK (role IN ('primary', 'admin', 'billing', 'authorized', 'read_only')),
  CONSTRAINT roles_version_check CHECK (version >= 1)
);
CREATE UNIQUE INDEX roles_held_key ON customers.roles (tenant_id, customer_id, contact_id, role) WHERE deleted_at IS NULL;
CREATE INDEX roles_tenant_id_contact_id_idx ON customers.roles (tenant_id, contact_id) WHERE deleted_at IS NULL;
CREATE INDEX roles_tenant_id_change_xid_idx ON customers.roles (tenant_id, change_xid, id);

ALTER TABLE customers.roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE customers.roles FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON customers.roles
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TABLE customers.idempotency_keys (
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
CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON customers.idempotency_keys (tenant_id, created_at);

ALTER TABLE customers.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE customers.idempotency_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON customers.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 00002_ids_in_their_workspace.sql.
-- A customer's, a place's and a role's ID is unique in its workspace, as every other tenant-owned row's is, rather
-- than across them: a client names the ID of what it creates (offline, or an import keeping its source's), and an ID
-- another workspace holds is then no concern of this one's, and never told. Each primary key leads with the
-- workspace, and places and roles reference their customer by both.
--
-- Checking the new keys reads every workspace's rows, which row-level security forced on the owner would refuse: it's
-- lifted for this migration's statements alone, as for any migration that reads across workspaces.
ALTER TABLE customers.customers NO FORCE ROW LEVEL SECURITY;
ALTER TABLE customers.places NO FORCE ROW LEVEL SECURITY;
ALTER TABLE customers.roles NO FORCE ROW LEVEL SECURITY;
ALTER TABLE customers.places DROP CONSTRAINT places_customer_id_fkey;
ALTER TABLE customers.roles DROP CONSTRAINT roles_customer_id_fkey;
ALTER TABLE customers.customers DROP CONSTRAINT customers_pkey;
ALTER TABLE customers.customers ADD CONSTRAINT customers_pkey PRIMARY KEY (tenant_id, id);
ALTER TABLE customers.places DROP CONSTRAINT places_pkey;
ALTER TABLE customers.places ADD CONSTRAINT places_pkey PRIMARY KEY (tenant_id, id);
ALTER TABLE customers.roles DROP CONSTRAINT roles_pkey;
ALTER TABLE customers.roles ADD CONSTRAINT roles_pkey PRIMARY KEY (tenant_id, id);
ALTER TABLE customers.places ADD CONSTRAINT places_customer_id_fkey
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers.customers (tenant_id, id);
ALTER TABLE customers.roles ADD CONSTRAINT roles_customer_id_fkey
  FOREIGN KEY (tenant_id, customer_id) REFERENCES customers.customers (tenant_id, id);
ALTER TABLE customers.customers FORCE ROW LEVEL SECURITY;
ALTER TABLE customers.places FORCE ROW LEVEL SECURITY;
ALTER TABLE customers.roles FORCE ROW LEVEL SECURITY;

-- From 20261210190335_place_points.sql.
-- A place's point on the map, as the core's geo_point keeps it (docs/engineering/objects-and-fields.md): a longitude
-- and a latitude in WGS 84 degrees, both or neither. Routing and maps read it; a place without one is only an address.
ALTER TABLE customers.places
  ADD COLUMN longitude double precision,
  ADD COLUMN latitude double precision,
  ADD CONSTRAINT places_point_check CHECK ((longitude IS NULL) = (latitude IS NULL)
    AND (longitude IS NULL OR (longitude BETWEEN -180 AND 180 AND latitude BETWEEN -90 AND 90)));
