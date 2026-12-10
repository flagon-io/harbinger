-- A workspace's usage ledger: what each meter counted, one row an event, our own count and the source of truth for
-- what a month comes to (docs/engineering/billing.md#the-usage-ledger). Append-only: a row is never changed or
-- removed by the code. Each carries the identifier its recorder gave it, unique in its workspace and meter, so a retry
-- never counts twice. The workspace's own rows, under row-level security like every tenant-owned table's.

-- +goose Up
CREATE TABLE billing.usage_events (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  -- The catalog's meter (internal/entitlements): requests, email, and the rest.
  meter text NOT NULL,
  -- The recorder's identifier for the event: the same one again is the same event, counted once.
  key text NOT NULL,
  -- How much, in the meter's raw measure (requests, emails, US dollars of model cost), exact.
  quantity numeric NOT NULL,
  -- When it happened, by the recorder's clock: which month it counts in.
  occurred_at timestamptz NOT NULL,
  recorded_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT usage_events_pkey PRIMARY KEY (tenant_id, meter, key),
  CONSTRAINT usage_events_meter_check CHECK (meter ~ '^[a-z_]{1,40}$'),
  CONSTRAINT usage_events_key_check CHECK (length(key) BETWEEN 1 AND 200),
  CONSTRAINT usage_events_quantity_check CHECK (quantity >= 0)
);

-- A month's usage, meter by meter.
CREATE INDEX usage_events_period ON billing.usage_events (tenant_id, occurred_at, meter);

ALTER TABLE billing.usage_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE billing.usage_events FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON billing.usage_events
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE billing.usage_events;
