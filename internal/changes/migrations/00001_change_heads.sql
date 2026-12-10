-- Each object's change counter, per tenant (internal/changes), in the service's own schema: this file runs in each
-- schema that keeps one, with that schema as its search path, so the counters go wherever the service's data goes.
--
-- A write takes the next number for its object from its row, which it holds locked until it commits, so numbers are
-- dense and in the order their changes committed: a changes feed that reads past a number never misses one committed
-- later with a lower one.

-- +goose Up
CREATE TABLE change_heads (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  object text NOT NULL,
  seq bigint NOT NULL DEFAULT 1,
  CONSTRAINT change_heads_pkey PRIMARY KEY (tenant_id, object)
);

ALTER TABLE change_heads ENABLE ROW LEVEL SECURITY;
ALTER TABLE change_heads FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON change_heads
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE change_heads;
