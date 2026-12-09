-- A query that forgets who it's for errors, rather than quietly seeing no rows: a silent empty answer reads as "there
-- are none", and a bug hides behind it. Each policy still reads a membership or a workspace two ways, from its
-- workspace (app.tenant_id, database.InTenant) or by its member (app.user_id, database.AsUser), but the tenant it
-- compares with is now tenants.current_tenant(), which raises when neither is set. It's a value, not a condition, so
-- an index scan works it out before reading a row, and the policies stay usable by their indexes. A write still needs
-- the workspace's tenant: current_setting without missing_ok errors where it was never set on the connection, and the
-- cast to uuid errors where a past transaction's SET LOCAL left it ''. The code already sets one or the other for
-- every query, so this is safe beside it.

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION tenants.current_tenant() RETURNS uuid
LANGUAGE plpgsql STABLE AS $$
BEGIN
  IF coalesce(current_setting('app.tenant_id', true), '') <> '' THEN
    RETURN current_setting('app.tenant_id')::uuid;
  END IF;
  IF coalesce(current_setting('app.user_id', true), '') <> '' THEN
    RETURN NULL; -- acting as a person, across workspaces: their memberships decide
  END IF;
  RAISE EXCEPTION 'no tenant or user set: query in database.InTenant or database.AsUser'
    USING ERRCODE = 'insufficient_privilege';
END
$$;
-- +goose StatementEnd

ALTER POLICY tenant_isolation ON tenants.memberships
  USING (tenant_id = tenants.current_tenant()
         OR user_id = NULLIF(current_setting('app.user_id', true), '')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

ALTER POLICY tenant_isolation ON tenants.workspaces
  USING (id = tenants.current_tenant()
         OR EXISTS (SELECT 1 FROM tenants.memberships m
                    WHERE m.tenant_id = workspaces.id
                      AND m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid))
  WITH CHECK (id = current_setting('app.tenant_id')::uuid);

-- +goose Down
ALTER POLICY tenant_isolation ON tenants.memberships
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
         OR user_id = NULLIF(current_setting('app.user_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER POLICY tenant_isolation ON tenants.workspaces
  USING (id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
         OR EXISTS (SELECT 1 FROM tenants.memberships m
                    WHERE m.tenant_id = workspaces.id
                      AND m.user_id = NULLIF(current_setting('app.user_id', true), '')::uuid))
  WITH CHECK (id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

DROP FUNCTION tenants.current_tenant();
