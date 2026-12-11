-- Payments: a workspace's account at a payment provider, its customers' payment methods on file, the payments taken
-- from them and the refunds given back (docs/engineering/payments.md). Card and bank details never reach us: a payment
-- method is the provider's token, its brand, last four digits and expiry, collected in the provider's hosted fields.
--
-- Every table is the tenant's: tenant_id leads every index, and row-level security is enabled and forced. The one
-- exception to asking by tenant is the provider's events: their address names an account
-- (/payment-events/{paymentAccountId}), and a transaction naming it (app.payment_account) sees that one account's row,
-- to check the event's signature with its secret and find its workspace, and nothing else.
--
-- Payments and refunds are records of money that moved: their amounts are never changed, only their status, along
-- the transitions the code allows (guarded in each UPDATE), each recorded in payment_transitions.

-- +goose Up

-- The transaction's tenant; null when it names an account instead; an error with neither.
-- +goose StatementBegin
CREATE FUNCTION payments.current_tenant() RETURNS uuid
LANGUAGE plpgsql STABLE AS $$
BEGIN
  IF coalesce(current_setting('app.tenant_id', true), '') <> '' THEN
    RETURN current_setting('app.tenant_id')::uuid;
  END IF;
  IF coalesce(current_setting('app.payment_account', true), '') <> '' THEN
    RETURN NULL; -- a provider's event: the account policy decides
  END IF;
  RAISE EXCEPTION 'no tenant set: query in database.InTenant'
    USING ERRCODE = 'insufficient_privilege';
END
$$;
-- +goose StatementEnd

-- The workspace's account at its payment provider: one at a time. Its secret key and webhook signing secret are
-- sealed (internal/secretbox), bound to the workspace and the account, and never shown again; secret_key_hint is its
-- last four characters, to tell two apart. Test mode only, until live payments are turned on.
CREATE TABLE payments.accounts (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  provider text NOT NULL,
  mode text NOT NULL DEFAULT 'test',
  publishable_key text NOT NULL DEFAULT '',
  sealed_secret_key bytea,
  secret_key_hint text NOT NULL DEFAULT '',
  sealed_webhook_secret bytea NOT NULL,
  -- The last Test, step by step, and when one last passed.
  last_test jsonb,
  tested_at timestamptz,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  deleted_at timestamptz,
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT accounts_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT accounts_provider_check CHECK (provider IN ('stripe', 'test')),
  CONSTRAINT accounts_mode_check CHECK (mode IN ('test')),
  CONSTRAINT accounts_publishable_key_check CHECK (char_length(publishable_key) <= 255),
  CONSTRAINT accounts_secret_key_hint_check CHECK (char_length(secret_key_hint) <= 8),
  CONSTRAINT accounts_version_check CHECK (version >= 1)
);

CREATE UNIQUE INDEX accounts_tenant_id_live_idx ON payments.accounts (tenant_id) WHERE deleted_at IS NULL;
CREATE INDEX accounts_tenant_id_change_xid_idx ON payments.accounts (tenant_id, change_xid, id);

ALTER TABLE payments.accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments.accounts FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON payments.accounts
  USING (tenant_id = payments.current_tenant())
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- The account the transaction names (app.payment_account): where its provider's events are sent.
CREATE POLICY provider_event ON payments.accounts FOR SELECT
  USING (id = NULLIF(current_setting('app.payment_account', true), '')::uuid);

-- Each of the workspace's customers as the provider knows them: made the first time a method is added for one.
CREATE TABLE payments.provider_customers (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  account_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  provider_ref text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT provider_customers_pkey PRIMARY KEY (tenant_id, account_id, customer_id),
  CONSTRAINT provider_customers_account_fkey FOREIGN KEY (tenant_id, account_id) REFERENCES payments.accounts (tenant_id, id),
  CONSTRAINT provider_customers_ref_check CHECK (char_length(provider_ref) BETWEEN 1 AND 255)
);

ALTER TABLE payments.provider_customers ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments.provider_customers FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON payments.provider_customers
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A payment method being added for a customer: the provider's setup, which its hosted fields complete in the
-- browser. Its client secret is the provider's to give again, never kept here.
CREATE TABLE payments.setups (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  account_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  provider_ref text NOT NULL,
  status text NOT NULL DEFAULT 'open',
  method_id uuid,
  make_default boolean NOT NULL DEFAULT true,
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz,
  CONSTRAINT setups_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT setups_account_fkey FOREIGN KEY (tenant_id, account_id) REFERENCES payments.accounts (tenant_id, id),
  CONSTRAINT setups_status_check CHECK (status IN ('open', 'completed')),
  CONSTRAINT setups_ref_check CHECK (char_length(provider_ref) BETWEEN 1 AND 255)
);

CREATE UNIQUE INDEX setups_tenant_id_provider_ref_idx ON payments.setups (tenant_id, account_id, provider_ref);

ALTER TABLE payments.setups ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments.setups FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON payments.setups
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A customer's payment methods on file: the provider's token and what's shown of it. One per customer is the default,
-- which autopay charges.
CREATE TABLE payments.methods (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  account_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  provider_ref text NOT NULL,
  kind text NOT NULL,
  brand text NOT NULL DEFAULT '',
  last4 text NOT NULL DEFAULT '',
  exp_month integer,
  exp_year integer,
  bank_name text NOT NULL DEFAULT '',
  is_default boolean NOT NULL DEFAULT false,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  deleted_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT methods_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT methods_account_fkey FOREIGN KEY (tenant_id, account_id) REFERENCES payments.accounts (tenant_id, id),
  CONSTRAINT methods_kind_check CHECK (kind IN ('card', 'bank')),
  CONSTRAINT methods_last4_check CHECK (last4 ~ '^[0-9]{0,4}$'),
  CONSTRAINT methods_brand_check CHECK (char_length(brand) <= 40 AND char_length(bank_name) <= 100),
  CONSTRAINT methods_exp_check CHECK ((exp_month IS NULL OR exp_month BETWEEN 1 AND 12)
    AND (exp_year IS NULL OR exp_year BETWEEN 2000 AND 2200)),
  CONSTRAINT methods_ref_check CHECK (char_length(provider_ref) BETWEEN 1 AND 255)
);

CREATE UNIQUE INDEX methods_tenant_id_provider_ref_idx ON payments.methods (tenant_id, account_id, provider_ref)
  WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX methods_tenant_id_default_idx ON payments.methods (tenant_id, customer_id)
  WHERE is_default AND deleted_at IS NULL;
CREATE INDEX methods_tenant_id_customer_id_idx ON payments.methods (tenant_id, customer_id, created_at)
  WHERE deleted_at IS NULL;
CREATE INDEX methods_tenant_id_change_xid_idx ON payments.methods (tenant_id, change_xid, id);

ALTER TABLE payments.methods ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments.methods FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON payments.methods
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Payments taken from a customer's method. Recorded before the provider is asked (pending), with the key the request
-- carries, so a payment whose answer was lost is asked about again with the same key, never taken twice. processing
-- is a provider's yes that hasn't settled (a bank debit); succeeded and failed are final.
CREATE TABLE payments.payments (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  account_id uuid NOT NULL,
  customer_id uuid NOT NULL,
  method_id uuid NOT NULL,
  amount bigint NOT NULL,
  currency char(3) NOT NULL,
  status text NOT NULL DEFAULT 'pending',
  -- Why it failed, in the provider's code and our class of it: soft may succeed if tried again, hard won't.
  failure_code text,
  decline text,
  provider_ref text,
  description text NOT NULL DEFAULT '',
  -- What it pays for, in its caller's words: an invoice's typed ID.
  reference text NOT NULL DEFAULT '',
  -- The caller's key: one payment per key, however often it's asked for.
  key text NOT NULL,
  amount_refunded bigint NOT NULL DEFAULT 0,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  settled_at timestamptz,
  CONSTRAINT payments_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT payments_account_fkey FOREIGN KEY (tenant_id, account_id) REFERENCES payments.accounts (tenant_id, id),
  CONSTRAINT payments_method_fkey FOREIGN KEY (tenant_id, method_id) REFERENCES payments.methods (tenant_id, id),
  CONSTRAINT payments_amount_check CHECK (amount > 0 AND amount_refunded BETWEEN 0 AND amount),
  CONSTRAINT payments_currency_check CHECK (currency ~ '^[A-Z]{3}$'),
  CONSTRAINT payments_status_check CHECK (status IN ('pending', 'processing', 'succeeded', 'failed')),
  CONSTRAINT payments_decline_check CHECK (decline IN ('soft', 'hard')),
  CONSTRAINT payments_failure_code_check CHECK (char_length(failure_code) <= 100),
  CONSTRAINT payments_description_check CHECK (char_length(description) <= 500),
  CONSTRAINT payments_reference_check CHECK (char_length(reference) <= 100),
  CONSTRAINT payments_key_check CHECK (char_length(key) BETWEEN 1 AND 255)
);

CREATE UNIQUE INDEX payments_tenant_id_key_idx ON payments.payments (tenant_id, key);
CREATE UNIQUE INDEX payments_tenant_id_provider_ref_idx ON payments.payments (tenant_id, account_id, provider_ref)
  WHERE provider_ref IS NOT NULL;
CREATE INDEX payments_tenant_id_created_at_idx ON payments.payments (tenant_id, created_at DESC, id DESC);
CREATE INDEX payments_tenant_id_customer_id_idx ON payments.payments (tenant_id, customer_id, created_at DESC);
CREATE INDEX payments_tenant_id_change_xid_idx ON payments.payments (tenant_id, change_xid, id);

ALTER TABLE payments.payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments.payments FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON payments.payments
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Every status a payment has been through, appended and never changed: what moved it, and when.
CREATE TABLE payments.payment_transitions (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  payment_id uuid NOT NULL,
  from_status text,
  to_status text NOT NULL,
  -- request, provider (its event, by ID) or check (asked of the provider again).
  source text NOT NULL,
  provider_event text,
  at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT payment_transitions_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT payment_transitions_payment_fkey FOREIGN KEY (tenant_id, payment_id) REFERENCES payments.payments (tenant_id, id),
  CONSTRAINT payment_transitions_source_check CHECK (source IN ('request', 'provider', 'check'))
);

CREATE INDEX payment_transitions_tenant_id_payment_id_idx ON payments.payment_transitions (tenant_id, payment_id, at);

ALTER TABLE payments.payment_transitions ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments.payment_transitions FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON payments.payment_transitions
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Money given back on a payment: an object of its own, never a change to the payment's amount.
CREATE TABLE payments.refunds (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  payment_id uuid NOT NULL,
  amount bigint NOT NULL,
  currency char(3) NOT NULL,
  status text NOT NULL DEFAULT 'pending',
  reason text NOT NULL DEFAULT '',
  provider_ref text,
  key text NOT NULL,
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT refunds_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT refunds_payment_fkey FOREIGN KEY (tenant_id, payment_id) REFERENCES payments.payments (tenant_id, id),
  CONSTRAINT refunds_amount_check CHECK (amount > 0),
  CONSTRAINT refunds_status_check CHECK (status IN ('pending', 'succeeded', 'failed')),
  CONSTRAINT refunds_reason_check CHECK (char_length(reason) <= 500),
  CONSTRAINT refunds_key_check CHECK (char_length(key) BETWEEN 1 AND 255)
);

CREATE UNIQUE INDEX refunds_tenant_id_key_idx ON payments.refunds (tenant_id, key);
CREATE INDEX refunds_tenant_id_payment_id_idx ON payments.refunds (tenant_id, payment_id, created_at);

ALTER TABLE payments.refunds ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments.refunds FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON payments.refunds
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- The provider's events taken, by its ID for each: the same event again is answered and does nothing.
CREATE TABLE payments.provider_events (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  account_id uuid NOT NULL,
  event_id text NOT NULL,
  kind text NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT provider_events_pkey PRIMARY KEY (tenant_id, account_id, event_id),
  CONSTRAINT provider_events_event_id_check CHECK (char_length(event_id) BETWEEN 1 AND 255)
);

ALTER TABLE payments.provider_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments.provider_events FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON payments.provider_events
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Idempotency keys (internal/idempotency), as every service whose writes are a tenant's keeps them.
CREATE TABLE payments.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON payments.idempotency_keys (tenant_id, created_at);

ALTER TABLE payments.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON payments.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
