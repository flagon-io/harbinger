-- A workspace's view of the grants reaching it (docs/engineering/apps.md#settings-and-admin-surfaces): its owners and
-- admins read the grants of its members that reach it, in its tenant (database.InTenant), and never another's.
--
--   selected  a grant reaches the workspace through its row in authorization_workspaces, which the workspace already
--             sees: the grant itself is now readable from there too.
--   all       a grant to every workspace has no rows: it reaches whichever its person is in. So the workspace reads the
--             all grants of its members, named for the transaction by app.member_ids, which the apps service sets
--             from tenants' answer (its client's roster), the same answer the edge trusts for a membership.
--
-- Reading a grant as a workspace needs no person set, so user_isolation's USING compares with apps.current_person(),
-- which is NULL in a tenant and errors when neither is set, as apps.current_tenant() does. Writing still needs the
-- person: WITH CHECK is unchanged.
--
-- Expand only: the code before this change reads grants as their person alone, which works the same.

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION apps.current_person() RETURNS uuid
LANGUAGE plpgsql STABLE AS $$
BEGIN
  IF coalesce(current_setting('app.user_id', true), '') <> '' THEN
    RETURN current_setting('app.user_id')::uuid;
  END IF;
  IF coalesce(current_setting('app.tenant_id', true), '') <> '' THEN
    RETURN NULL;
  END IF;
  RAISE EXCEPTION 'no tenant or user set: query in database.InTenant or database.AsUser'
    USING ERRCODE = 'insufficient_privilege';
END
$$;
-- +goose StatementEnd

-- The transaction's workspace's members, as tenants named them: none outside a tenant, or when none were named.
CREATE FUNCTION apps.current_members() RETURNS uuid[]
LANGUAGE sql STABLE AS $$
  SELECT CASE WHEN apps.current_tenant() IS NULL THEN '{}'::uuid[]
              ELSE coalesce(NULLIF(current_setting('app.member_ids', true), '')::uuid[], '{}'::uuid[]) END
$$;

ALTER POLICY user_isolation ON apps.authorizations USING (user_id = apps.current_person());

-- Read, never written, from a workspace: a live grant reaching it, by its row or, to every workspace, by its person
-- being a member.
CREATE POLICY workspace_view ON apps.authorizations FOR SELECT
  USING (revoked_at IS NULL AND apps.current_tenant() IS NOT NULL AND (
    EXISTS (SELECT 1 FROM apps.authorization_workspaces w
            WHERE w.authorization_id = authorizations.id AND w.tenant_id = apps.current_tenant())
    OR (workspace_mode = 'all' AND user_id = ANY (apps.current_members()))));

-- +goose Down
DROP POLICY workspace_view ON apps.authorizations;
ALTER POLICY user_isolation ON apps.authorizations USING (user_id = current_setting('app.user_id')::uuid);
DROP FUNCTION apps.current_members();
DROP FUNCTION apps.current_person();
