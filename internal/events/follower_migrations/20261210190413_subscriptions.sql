-- +goose Up

-- A follower's side (docs/engineering/events.md#subscriptions), in its own schema: each subscription's cursor and
-- lease, by partition, and the events it parked.

-- A subscription's place in its producer's log: the last position applied, moved only in the transaction that applied
-- what's before it, and only by the replica holding its lease.
CREATE TABLE event_subscriptions (
  name          text NOT NULL,
  partition     smallint NOT NULL DEFAULT 0,
  source        text NOT NULL,
  position      bigint NOT NULL,
  state         text NOT NULL DEFAULT 'running',
  halted_reason text,
  leased_by     text,
  leased_until  timestamptz,
  updated_at    timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT event_subscriptions_pkey PRIMARY KEY (name, partition),
  CONSTRAINT event_subscriptions_state_check CHECK (state IN ('starting', 'running', 'halted')),
  CONSTRAINT event_subscriptions_position_check CHECK (position >= 0)
);

-- The events a subscription's handler kept failing on, set aside so the rest flow, until an operator replays or
-- discards each.
CREATE TABLE event_dead_letters (
  tenant_id     uuid,
  id            uuid NOT NULL DEFAULT uuidv7(),
  subscription  text NOT NULL,
  partition     smallint NOT NULL,
  event         jsonb NOT NULL,
  error         text NOT NULL,
  attempts      integer NOT NULL,
  parked_at     timestamptz NOT NULL DEFAULT now(),
  resolved_at   timestamptz,
  resolution    text,
  resolved_by   text,
  CONSTRAINT event_dead_letters_pkey PRIMARY KEY (id),
  CONSTRAINT event_dead_letters_resolution_check CHECK (resolution IN ('replayed', 'discarded')),
  CONSTRAINT event_dead_letters_resolved_check CHECK ((resolved_at IS NULL) = (resolution IS NULL))
);
CREATE INDEX event_dead_letters_tenant_id_parked_at_idx ON event_dead_letters (tenant_id, parked_at);
CREATE INDEX event_dead_letters_subscription_parked_at_idx ON event_dead_letters (subscription, parked_at)
  WHERE resolved_at IS NULL;

ALTER TABLE event_dead_letters ENABLE ROW LEVEL SECURITY;
ALTER TABLE event_dead_letters FORCE ROW LEVEL SECURITY;

-- The platform tables' policy (database.WorkerTables), with this schema's name as its worker's.
-- +goose StatementBegin
DO $$
DECLARE
  rule text := format($rule$(CASE
    WHEN current_setting('app.worker', true) = %L THEN true
    WHEN tenant_id IS NULL THEN nullif(current_setting('app.tenant_id', true), '') IS NULL
    ELSE tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
  END)$rule$, current_schema());
BEGIN
  EXECUTE format('CREATE POLICY platform ON %I.event_dead_letters USING %s WITH CHECK %s', current_schema(), rule,
    rule);
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE event_dead_letters;
DROP TABLE event_subscriptions;
