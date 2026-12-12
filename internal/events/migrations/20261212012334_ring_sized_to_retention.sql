-- The log's ring sized to what it keeps (docs/engineering/events.md#the-log): 8 daily partitions, the 7 days of
-- events.Retention and today, where it had 32. Each partition is a table and two indexes in every producer's schema,
-- and every read of the log plans across all of them: 24 a producer that held nothing retention keeps made a small
-- database's catalog too big to stay cached.
--
-- In one transaction, as the relay's worker: what's past retention goes, as the relay's sweep would have taken it,
-- its newest position the horizon; what's left in partitions 8 to 31 moves to partition day % 8, which no day still
-- kept shares with another (8 days kept, 8 partitions); those partitions are dropped. An event within retention
-- keeps its position, so every follower's cursor and the horizon mean what they meant.
--
-- Beside the code before it, until its machines are replaced: that relay writes day % 32, which on 24 days in 32 is a
-- partition gone, and its sweep looks for partitions gone, so its transaction fails and the events wait in the event
-- outbox, committed, for this code's relay to number them. Nothing is lost or reordered: only relayed late.

-- +goose Up
-- +goose StatementBegin
DO $do$
DECLARE
  today  integer := floor(extract(epoch FROM now()) / 86400)::int;
  -- events.Retention, in days: a day before this one is past it.
  oldest integer := today - 7;
  gone   bigint;
  part   text;
BEGIN
  -- The relay's way past row-level security, for this transaction alone.
  PERFORM set_config('app.worker', current_schema(), true);
  -- Nothing relays, reads or sweeps the log until this commits.
  EXECUTE format('LOCK TABLE %I.events IN ACCESS EXCLUSIVE MODE', current_schema());

  EXECUTE format('WITH gone AS (DELETE FROM %I.events WHERE day < $1 RETURNING position) '
    'SELECT max(position) FROM gone', current_schema()) INTO gone USING oldest;
  IF gone IS NOT NULL THEN
    EXECUTE format('UPDATE %I.event_horizon SET position = greatest(position, $1), swept_at = now()', current_schema())
      USING gone;
  END IF;

  -- A partition r under 8 holds days where day % 32 = r, so day % 8 = r: it already fits the smaller ring.
  EXECUTE format('ALTER TABLE %I.events DROP CONSTRAINT events_ring_check', current_schema());
  FOR r IN 8..31 LOOP
    EXECUTE format('ALTER TABLE %I.events DETACH PARTITION %I.%I', current_schema(), current_schema(),
      'events_' || lpad(r::text, 2, '0'));
  END LOOP;
  EXECUTE format('ALTER TABLE %I.events ADD CONSTRAINT events_ring_check CHECK (ring = day %% 8)', current_schema());
  FOR r IN 8..31 LOOP
    part := 'events_' || lpad(r::text, 2, '0');
    EXECUTE format($sql$
      INSERT INTO %1$I.events (position, day, ring, tenant_id, id, type, version, subject, subject_id,
        subject_version, subjects, actor, data, occurred_at, request_id, traceparent)
      SELECT position, day, day %% 8, tenant_id, id, type, version, subject, subject_id, subject_version, subjects,
        actor, data, occurred_at, request_id, traceparent
      FROM %1$I.%2$I
      $sql$, current_schema(), part);
    EXECUTE format('DROP TABLE %I.%I', current_schema(), part);
  END LOOP;

  -- As the log's first migration made it, for the smaller ring.
  EXECUTE format($fn$
    CREATE OR REPLACE FUNCTION %1$I.empty_event_partition(ring integer) RETURNS void
    LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog AS $body$
    BEGIN
      IF current_setting('app.worker', true) IS DISTINCT FROM %2$L THEN
        RAISE EXCEPTION 'only the relay empties the log' USING ERRCODE = '42501';
      END IF;
      IF ring IS NULL OR ring < 0 OR ring > 7 THEN
        RAISE EXCEPTION 'no partition %%s in the ring', ring USING ERRCODE = '22023';
      END IF;
      EXECUTE format('TRUNCATE %%I.%%I', %2$L, 'events_' || lpad(ring::text, 2, '0'));
    END
    $body$
    $fn$, current_schema(), current_schema());
END
$do$;
-- +goose StatementEnd
