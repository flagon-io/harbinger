-- A workspace's account with the payment provider: its customer there, and the payment method on file, shown by its
-- brand and last four digits, never more. The workspace's own row, under row-level security like every tenant-owned
-- table's, one at most for each.

-- +goose Up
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

-- +goose Down
DROP TABLE billing.accounts;
