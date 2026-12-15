-- The customers' list filters and sorts by each of a customer's fields (internal/filter): an index for each, tenant_id
-- leading, the ID last, as the list's keyset pages by (value, id), and only the customers out of the trash, as the
-- list reads no others.
--
-- A name sorts by the Unicode collation's root order, the same on every server, rather than the database's, which
-- may be byte order (a C library without locales): "apple" before "Brightwater", as people read a list, where the
-- list before it sorted lower(name). Changing a column's collation rebuilds its indexes, not the table, and changes
-- no value or what equals what (the collation is deterministic).
--
-- Expand only, safe beside the code before it, which reads the new indexes never and the name as before.

-- +goose Up
ALTER TABLE customers.customers ALTER COLUMN name TYPE text COLLATE "unicode";
CREATE INDEX customers_tenant_id_name_id_idx ON customers.customers (tenant_id, name, id) WHERE deleted_at IS NULL;
CREATE INDEX customers_tenant_id_kind_id_idx ON customers.customers (tenant_id, kind, id) WHERE deleted_at IS NULL;
CREATE INDEX customers_tenant_id_currency_id_idx ON customers.customers (tenant_id, currency, id)
  WHERE deleted_at IS NULL;
CREATE INDEX customers_tenant_id_owner_id_id_idx ON customers.customers (tenant_id, owner_id, id)
  WHERE deleted_at IS NULL;
CREATE INDEX customers_tenant_id_created_at_id_idx ON customers.customers (tenant_id, created_at, id)
  WHERE deleted_at IS NULL;
CREATE INDEX customers_tenant_id_updated_at_id_idx ON customers.customers (tenant_id, updated_at, id)
  WHERE deleted_at IS NULL;

-- +goose Down
DROP INDEX customers.customers_tenant_id_updated_at_id_idx;
DROP INDEX customers.customers_tenant_id_created_at_id_idx;
DROP INDEX customers.customers_tenant_id_owner_id_id_idx;
DROP INDEX customers.customers_tenant_id_currency_id_idx;
DROP INDEX customers.customers_tenant_id_kind_id_idx;
DROP INDEX customers.customers_tenant_id_name_id_idx;
ALTER TABLE customers.customers ALTER COLUMN name TYPE text COLLATE "default";
