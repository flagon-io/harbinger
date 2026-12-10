-- Calendars that tell us when they change (docs/engineering/connectors.md#notifications): a calendar connection asks
-- its provider to send a notification to its address whenever the calendar changes, and reads it then, rather than
-- waiting for its next turn.
--
--   - A connection keeps its notification channel: the provider's ID for it (and Google's resource ID, which ending
--     it takes), a hash of the token each notification carries, never the token, and when the provider ends it.
--   - Its address is public, /connection-notifications/{connectionId}: a transaction naming the connection
--     (app.notified_connection) sees that one row, to check a notification's token against it and find its
--     workspace, and nothing else. tenant_isolation moves to connectors.current_tenant(), so such a transaction, with
--     no tenant set, asks without an error; with neither set, it errors as before.
--
-- Expand only: new columns, empty, and policies that let through what the old code reads and writes.

-- +goose Up
ALTER TABLE connectors.connections
  ADD COLUMN channel_id text,
  ADD COLUMN channel_resource text,
  ADD COLUMN channel_token_hash bytea,
  ADD COLUMN channel_expires_at timestamptz,
  ADD CONSTRAINT connections_channel_check CHECK (char_length(channel_id) <= 255
    AND char_length(channel_resource) <= 255 AND octet_length(channel_token_hash) = 32);

-- The transaction's tenant; null when it names a notified connection instead; an error with neither.
-- +goose StatementBegin
CREATE FUNCTION connectors.current_tenant() RETURNS uuid
LANGUAGE plpgsql STABLE AS $$
BEGIN
  IF coalesce(current_setting('app.tenant_id', true), '') <> '' THEN
    RETURN current_setting('app.tenant_id')::uuid;
  END IF;
  IF coalesce(current_setting('app.notified_connection', true), '') <> '' THEN
    RETURN NULL; -- a notification's lookup: the notified policy decides
  END IF;
  RAISE EXCEPTION 'no tenant set: query in database.InTenant'
    USING ERRCODE = 'insufficient_privilege';
END
$$;
-- +goose StatementEnd

DROP POLICY tenant_isolation ON connectors.connections;
CREATE POLICY tenant_isolation ON connectors.connections
  USING (tenant_id = connectors.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- The connection the transaction names (app.notified_connection): its notification address.
CREATE POLICY notified ON connectors.connections FOR SELECT
  USING (id = NULLIF(current_setting('app.notified_connection', true), '')::uuid);

-- +goose Down
DROP POLICY notified ON connectors.connections;
DROP POLICY tenant_isolation ON connectors.connections;
CREATE POLICY tenant_isolation ON connectors.connections
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
DROP FUNCTION connectors.current_tenant();
ALTER TABLE connectors.connections
  DROP CONSTRAINT connections_channel_check,
  DROP COLUMN channel_expires_at,
  DROP COLUMN channel_token_hash,
  DROP COLUMN channel_resource,
  DROP COLUMN channel_id;
