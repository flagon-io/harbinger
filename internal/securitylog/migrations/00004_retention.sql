-- Retention (internal/retention, docs/engineering/compliance.md#retention-and-legal-hold): a person's and a
-- workspace's log entries are removed once they're past 90 days, the audit history every plan includes, unless a
-- legal hold keeps the workspace's. Still never changed: each table gains a policy to remove a row, and that policy
-- itself refuses one younger than 90 days, whoever asks, so no code (a bug, an app's) can cut the history short. The
-- operator log has none: it's kept.
--
-- Expand only: a policy the code before this one never uses.

-- +goose Up
CREATE POLICY user_expire ON securitylog.user_events FOR DELETE
  USING (user_id = current_setting('app.user_id')::uuid AND created_at < now() - interval '90 days');
CREATE POLICY tenant_expire ON securitylog.workspace_events FOR DELETE
  USING (tenant_id = current_setting('app.tenant_id')::uuid AND created_at < now() - interval '90 days');

-- +goose Down
DROP POLICY tenant_expire ON securitylog.workspace_events;
DROP POLICY user_expire ON securitylog.user_events;
