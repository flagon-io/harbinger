-- A query that forgets its tenant errors, rather than quietly seeing no rows: current_setting without missing_ok
-- errors where app.tenant_id was never set on the connection, and the cast to uuid errors where a past transaction's
-- SET LOCAL left it ''. A silent empty answer reads as "there are none", and a bug hides behind it; an error is found.
-- The code already sets a tenant for every query (database.InTenant), so this is safe beside it.

-- +goose Up
ALTER POLICY tenant_isolation ON example.notes
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
ALTER POLICY tenant_isolation ON example.notes
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
