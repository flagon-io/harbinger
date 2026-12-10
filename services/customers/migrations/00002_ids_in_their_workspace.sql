-- A customer's, a place's and a role's ID is unique in its workspace, as every other tenant-owned row's is, rather
-- than across them: a client names the ID of what it creates (offline, or an import keeping its source's), and an ID
-- another workspace holds is then no concern of this one's, and never told. Each primary key leads with the
-- workspace, and places and roles reference their customer by both.
--
-- Checking the new keys reads every workspace's rows, which row-level security forced on the owner would refuse: it's
-- lifted for this migration's statements alone, as for any migration that reads across workspaces.

-- +goose Up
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

-- +goose Down
ALTER TABLE customers.customers NO FORCE ROW LEVEL SECURITY;
ALTER TABLE customers.places NO FORCE ROW LEVEL SECURITY;
ALTER TABLE customers.roles NO FORCE ROW LEVEL SECURITY;
ALTER TABLE customers.places DROP CONSTRAINT places_customer_id_fkey;
ALTER TABLE customers.roles DROP CONSTRAINT roles_customer_id_fkey;
ALTER TABLE customers.roles DROP CONSTRAINT roles_pkey;
ALTER TABLE customers.roles ADD CONSTRAINT roles_pkey PRIMARY KEY (id);
ALTER TABLE customers.places DROP CONSTRAINT places_pkey;
ALTER TABLE customers.places ADD CONSTRAINT places_pkey PRIMARY KEY (id);
ALTER TABLE customers.customers DROP CONSTRAINT customers_pkey;
ALTER TABLE customers.customers ADD CONSTRAINT customers_pkey PRIMARY KEY (id);
ALTER TABLE customers.places ADD CONSTRAINT places_customer_id_fkey
  FOREIGN KEY (customer_id) REFERENCES customers.customers (id);
ALTER TABLE customers.roles ADD CONSTRAINT roles_customer_id_fkey
  FOREIGN KEY (customer_id) REFERENCES customers.customers (id);
ALTER TABLE customers.customers FORCE ROW LEVEL SECURITY;
ALTER TABLE customers.places FORCE ROW LEVEL SECURITY;
ALTER TABLE customers.roles FORCE ROW LEVEL SECURITY;
