-- The rest of an acceptance's evidence (docs/compliance/electronic-signatures#what-the-evidence-holds in the owner's
-- playbook), each written once, never changed: the triggers refuse every update, and only a workspace's purge
-- removes them.
--
-- consents: consent to electronic records, as its own record, given on the quote's link before the acceptance that
-- relies on it, in the same transaction: whose it is (the quote's customer, or its contact), the version and the very
-- text shown (the seller's name in it), the channel it was demonstrated on, the server's time, the address and the
-- browser. An acceptance names the consent it relied on.
--
-- documents: the quote as its customer saw it, rendered to a file kept write-once in Files, and the same with their
-- signature, each with its SHA-256: rendered by a job after acceptance from the quote, which can't change once sent,
-- and only once the JSON it renders hashes to the acceptance's document_sha256.

-- +goose Up
CREATE TABLE quotes.consents (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  -- The quote whose link it was given on.
  quote_id uuid NOT NULL,
  -- Whose: the quote's customer, or the contact it's for. Bare IDs, the Customers' and Contacts' records.
  customer_id uuid,
  contact_id uuid,
  version text NOT NULL,
  text text NOT NULL,
  -- Where it was shown and agreed to: the quote's link, opened in the customer's browser.
  channel text NOT NULL,
  ip_address inet,
  -- Where the address is, approximately, from the API's GeoIP database when it was given (internal/geoip).
  ip_country text,
  ip_region text,
  ip_city text,
  user_agent text NOT NULL DEFAULT '',
  given_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT consents_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT consents_quote_id_fkey FOREIGN KEY (tenant_id, quote_id) REFERENCES quotes.quotes (tenant_id, id),
  CONSTRAINT consents_version_check CHECK (char_length(version) BETWEEN 1 AND 40),
  CONSTRAINT consents_text_check CHECK (char_length(text) BETWEEN 1 AND 4000),
  CONSTRAINT consents_channel_check CHECK (channel IN ('quote_link')),
  CONSTRAINT consents_ip_country_check CHECK (ip_country ~ '^[A-Z]{2}$'),
  CONSTRAINT consents_ip_region_check CHECK (char_length(ip_region) <= 200),
  CONSTRAINT consents_ip_city_check CHECK (char_length(ip_city) <= 200),
  CONSTRAINT consents_user_agent_check CHECK (char_length(user_agent) <= 500)
);

CREATE INDEX consents_tenant_id_quote_id_idx ON quotes.consents (tenant_id, quote_id);
CREATE INDEX consents_tenant_id_customer_id_given_at_idx ON quotes.consents (tenant_id, customer_id, given_at)
  WHERE customer_id IS NOT NULL;
CREATE INDEX consents_tenant_id_contact_id_given_at_idx ON quotes.consents (tenant_id, contact_id, given_at)
  WHERE contact_id IS NOT NULL;

ALTER TABLE quotes.consents ENABLE ROW LEVEL SECURITY;
ALTER TABLE quotes.consents FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON quotes.consents
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TRIGGER consents_written_once BEFORE UPDATE ON quotes.consents
  FOR EACH ROW EXECUTE FUNCTION quotes.written_once();

-- Null for an acceptance made before consents were their own record. The key is checked on every row written from
-- here; it isn't validated over the rows before it, which have none, as validating reads every acceptance under
-- row-level security, with no tenant to read as.
ALTER TABLE quotes.acceptances ADD COLUMN consent_id uuid;
ALTER TABLE quotes.acceptances ADD CONSTRAINT acceptances_consent_id_fkey FOREIGN KEY (tenant_id, consent_id)
  REFERENCES quotes.consents (tenant_id, id) NOT VALID;

CREATE INDEX acceptances_tenant_id_consent_id_idx ON quotes.acceptances (tenant_id, consent_id)
  WHERE consent_id IS NOT NULL;

CREATE TABLE quotes.documents (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  acceptance_id uuid NOT NULL,
  quote_id uuid NOT NULL,
  -- The template it was rendered with, and its format.
  template_version text NOT NULL,
  content_type text NOT NULL,
  -- The quote as it was shown, before signing, and as signed: Files' write-once files, by ID, and their SHA-256.
  presented_file_id uuid NOT NULL,
  presented_sha256 bytea NOT NULL,
  signed_file_id uuid NOT NULL,
  signed_sha256 bytea NOT NULL,
  kept_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT documents_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT documents_acceptance_id_fkey FOREIGN KEY (tenant_id, acceptance_id)
    REFERENCES quotes.acceptances (tenant_id, id),
  CONSTRAINT documents_quote_id_fkey FOREIGN KEY (tenant_id, quote_id) REFERENCES quotes.quotes (tenant_id, id),
  CONSTRAINT documents_template_version_check CHECK (char_length(template_version) BETWEEN 1 AND 40),
  CONSTRAINT documents_content_type_check CHECK (char_length(content_type) BETWEEN 3 AND 255),
  CONSTRAINT documents_presented_sha256_check CHECK (octet_length(presented_sha256) = 32),
  CONSTRAINT documents_signed_sha256_check CHECK (octet_length(signed_sha256) = 32)
);

CREATE UNIQUE INDEX documents_tenant_id_acceptance_id_idx ON quotes.documents (tenant_id, acceptance_id);
CREATE INDEX documents_tenant_id_quote_id_idx ON quotes.documents (tenant_id, quote_id);

ALTER TABLE quotes.documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE quotes.documents FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON quotes.documents
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TRIGGER documents_written_once BEFORE UPDATE ON quotes.documents
  FOR EACH ROW EXECUTE FUNCTION quotes.written_once();

-- +goose Down
DROP TABLE quotes.documents;
DROP INDEX quotes.acceptances_tenant_id_consent_id_idx;
ALTER TABLE quotes.acceptances DROP CONSTRAINT acceptances_consent_id_fkey;
ALTER TABLE quotes.acceptances DROP COLUMN consent_id;
DROP TABLE quotes.consents;
