-- The billing service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 00001_accounts.sql.
-- A workspace's account with the payment provider: its customer there, and the payment method on file, shown by its
-- brand and last four digits, never more. The workspace's own row, under row-level security like every tenant-owned
-- table's, one at most for each.
CREATE TABLE billing.accounts (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  customer_id text NOT NULL,
  payment_method_id text,
  card_brand text,
  card_last4 text,
  -- When the provider made the setup that put the latest payment method on file, by the provider's clock: an event
  -- about an older setup, late or replayed, is never believed over it. Kept when the method comes off.
  payment_method_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT accounts_pkey PRIMARY KEY (tenant_id),
  CONSTRAINT accounts_card_last4_check CHECK (card_last4 ~ '^[0-9]{4}$')
);

ALTER TABLE billing.accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE billing.accounts FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON billing.accounts
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 00002_usage.sql.
-- A workspace's usage ledger: what each meter counted, one row an event, our own count and the source of truth for
-- what a month comes to (docs/engineering/billing.md#the-usage-ledger). Append-only: a row is never changed or
-- removed by the code. Each carries the identifier its recorder gave it, unique in its workspace and meter, so a retry
-- never counts twice. The workspace's own rows, under row-level security like every tenant-owned table's.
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

-- From 00003_retention.sql.
-- Retention (internal/retention, docs/engineering/compliance.md#retention-and-legal-hold): a workspace's usage events
-- are removed once they're past their time (retention.UsageEvents: kept for the tax records' minimum, from the latest
-- a return they support may be filed) by a daily job of its own, billing.retention, in the service's queue
-- (billing.jobs, which internal/jobs' migrations make before this one), which asks tenants for the workspace's legal
-- holds first and removes nothing one covers. Recording usage makes the job (usage.go); for every workspace with usage
-- already, here. Its first turn is a random time in the next day, and the runner spreads its turns after that.
--
-- Expand only: jobs nothing before this one runs.
-- Every workspace with usage already, read as the owner past row-level security for this statement alone: the policy
-- is forced again before the transaction ends.
ALTER TABLE billing.usage_events NO FORCE ROW LEVEL SECURITY;
INSERT INTO billing.jobs (kind, key, payload, every, run_at)
SELECT DISTINCT ON (u.tenant_id) 'billing.retention', u.tenant_id::text,
       jsonb_build_object('workspace_id', u.tenant_id), interval '1 day', now() + random() * interval '1 day'
FROM billing.usage_events u
ON CONFLICT (kind, key) WHERE key IS NOT NULL AND status IN ('queued', 'running') DO NOTHING;
ALTER TABLE billing.usage_events FORCE ROW LEVEL SECURITY;
