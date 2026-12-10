-- The connectors service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 20261210190400_connectors.sql.
-- The connector framework (services/connectors/README.md): a workspace's connections to other systems, what each did
-- lately, and what calendar sync keeps on both sides. Every table here but the job queue is the workspace's, isolated
-- as every tenant-owned table is: tenant_id leading every index, row-level security enabled and forced, and a policy
-- that errors with no tenant set.
--
--   connections          one account at another system, connected by OAuth: the connector, whose it is (a member's
--                        own, or the workspace's), the account, the scopes granted, its tokens sealed
--                        (internal/secretbox), how it stands, when it last worked and its last test. Disconnecting
--                        clears its tokens and leaves a tombstone (deleted_at), so an app that syncs connections sees
--                        it go.
--   connection_requests  a connect flow waiting for the provider to send the person back: the state's and the
--                        browser binding's hashes, the PKCE verifier sealed, for 10 minutes.
--   activity             what each connection did lately (a test, a sync, an import): when, what, how it ended, in
--                        our words, never what the other side sent. The newest 50 a connection, from 30 days.
--   cursors              where each of a connection's streams stands at the other side: its sync token.
--   links                the external IDs: which of our records is which of theirs, on a connection's stream, with
--                        the version each side had when we last wrote, so a change we wrote never echoes back.
--   busy_times           when a member is busy by their connected calendar: the times alone, never a title.
--   calendar_entries     what apps put on a member's calendar (a booking assigned to them): written out to each of
--                        their connected calendars.
--
-- Records apps sync (connections, busy times, calendar entries) carry a version, bumped on every change and checked
-- by If-Match; a tombstone (deleted_at) when removed; and changed_xid, the transaction that last changed them, which
-- their changes feed reads in order up to the oldest transaction still running, so a change committing late is never
-- skipped (docs/engineering/connectors.md#the-changes-feed).
CREATE TABLE connectors.connections (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  connector text NOT NULL,
  -- The member it belongs to, for a member's own (their calendar); null for the workspace's.
  user_id uuid,
  connected_by uuid NOT NULL,
  account_id text NOT NULL,
  account_email text NOT NULL DEFAULT '',
  scopes text[] NOT NULL DEFAULT '{}',
  status text NOT NULL DEFAULT 'active',
  sealed_access_token bytea,
  access_token_expires_at timestamptz,
  sealed_refresh_token bytea,
  last_success_at timestamptz,
  last_synced_at timestamptz,
  last_error text,
  last_error_at timestamptz,
  last_test jsonb,
  last_tested_at timestamptz,
  version bigint NOT NULL DEFAULT 1,
  changed_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  CONSTRAINT connections_pkey PRIMARY KEY (id),
  CONSTRAINT connections_connector_check CHECK (connector ~ '^[a-z0-9-]{1,40}$'),
  CONSTRAINT connections_status_check CHECK (status IN ('active', 'reauthorize')),
  CONSTRAINT connections_account_check CHECK (char_length(account_id) BETWEEN 1 AND 255
    AND char_length(account_email) <= 320),
  CONSTRAINT connections_last_error_check CHECK (char_length(last_error) <= 500),
  -- A tombstone keeps no tokens.
  CONSTRAINT connections_tombstone_check CHECK (deleted_at IS NULL
    OR (sealed_access_token IS NULL AND sealed_refresh_token IS NULL))
);

CREATE UNIQUE INDEX connections_tenant_id_id_key ON connectors.connections (tenant_id, id);
-- One live connection to an account, a connector and an owner.
CREATE UNIQUE INDEX connections_tenant_id_account_key ON connectors.connections
  (tenant_id, connector, COALESCE(user_id, '00000000-0000-0000-0000-000000000000'::uuid), account_id)
  WHERE deleted_at IS NULL;
CREATE INDEX connections_tenant_id_user_id_idx ON connectors.connections (tenant_id, user_id) WHERE deleted_at IS NULL;
CREATE INDEX connections_tenant_id_changed_idx ON connectors.connections (tenant_id, changed_xid, id);

CREATE TABLE connectors.connection_requests (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  -- The connection it makes, or reconnects: the caller's own ID for it, or one made for them.
  connection_id uuid NOT NULL,
  connector text NOT NULL,
  user_id uuid NOT NULL,
  personal boolean NOT NULL,
  state_hash bytea NOT NULL,
  binding_hash bytea NOT NULL,
  sealed_verifier bytea NOT NULL,
  return_to text NOT NULL,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT connection_requests_pkey PRIMARY KEY (id),
  CONSTRAINT connection_requests_hashes_check CHECK (octet_length(state_hash) = 32 AND octet_length(binding_hash) = 32),
  CONSTRAINT connection_requests_return_to_check CHECK (return_to LIKE '/%' AND char_length(return_to) <= 500)
);

CREATE UNIQUE INDEX connection_requests_tenant_id_state_hash_key ON connectors.connection_requests (tenant_id, state_hash);
CREATE INDEX connection_requests_tenant_id_expires_at_idx ON connectors.connection_requests (tenant_id, expires_at);

CREATE TABLE connectors.activity (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  connection_id uuid NOT NULL,
  at timestamptz NOT NULL DEFAULT now(),
  kind text NOT NULL,
  outcome text NOT NULL,
  summary text NOT NULL,
  duration_ms integer NOT NULL DEFAULT 0,
  by_user uuid,
  CONSTRAINT activity_pkey PRIMARY KEY (id),
  CONSTRAINT activity_connection_fkey FOREIGN KEY (tenant_id, connection_id)
    REFERENCES connectors.connections (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT activity_kind_check CHECK (kind IN ('connect', 'test', 'sync', 'push', 'import', 'disconnect')),
  CONSTRAINT activity_outcome_check CHECK (outcome IN ('succeeded', 'failed')),
  CONSTRAINT activity_summary_check CHECK (char_length(summary) <= 500)
);

CREATE INDEX activity_tenant_id_connection_id_id_idx ON connectors.activity (tenant_id, connection_id, id DESC);

CREATE TABLE connectors.cursors (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  connection_id uuid NOT NULL,
  stream text NOT NULL,
  cursor text NOT NULL,
  -- When the stream last read everything again from the start, which it does weekly, and when its window moves.
  full_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT cursors_pkey PRIMARY KEY (tenant_id, connection_id, stream),
  CONSTRAINT cursors_connection_fkey FOREIGN KEY (tenant_id, connection_id)
    REFERENCES connectors.connections (tenant_id, id) ON DELETE CASCADE
);

CREATE TABLE connectors.links (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  connection_id uuid NOT NULL,
  stream text NOT NULL,
  local_id uuid NOT NULL,
  external_id text NOT NULL,
  -- What each side's version was when we last wrote it: theirs (an etag) and ours (the record's version). A change
  -- arriving at the version we wrote is our own coming back.
  external_version text NOT NULL DEFAULT '',
  local_version bigint NOT NULL,
  -- A digest of the fields as we last wrote them out, so a change that only touched what we don't map is no change.
  digest bytea NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT links_pkey PRIMARY KEY (tenant_id, connection_id, stream, local_id),
  CONSTRAINT links_connection_fkey FOREIGN KEY (tenant_id, connection_id)
    REFERENCES connectors.connections (tenant_id, id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX links_tenant_id_external_id_key ON connectors.links (tenant_id, connection_id, stream, external_id);
CREATE INDEX links_tenant_id_local_id_idx ON connectors.links (tenant_id, local_id);

CREATE TABLE connectors.busy_times (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  connection_id uuid NOT NULL,
  user_id uuid NOT NULL,
  external_id text NOT NULL,
  start_at timestamptz NOT NULL,
  end_at timestamptz NOT NULL,
  -- test marks one read from a test provider: made up, never a real person's time.
  test boolean NOT NULL DEFAULT false,
  version bigint NOT NULL DEFAULT 1,
  changed_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  CONSTRAINT busy_times_pkey PRIMARY KEY (id),
  CONSTRAINT busy_times_connection_fkey FOREIGN KEY (tenant_id, connection_id)
    REFERENCES connectors.connections (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT busy_times_range_check CHECK (end_at > start_at)
);

CREATE UNIQUE INDEX busy_times_tenant_id_external_id_key ON connectors.busy_times (tenant_id, connection_id, external_id);
CREATE INDEX busy_times_tenant_id_user_id_start_at_idx ON connectors.busy_times (tenant_id, user_id, start_at)
  WHERE deleted_at IS NULL;
CREATE INDEX busy_times_tenant_id_changed_idx ON connectors.busy_times (tenant_id, changed_xid, id);

CREATE TABLE connectors.calendar_entries (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  user_id uuid NOT NULL,
  -- The app it's from, by its namespace (scheduling), and what it is there, by the app's own ID for it.
  source text NOT NULL,
  source_id text NOT NULL,
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  location text NOT NULL DEFAULT '',
  start_at timestamptz NOT NULL,
  end_at timestamptz NOT NULL,
  version bigint NOT NULL DEFAULT 1,
  changed_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  CONSTRAINT calendar_entries_pkey PRIMARY KEY (id),
  CONSTRAINT calendar_entries_range_check CHECK (end_at > start_at),
  CONSTRAINT calendar_entries_source_check CHECK (source ~ '^[a-z][a-z0-9-]{0,39}$'
    AND char_length(source_id) BETWEEN 1 AND 200),
  CONSTRAINT calendar_entries_text_check CHECK (char_length(title) BETWEEN 1 AND 200
    AND char_length(description) <= 4000 AND char_length(location) <= 500)
);

CREATE UNIQUE INDEX calendar_entries_tenant_id_id_key ON connectors.calendar_entries (tenant_id, id);
CREATE UNIQUE INDEX calendar_entries_tenant_id_source_key ON connectors.calendar_entries (tenant_id, source, source_id);
CREATE INDEX calendar_entries_tenant_id_user_id_start_at_idx ON connectors.calendar_entries (tenant_id, user_id, start_at)
  WHERE deleted_at IS NULL;
CREATE INDEX calendar_entries_tenant_id_changed_idx ON connectors.calendar_entries (tenant_id, changed_xid, id);

-- Every change to a synced record stamps the transaction making it, for the changes feed.
-- +goose StatementBegin
CREATE FUNCTION connectors.stamp_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.changed_xid := pg_current_xact_id();
  NEW.updated_at := now();
  RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER stamp_change BEFORE UPDATE ON connectors.connections
  FOR EACH ROW EXECUTE FUNCTION connectors.stamp_change();
CREATE TRIGGER stamp_change BEFORE UPDATE ON connectors.busy_times
  FOR EACH ROW EXECUTE FUNCTION connectors.stamp_change();
CREATE TRIGGER stamp_change BEFORE UPDATE ON connectors.calendar_entries
  FOR EACH ROW EXECUTE FUNCTION connectors.stamp_change();

CREATE TABLE connectors.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON connectors.idempotency_keys (tenant_id, created_at);

ALTER TABLE connectors.connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE connectors.connections FORCE ROW LEVEL SECURITY;
ALTER TABLE connectors.connection_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE connectors.connection_requests FORCE ROW LEVEL SECURITY;
ALTER TABLE connectors.activity ENABLE ROW LEVEL SECURITY;
ALTER TABLE connectors.activity FORCE ROW LEVEL SECURITY;
ALTER TABLE connectors.cursors ENABLE ROW LEVEL SECURITY;
ALTER TABLE connectors.cursors FORCE ROW LEVEL SECURITY;
ALTER TABLE connectors.links ENABLE ROW LEVEL SECURITY;
ALTER TABLE connectors.links FORCE ROW LEVEL SECURITY;
ALTER TABLE connectors.busy_times ENABLE ROW LEVEL SECURITY;
ALTER TABLE connectors.busy_times FORCE ROW LEVEL SECURITY;
ALTER TABLE connectors.calendar_entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE connectors.calendar_entries FORCE ROW LEVEL SECURITY;
ALTER TABLE connectors.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE connectors.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON connectors.connections
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON connectors.connection_requests
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON connectors.activity
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON connectors.cursors
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON connectors.links
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON connectors.busy_times
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON connectors.calendar_entries
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
CREATE POLICY tenant_isolation ON connectors.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 20261210190401_calendar_notifications.sql.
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
