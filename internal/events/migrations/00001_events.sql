-- +goose Up

-- A service's events (docs/engineering/events.md#events), in its own schema: the event outbox each change writes its
-- events to, in its own transaction; the log the relay moves them to, numbered, where followers read them; and the
-- log's head and horizon.

-- The event outbox: a short queue, each row an event recorded and not yet relayed.
CREATE TABLE event_outbox (
  seq             bigint GENERATED ALWAYS AS IDENTITY,
  tenant_id       uuid DEFAULT nullif(current_setting('app.tenant_id', true), '')::uuid,
  id              uuid NOT NULL,
  type            text NOT NULL,
  version         integer NOT NULL,
  subject         text NOT NULL,
  subject_id      uuid NOT NULL,
  subject_version bigint NOT NULL,
  subjects        jsonb NOT NULL,
  actor           jsonb NOT NULL,
  data            jsonb NOT NULL,
  occurred_at     timestamptz NOT NULL DEFAULT now(),
  request_id      text NOT NULL DEFAULT '',
  traceparent     text,
  CONSTRAINT event_outbox_pkey PRIMARY KEY (seq),
  CONSTRAINT event_outbox_version_check CHECK (version > 0),
  CONSTRAINT event_outbox_subject_version_check CHECK (subject_version > 0)
);

-- The log: a ring of 32 partitions, one a day, made once, so the app role never changes a table. Only the relay writes
-- it, and nothing changes a row once written.
CREATE TABLE events (
  position        bigint NOT NULL,
  day             integer NOT NULL,
  ring            smallint NOT NULL,
  tenant_id       uuid,
  id              uuid NOT NULL,
  type            text NOT NULL,
  version         integer NOT NULL,
  subject         text NOT NULL,
  subject_id      uuid NOT NULL,
  subject_version bigint NOT NULL,
  subjects        jsonb NOT NULL,
  actor           jsonb NOT NULL,
  data            jsonb NOT NULL,
  occurred_at     timestamptz NOT NULL,
  request_id      text NOT NULL,
  traceparent     text,
  CONSTRAINT events_ring_check CHECK (ring = day % 32)
) PARTITION BY LIST (ring);

-- Each subject's version: the number of events recorded about it. Recording one locks its row, so a subject's events
-- are numbered, and reach the outbox, in the order their changes committed; kept after the subject is gone, so one
-- made again goes on from where it was.
CREATE TABLE event_subject_versions (
  tenant_id  uuid DEFAULT nullif(current_setting('app.tenant_id', true), '')::uuid,
  subject    text NOT NULL,
  subject_id uuid NOT NULL,
  version    bigint NOT NULL,
  CONSTRAINT event_subject_versions_version_check CHECK (version > 0)
);
CREATE UNIQUE INDEX event_subject_versions_tenant_id_subject_id_subject_key
  ON event_subject_versions (tenant_id, subject_id, subject) NULLS NOT DISTINCT;
ALTER TABLE event_subject_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE event_subject_versions FORCE ROW LEVEL SECURITY;
-- A workspace's own, or none's: never the worker's way across workspaces, which nothing here needs.
CREATE POLICY tenant ON event_subject_versions
  USING (CASE
    WHEN tenant_id IS NULL THEN nullif(current_setting('app.tenant_id', true), '') IS NULL
    ELSE tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
  END)
  WITH CHECK (CASE
    WHEN tenant_id IS NULL THEN nullif(current_setting('app.tenant_id', true), '') IS NULL
    ELSE tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
  END);

-- The newest position given out, and the newest one truncated past retention: each one row.
CREATE TABLE event_head (
  only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row),
  position bigint NOT NULL
);
INSERT INTO event_head (position) VALUES (0);
CREATE TABLE event_horizon (
  only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row),
  position bigint NOT NULL,
  swept_at timestamptz NOT NULL
);
INSERT INTO event_horizon (position, swept_at) VALUES (0, now());

ALTER TABLE event_outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE event_outbox FORCE ROW LEVEL SECURITY;
ALTER TABLE events ENABLE ROW LEVEL SECURITY;
ALTER TABLE events FORCE ROW LEVEL SECURITY;

-- The partitions, each with its indexes, row-level security and the platform tables' policy. The relay's retention
-- empties one with TRUNCATE through empty_event_partition, below: the app role is granted nothing (on Fly it's a
-- Managed Postgres Writer, which no one may grant to).
-- +goose StatementBegin
DO $do$
DECLARE
  rule text := format($rule$(CASE
    WHEN current_setting('app.worker', true) = %L THEN true
    WHEN tenant_id IS NULL THEN nullif(current_setting('app.tenant_id', true), '') IS NULL
    ELSE tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
  END)$rule$, current_schema());
  part text;
BEGIN
  EXECUTE format('CREATE POLICY platform ON %I.event_outbox USING %s WITH CHECK %s', current_schema(), rule, rule);
  EXECUTE format('CREATE POLICY platform ON %I.events USING %s WITH CHECK %s', current_schema(), rule, rule);
  FOR r IN 0..31 LOOP
    part := format('events_%s', lpad(r::text, 2, '0'));
    EXECUTE format('CREATE TABLE %I.%I PARTITION OF %I.events FOR VALUES IN (%s)', current_schema(), part,
      current_schema(), r);
    EXECUTE format('CREATE UNIQUE INDEX %I ON %I.%I (position)', part || '_position_key', current_schema(), part);
    EXECUTE format('CREATE INDEX %I ON %I.%I (tenant_id, position)', part || '_tenant_id_position_idx',
      current_schema(), part);
    EXECUTE format('ALTER TABLE %I.%I ENABLE ROW LEVEL SECURITY', current_schema(), part);
    EXECUTE format('ALTER TABLE %I.%I FORCE ROW LEVEL SECURITY', current_schema(), part);
    EXECUTE format('CREATE POLICY platform ON %I.%I USING %s WITH CHECK %s', current_schema(), part, rule, rule);
  END LOOP;
  -- Runs as its owner, the migrations' role, so it may TRUNCATE; anyone may call it (a function's default), and it
  -- refuses all but this schema's worker (database.AsWorker), and any partition but the ring's.
  EXECUTE format($fn$
    CREATE FUNCTION %1$I.empty_event_partition(ring integer) RETURNS void
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $body$
    BEGIN
      IF current_setting('app.worker', true) IS DISTINCT FROM %2$L THEN
        RAISE EXCEPTION 'only the relay empties the log' USING ERRCODE = '42501';
      END IF;
      IF ring IS NULL OR ring < 0 OR ring > 31 THEN
        RAISE EXCEPTION 'no partition %%s in the ring', ring USING ERRCODE = '22023';
      END IF;
      EXECUTE format('TRUNCATE %%I.%%I', %2$L, 'events_' || lpad(ring::text, 2, '0'));
    END
    $body$
    $fn$, current_schema(), current_schema());
END
$do$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION empty_event_partition(integer);
DROP TABLE events;
DROP TABLE event_outbox;
DROP TABLE event_subject_versions;
DROP TABLE event_head;
DROP TABLE event_horizon;
