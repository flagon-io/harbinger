-- Quotes: priced offers to a customer (or a contact, before they're one) at a place, from the catalog, sent by a link
-- for the customer to accept and sign, or decline. A quote is one revision of its number: changing a sent quote makes
-- the next revision, a quote of its own (supersedes_id), and sending that one supersedes the last. The number is taken
-- when a quote is first sent, gapless per workspace (internal/sequence), never at draft, and every revision and a
-- voided quote keep theirs (docs/building-blocks/generated-documents#numbering in the owner's playbook).
--
-- The customer and the place are Customers', the contact Contacts', each line's item the Catalog's: each a reference,
-- never a foreign key, with what the quote must keep as it was offered (the customer's name, the address, each line's
-- name and price) copied when it's set. Accepting makes the agreement (Agreements') and the job (Field service's)
-- through their clients, with IDs taken here at acceptance, so making them again is safe.
--
-- Every row follows offline-ready writes (docs/engineering/architecture.md#offline-ready-writes): the ID may be the
-- client's, version bumps with each change, a delete is a tombstone, and change_xid orders the changes feed.

-- +goose Up
CREATE TABLE quotes.quotes (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  -- Q-0001, from the first send on; null while a first draft. A revision keeps its number.
  number text,
  revision integer NOT NULL DEFAULT 1,
  supersedes_id uuid,
  title text NOT NULL,
  status text NOT NULL DEFAULT 'draft',
  -- Who it's for: Customers' customer, or Contacts' contact, and its name as it stood when set.
  customer_id uuid,
  contact_id uuid,
  customer_name text NOT NULL,
  -- Where: one of the customer's places, or an address given for a contact; null for neither.
  place_id uuid,
  place_label text NOT NULL DEFAULT '',
  address jsonb,
  longitude double precision,
  latitude double precision,
  -- The zone its dates are read in: expires_on is the last day it may be accepted, there.
  zone text NOT NULL,
  currency char(3) NOT NULL,
  expires_on date NOT NULL,
  -- The instant it expires: the end of expires_on in zone, worked out in Go when it's set.
  expires_at timestamptz NOT NULL,
  message text NOT NULL DEFAULT '',
  -- Sending: the SHA-256 of the link's token (the token is never kept), when, to whom, by whom, and the seller's
  -- name as the customer sees it.
  link_hash bytea,
  sent_at timestamptz,
  sent_to text NOT NULL DEFAULT '',
  sent_by uuid,
  seller_name text NOT NULL DEFAULT '',
  -- The customer's answer, or the quote's end.
  decided_at timestamptz,
  decline_reason text NOT NULL DEFAULT '',
  void_reason text NOT NULL DEFAULT '',
  -- What accepting makes: the job for its one-time lines (Field service's, when installed), and how making it all went.
  job_id uuid,
  fulfilment text,
  fulfilment_error text NOT NULL DEFAULT '',
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  deleted_at timestamptz,
  create_digest bytea,
  created_by uuid,
  updated_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT quotes_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT quotes_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
  CONSTRAINT quotes_status_check CHECK (status IN ('draft', 'sent', 'accepted', 'declined', 'void', 'superseded')),
  CONSTRAINT quotes_customer_name_check CHECK (char_length(customer_name) BETWEEN 1 AND 300),
  CONSTRAINT quotes_place_label_check CHECK (char_length(place_label) <= 200),
  CONSTRAINT quotes_address_check CHECK (address IS NULL OR jsonb_typeof(address) = 'object'),
  CONSTRAINT quotes_message_check CHECK (char_length(message) <= 5000),
  CONSTRAINT quotes_currency_check CHECK (currency ~ '^[A-Z]{3}$'),
  CONSTRAINT quotes_revision_check CHECK (revision >= 1),
  CONSTRAINT quotes_fulfilment_check CHECK (fulfilment IS NULL OR fulfilment IN ('pending', 'done', 'failed')),
  CONSTRAINT quotes_version_check CHECK (version >= 1)
);

CREATE INDEX quotes_tenant_id_created_at_idx ON quotes.quotes (tenant_id, created_at DESC, id DESC)
  WHERE deleted_at IS NULL;
CREATE INDEX quotes_tenant_id_customer_id_idx ON quotes.quotes (tenant_id, customer_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX quotes_tenant_id_number_revision_idx ON quotes.quotes (tenant_id, number, revision)
  WHERE number IS NOT NULL AND deleted_at IS NULL;
CREATE UNIQUE INDEX quotes_tenant_id_link_hash_idx ON quotes.quotes (tenant_id, link_hash) WHERE link_hash IS NOT NULL;
-- A quote has at most one next revision.
CREATE UNIQUE INDEX quotes_tenant_id_supersedes_id_idx ON quotes.quotes (tenant_id, supersedes_id)
  WHERE supersedes_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX quotes_tenant_id_change_xid_idx ON quotes.quotes (tenant_id, change_xid, id);

ALTER TABLE quotes.quotes ENABLE ROW LEVEL SECURITY;
ALTER TABLE quotes.quotes FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON quotes.quotes
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A quote's lines: what it offers, from the catalog, each priced when it's set and kept at that price. A one-time line
-- is work done once; a recurring one is a plan, with its recurrence, what its amount is the price of (each visit, or
-- a period), and an optional first visit at a price of its own.
CREATE TABLE quotes.lines (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  quote_id uuid NOT NULL,
  position integer NOT NULL,
  item_id uuid NOT NULL,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  kind text NOT NULL,
  billing text NOT NULL,
  -- The quantity, an exact decimal, in the price's unit, and the price per unit as quoted (internal/money's Rate).
  quantity numeric(30, 12) NOT NULL,
  unit text NOT NULL,
  unit_price_amount numeric(30, 12) NOT NULL,
  currency char(3) NOT NULL,
  tax_behavior text NOT NULL,
  tax_code text NOT NULL,
  duration bigint,
  -- A recurring line's plan: its rule (internal/recurrence), what its amount is the price of, and its first visit.
  recurrence jsonb,
  per text,
  initial_local timestamp,
  initial_amount bigint,
  -- The agreement accepting it makes, its ID taken at acceptance.
  agreement_id uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT lines_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT lines_quote_id_fkey FOREIGN KEY (tenant_id, quote_id) REFERENCES quotes.quotes (tenant_id, id),
  CONSTRAINT lines_name_check CHECK (char_length(name) BETWEEN 1 AND 200),
  CONSTRAINT lines_description_check CHECK (char_length(description) <= 1000),
  CONSTRAINT lines_billing_check CHECK (billing IN ('one_time', 'recurring')),
  CONSTRAINT lines_quantity_check CHECK (quantity > 0),
  CONSTRAINT lines_unit_price_amount_check CHECK (unit_price_amount >= 0),
  CONSTRAINT lines_initial_amount_check CHECK (initial_amount IS NULL OR initial_amount >= 0),
  CONSTRAINT lines_plan_check CHECK ((billing = 'recurring') = (recurrence IS NOT NULL AND per IS NOT NULL)),
  CONSTRAINT lines_per_check CHECK (per IS NULL OR per IN ('visit', 'P1M', 'P3M', 'P6M', 'P1Y'))
);

CREATE INDEX lines_tenant_id_quote_id_idx ON quotes.lines (tenant_id, quote_id, position);

ALTER TABLE quotes.lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE quotes.lines FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON quotes.lines
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A customer's acceptance, as evidence (docs/compliance/electronic-signatures#what-the-evidence-holds in the owner's
-- playbook): the name they typed and the signature they drew, the consent text's version they agreed to, the SHA-256
-- of the quote as it was shown to them, and the server's time, the address it came from and the browser. Written once,
-- never changed: a trigger refuses every update. A deleted workspace's purge deletes it with the rest.
CREATE TABLE quotes.acceptances (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  quote_id uuid NOT NULL,
  signed_name text NOT NULL,
  -- The drawn signature, as a PNG's data URL.
  signature text NOT NULL,
  consent_version text NOT NULL,
  document_sha256 bytea NOT NULL,
  ip_address inet,
  user_agent text NOT NULL DEFAULT '',
  accepted_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT acceptances_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT acceptances_signed_name_check CHECK (char_length(signed_name) BETWEEN 1 AND 200),
  CONSTRAINT acceptances_signature_check CHECK (char_length(signature) <= 300000),
  CONSTRAINT acceptances_user_agent_check CHECK (char_length(user_agent) <= 500),
  CONSTRAINT acceptances_document_sha256_check CHECK (octet_length(document_sha256) = 32)
);

CREATE UNIQUE INDEX acceptances_tenant_id_quote_id_idx ON quotes.acceptances (tenant_id, quote_id);

ALTER TABLE quotes.acceptances ENABLE ROW LEVEL SECURITY;
ALTER TABLE quotes.acceptances FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON quotes.acceptances
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose StatementBegin
CREATE FUNCTION quotes.written_once() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION '% is written once, never changed', TG_TABLE_NAME;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER acceptances_written_once BEFORE UPDATE ON quotes.acceptances
  FOR EACH ROW EXECUTE FUNCTION quotes.written_once();

-- Idempotency keys (internal/idempotency), as every service keeps them: a tenant's, isolated as its rows are.
CREATE TABLE quotes.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON quotes.idempotency_keys (tenant_id, created_at);

ALTER TABLE quotes.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE quotes.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON quotes.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE quotes.idempotency_keys;
DROP TABLE quotes.acceptances;
DROP FUNCTION quotes.written_once();
DROP TABLE quotes.lines;
DROP TABLE quotes.quotes;
