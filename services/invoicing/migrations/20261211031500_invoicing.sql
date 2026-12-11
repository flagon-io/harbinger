-- Invoicing: a workspace's invoices to its customers, their lines and taxes, the payments applied to them, the credit
-- notes that revise them, each customer's autopay choice, the workspace's settings and its tax rates
-- (services/invoicing/README.md).
--
-- Every table is the tenant's: tenant_id leads every index, and row-level security is enabled and forced.
--
-- An invoice is a draft until it's issued, and only a draft changes: once issued its lines, taxes and total are fixed,
-- and it's revised only by a credit note, its own record. Payments applied and credit notes are append-only: never
-- changed, never deleted. An invoice's amount_paid and amount_credited are their sums, kept with them in the same
-- transaction, so a balance is read without adding anything up.

-- +goose Up

CREATE TABLE invoicing.settings (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  number_prefix text NOT NULL DEFAULT 'INV-',
  net_days integer NOT NULL DEFAULT 30,
  -- Autopay's retries after a soft decline: days after each failed attempt.
  autopay_retry_days integer[] NOT NULL DEFAULT '{3,7,14}',
  late_fee_kind text NOT NULL DEFAULT 'none',
  late_fee_amount bigint NOT NULL DEFAULT 0,
  late_fee_percent text NOT NULL DEFAULT '0',
  late_fee_after_days integer NOT NULL DEFAULT 30,
  bill_agreements boolean NOT NULL DEFAULT false,
  version integer NOT NULL DEFAULT 1,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT settings_pkey PRIMARY KEY (tenant_id),
  CONSTRAINT settings_net_days_check CHECK (net_days BETWEEN 0 AND 365),
  CONSTRAINT settings_late_fee_kind_check CHECK (late_fee_kind IN ('none', 'flat', 'percent')),
  CONSTRAINT settings_late_fee_amount_check CHECK (late_fee_amount >= 0),
  CONSTRAINT settings_late_fee_after_days_check CHECK (late_fee_after_days BETWEEN 1 AND 365),
  CONSTRAINT settings_retry_days_check CHECK (cardinality(autopay_retry_days) <= 10)
);

ALTER TABLE invoicing.settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoicing.settings FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON invoicing.settings
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Tax rates by place and tax code: the workspace's own rate table, Harbinger's tax provider. A tax code of '' is any
-- code's; a region of '' is the whole country's. No rate for a place is "not registered" there: no tax.
CREATE TABLE invoicing.tax_rates (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  country text NOT NULL,
  region text NOT NULL DEFAULT '',
  tax_code text NOT NULL DEFAULT '',
  percent text NOT NULL,
  label text NOT NULL DEFAULT '',
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  created_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  CONSTRAINT tax_rates_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT tax_rates_country_check CHECK (country ~ '^[A-Z]{2}$'),
  CONSTRAINT tax_rates_percent_check CHECK (percent ~ '^[0-9]{1,3}(\.[0-9]{1,6})?$')
);

CREATE UNIQUE INDEX tax_rates_tenant_id_place_idx ON invoicing.tax_rates (tenant_id, country, region, tax_code)
  WHERE deleted_at IS NULL;
CREATE INDEX tax_rates_tenant_id_change_xid_idx ON invoicing.tax_rates (tenant_id, change_xid, id);

ALTER TABLE invoicing.tax_rates ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoicing.tax_rates FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON invoicing.tax_rates
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TABLE invoicing.invoices (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  number text,
  status text NOT NULL DEFAULT 'draft',
  customer_id uuid NOT NULL,
  customer_name text NOT NULL,
  place_id uuid,
  -- Where the work was done, as the tax was worked out for it: country, region, postal code and one line.
  place jsonb,
  currency char(3) NOT NULL,
  tax_behavior text NOT NULL DEFAULT 'exclusive',
  -- What made it: by hand, or from a job, a visit, an agreement's period, or a late fee on another invoice.
  source_kind text NOT NULL DEFAULT 'manual',
  source_key text,
  memo text NOT NULL DEFAULT '',
  issued_on date,
  due_on date,
  subtotal bigint NOT NULL DEFAULT 0,
  tax_total bigint NOT NULL DEFAULT 0,
  total bigint NOT NULL DEFAULT 0,
  amount_paid bigint NOT NULL DEFAULT 0,
  amount_credited bigint NOT NULL DEFAULT 0,
  -- Autopay on this invoice: off; scheduled (an attempt due at autopay_next_at); processing (a bank debit on its way);
  -- succeeded; or stopped (a hard decline, retries spent, or nothing to charge).
  autopay_status text NOT NULL DEFAULT 'off',
  autopay_attempts integer NOT NULL DEFAULT 0,
  autopay_next_at timestamptz,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  paid_at timestamptz,
  voided_at timestamptz,
  deleted_at timestamptz,
  CONSTRAINT invoices_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT invoices_status_check CHECK (status IN ('draft', 'open', 'paid', 'void', 'uncollectible')),
  CONSTRAINT invoices_tax_behavior_check CHECK (tax_behavior IN ('exclusive', 'inclusive')),
  CONSTRAINT invoices_source_kind_check CHECK (source_kind IN ('manual', 'job', 'visit', 'agreement', 'late_fee')),
  CONSTRAINT invoices_autopay_status_check CHECK (autopay_status IN ('off', 'scheduled', 'processing', 'succeeded',
    'stopped')),
  CONSTRAINT invoices_paid_check CHECK (amount_paid >= 0 AND amount_credited >= 0),
  CONSTRAINT invoices_number_check CHECK ((number IS NULL) = (status = 'draft')),
  CONSTRAINT invoices_deleted_check CHECK (deleted_at IS NULL OR status = 'draft')
);

CREATE UNIQUE INDEX invoices_tenant_id_number_idx ON invoicing.invoices (tenant_id, number) WHERE number IS NOT NULL;
-- One live invoice for each thing billed: a job, a visit, an agreement's period, an invoice's late fee.
CREATE UNIQUE INDEX invoices_tenant_id_source_idx ON invoicing.invoices (tenant_id, source_kind, source_key)
  WHERE source_key IS NOT NULL AND deleted_at IS NULL AND status <> 'void';
CREATE INDEX invoices_tenant_id_created_at_idx ON invoicing.invoices (tenant_id, created_at, id);
CREATE INDEX invoices_tenant_id_customer_id_idx ON invoicing.invoices (tenant_id, customer_id, status);
CREATE INDEX invoices_tenant_id_due_on_idx ON invoicing.invoices (tenant_id, due_on) WHERE status = 'open';
CREATE INDEX invoices_tenant_id_change_xid_idx ON invoicing.invoices (tenant_id, change_xid, id);

ALTER TABLE invoicing.invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoicing.invoices FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON invoicing.invoices
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- An invoice's lines: a catalog item's, written out; free text; or a late fee. The tax is the line's own, rounded half
-- to even, at the rate answered for it, with why.
CREATE TABLE invoicing.invoice_lines (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  invoice_id uuid NOT NULL,
  position integer NOT NULL,
  kind text NOT NULL,
  item_id uuid,
  description text NOT NULL,
  quantity text NOT NULL,
  unit text NOT NULL DEFAULT 'each',
  unit_price text NOT NULL,
  amount bigint NOT NULL,
  tax_code text NOT NULL DEFAULT '',
  tax_percent text,
  tax_reason text NOT NULL,
  taxable bigint NOT NULL,
  tax bigint NOT NULL,
  CONSTRAINT invoice_lines_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT invoice_lines_invoice_fkey FOREIGN KEY (tenant_id, invoice_id)
    REFERENCES invoicing.invoices (tenant_id, id),
  CONSTRAINT invoice_lines_kind_check CHECK (kind IN ('item', 'free', 'late_fee'))
);

CREATE INDEX invoice_lines_tenant_id_invoice_id_idx ON invoicing.invoice_lines (tenant_id, invoice_id, position);

ALTER TABLE invoicing.invoice_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoicing.invoice_lines FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON invoicing.invoice_lines
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Payments applied to an invoice, append-only: one recorded by hand (cash, a check), or one taken through payments.
CREATE TABLE invoicing.invoice_payments (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  invoice_id uuid NOT NULL,
  amount bigint NOT NULL,
  method text NOT NULL,
  payment_id uuid,
  reference text NOT NULL DEFAULT '',
  received_on date NOT NULL,
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT invoice_payments_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT invoice_payments_invoice_fkey FOREIGN KEY (tenant_id, invoice_id)
    REFERENCES invoicing.invoices (tenant_id, id),
  CONSTRAINT invoice_payments_amount_check CHECK (amount > 0),
  CONSTRAINT invoice_payments_method_check CHECK (method IN ('card', 'bank', 'cash', 'check', 'other'))
);

CREATE INDEX invoice_payments_tenant_id_invoice_id_idx ON invoicing.invoice_payments (tenant_id, invoice_id,
  created_at);
-- A payment taken through payments is applied once.
CREATE UNIQUE INDEX invoice_payments_tenant_id_payment_id_idx ON invoicing.invoice_payments (tenant_id, payment_id)
  WHERE payment_id IS NOT NULL;

ALTER TABLE invoicing.invoice_payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoicing.invoice_payments FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON invoicing.invoice_payments
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Credit notes, append-only: an issued invoice revised, each line credited with its tax at the invoice's own rate.
CREATE TABLE invoicing.credit_notes (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  invoice_id uuid NOT NULL,
  number text NOT NULL,
  reason text NOT NULL DEFAULT '',
  subtotal bigint NOT NULL,
  tax_total bigint NOT NULL,
  total bigint NOT NULL,
  lines jsonb NOT NULL,
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT credit_notes_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT credit_notes_invoice_fkey FOREIGN KEY (tenant_id, invoice_id)
    REFERENCES invoicing.invoices (tenant_id, id),
  CONSTRAINT credit_notes_total_check CHECK (total > 0)
);

CREATE UNIQUE INDEX credit_notes_tenant_id_number_idx ON invoicing.credit_notes (tenant_id, number);
CREATE INDEX credit_notes_tenant_id_invoice_id_idx ON invoicing.credit_notes (tenant_id, invoice_id, created_at);

ALTER TABLE invoicing.credit_notes ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoicing.credit_notes FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON invoicing.credit_notes
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Each charge of an invoice through payments: autopay's attempts and those asked for by hand, append-only but for
-- the outcome, which settles once.
CREATE TABLE invoicing.charge_attempts (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  invoice_id uuid NOT NULL,
  key text NOT NULL,
  autopay boolean NOT NULL,
  payment_id uuid,
  status text NOT NULL,
  failure_code text,
  decline text,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT charge_attempts_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT charge_attempts_invoice_fkey FOREIGN KEY (tenant_id, invoice_id)
    REFERENCES invoicing.invoices (tenant_id, id),
  CONSTRAINT charge_attempts_status_check CHECK (status IN ('pending', 'processing', 'succeeded', 'failed'))
);

CREATE UNIQUE INDEX charge_attempts_tenant_id_key_idx ON invoicing.charge_attempts (tenant_id, key);
CREATE INDEX charge_attempts_tenant_id_invoice_id_idx ON invoicing.charge_attempts (tenant_id, invoice_id,
  created_at);

ALTER TABLE invoicing.charge_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoicing.charge_attempts FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON invoicing.charge_attempts
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Each customer's billing choices: autopay, charging their default method when an invoice is issued.
CREATE TABLE invoicing.customer_billing (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  customer_id uuid NOT NULL,
  autopay boolean NOT NULL DEFAULT false,
  version integer NOT NULL DEFAULT 1,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT customer_billing_pkey PRIMARY KEY (tenant_id, customer_id)
);

ALTER TABLE invoicing.customer_billing ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoicing.customer_billing FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON invoicing.customer_billing
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TABLE invoicing.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON invoicing.idempotency_keys (tenant_id, created_at);

ALTER TABLE invoicing.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoicing.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON invoicing.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
