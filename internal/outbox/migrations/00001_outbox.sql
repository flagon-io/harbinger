-- A service's outbox (internal/outbox, docs/engineering/events.md#the-outbox), in the service's own schema: this file
-- runs in each schema that keeps one, with that schema as its search path, so the table goes wherever the service's
-- data goes.
--
-- A message is a side effect of a change, written in the change's transaction: an email to send, a call to another
-- service. It's delivered right after the commit (the fast path), or by the sweep, under a lease (its ID in lease, its
-- end in leased_until), and deleted once delivered. One that keeps failing is failed, one past its not_after
-- abandoned: each keeps its kind, key, attempts and last error for 30 days, its payload cleared at once. A key keeps
-- one pending message per workspace, kind and key.
--
-- Its rows are a workspace's (tenant_id), or the service's own (null): under row-level security, enabled and forced,
-- with the platform tables' policy (database.WorkerTables), so a transaction in a workspace sees only that workspace's
-- messages, one in none only the service's own, and the service's worker (database.AsWorker) every one.

-- +goose Up
CREATE TABLE outbox (
  tenant_id uuid DEFAULT nullif(current_setting('app.tenant_id', true), '')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  kind text NOT NULL,
  key text,
  payload jsonb,
  state text NOT NULL DEFAULT 'pending',
  attempts integer NOT NULL DEFAULT 0,
  due_at timestamptz NOT NULL DEFAULT now(),
  lease uuid,
  leased_until timestamptz,
  not_after timestamptz,
  last_error text,
  request_id text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  settled_at timestamptz,
  CONSTRAINT outbox_pkey PRIMARY KEY (id),
  CONSTRAINT outbox_kind_check CHECK (kind ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$'),
  CONSTRAINT outbox_key_check CHECK (char_length(key) BETWEEN 1 AND 200),
  CONSTRAINT outbox_state_check CHECK (state IN ('pending', 'failed', 'abandoned')),
  CONSTRAINT outbox_payload_check CHECK ((state = 'pending') = (payload IS NOT NULL)),
  CONSTRAINT outbox_settled_check CHECK ((state = 'pending') = (settled_at IS NULL)),
  CONSTRAINT outbox_lease_check CHECK ((lease IS NULL) = (leased_until IS NULL)),
  CONSTRAINT outbox_attempts_check CHECK (attempts >= 0),
  CONSTRAINT outbox_last_error_check CHECK (char_length(last_error) <= 1000),
  CONSTRAINT outbox_request_id_check CHECK (char_length(request_id) <= 200)
);

-- One pending message per workspace (or none), kind and key: what Drop and replacing find.
CREATE UNIQUE INDEX outbox_tenant_id_kind_key_key ON outbox (tenant_id, kind, key) NULLS NOT DISTINCT
  WHERE state = 'pending' AND key IS NOT NULL;
-- The sweep: pending and due, the longest due first.
CREATE INDEX outbox_due_at_idx ON outbox (due_at) WHERE state = 'pending';
-- Deleting failed and abandoned messages once they're past keeping; a workspace's, as it's purged.
CREATE INDEX outbox_tenant_id_settled_at_idx ON outbox (tenant_id, settled_at) WHERE state <> 'pending';

ALTER TABLE outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE outbox FORCE ROW LEVEL SECURITY;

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
  EXECUTE format('CREATE POLICY platform ON %I.outbox USING %s WITH CHECK %s', current_schema(), rule, rule);
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE outbox;
