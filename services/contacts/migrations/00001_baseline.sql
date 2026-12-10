-- The contacts service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 00001_contacts.sql.
-- Contacts: everyone a business talks to, people and organizations (docs/product/core-and-apps.md#foundation-apps).
-- A contact's own fields are typed columns; custom values will ride in custom_fields, by key, once objects and fields
-- defines them (docs/engineering/objects-and-fields.md#where-values-live). Every row is offline-ready
-- (docs/engineering/architecture.md#offline-ready-writes): the ID may be the client's, version bumps with each change,
-- a delete is a tombstone (deleted_at), and change_xid, the transaction that last wrote the row, orders the changes
-- feed. Emails and phones are rows of their own, in the contact's order, the first the primary.
CREATE TABLE contacts.contacts (
  id uuid NOT NULL,
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  kind text NOT NULL,
  name text NOT NULL,
  title text,
  organization_id uuid,
  website text,
  owner_id uuid,
  custom_fields jsonb NOT NULL DEFAULT '{}',
  version integer NOT NULL DEFAULT 1,
  -- A SHA-256 of the create's request, so a create retried with the same client-made ID is told apart from another.
  create_digest bytea NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  created_by uuid,
  updated_by uuid,
  deleted_at timestamptz,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT contacts_pkey PRIMARY KEY (id),
  CONSTRAINT contacts_kind_check CHECK (kind IN ('person', 'organization')),
  CONSTRAINT contacts_name_check CHECK (char_length(name) BETWEEN 1 AND 200),
  CONSTRAINT contacts_title_check CHECK (title IS NULL OR (kind = 'person' AND char_length(title) BETWEEN 1 AND 200)),
  CONSTRAINT contacts_website_check CHECK (website IS NULL OR (kind = 'organization' AND char_length(website) BETWEEN 1 AND 2048)),
  CONSTRAINT contacts_organization_check CHECK (organization_id IS NULL OR kind = 'person'),
  CONSTRAINT contacts_custom_fields_check CHECK (jsonb_typeof(custom_fields) = 'object' AND pg_column_size(custom_fields) <= 262144),
  CONSTRAINT contacts_version_check CHECK (version >= 1)
);

-- The list, by name; an organization's people; the changes feed.
CREATE INDEX contacts_tenant_id_name_idx ON contacts.contacts (tenant_id, lower(name), id) WHERE deleted_at IS NULL;
CREATE INDEX contacts_tenant_id_organization_id_idx ON contacts.contacts (tenant_id, organization_id)
  WHERE organization_id IS NOT NULL;
CREATE INDEX contacts_tenant_id_change_xid_idx ON contacts.contacts (tenant_id, change_xid, id);

ALTER TABLE contacts.contacts ENABLE ROW LEVEL SECURITY;
ALTER TABLE contacts.contacts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contacts.contacts
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TABLE contacts.contact_emails (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  contact_id uuid NOT NULL,
  position smallint NOT NULL,
  address text NOT NULL,
  label text,
  CONSTRAINT contact_emails_pkey PRIMARY KEY (tenant_id, contact_id, position),
  CONSTRAINT contact_emails_contact_id_fkey FOREIGN KEY (contact_id) REFERENCES contacts.contacts (id) ON DELETE CASCADE,
  CONSTRAINT contact_emails_address_check CHECK (char_length(address) BETWEEN 3 AND 254),
  CONSTRAINT contact_emails_label_check CHECK (label IS NULL OR char_length(label) BETWEEN 1 AND 40)
);
CREATE INDEX contact_emails_tenant_id_address_idx ON contacts.contact_emails (tenant_id, lower(address));

ALTER TABLE contacts.contact_emails ENABLE ROW LEVEL SECURITY;
ALTER TABLE contacts.contact_emails FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contacts.contact_emails
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

CREATE TABLE contacts.contact_phones (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  contact_id uuid NOT NULL,
  position smallint NOT NULL,
  number text NOT NULL,
  label text,
  CONSTRAINT contact_phones_pkey PRIMARY KEY (tenant_id, contact_id, position),
  CONSTRAINT contact_phones_contact_id_fkey FOREIGN KEY (contact_id) REFERENCES contacts.contacts (id) ON DELETE CASCADE,
  CONSTRAINT contact_phones_number_check CHECK (number ~ '^\+[1-9][0-9]{6,14}$'),
  CONSTRAINT contact_phones_label_check CHECK (label IS NULL OR char_length(label) BETWEEN 1 AND 40)
);
CREATE INDEX contact_phones_tenant_id_number_idx ON contacts.contact_phones (tenant_id, number);

ALTER TABLE contacts.contact_phones ENABLE ROW LEVEL SECURITY;
ALTER TABLE contacts.contact_phones FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contacts.contact_phones
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Idempotency keys (internal/idempotency), the tenant's, as services/example's.
CREATE TABLE contacts.idempotency_keys (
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
CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON contacts.idempotency_keys (tenant_id, created_at);

ALTER TABLE contacts.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE contacts.idempotency_keys FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contacts.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 00002_ids_in_their_workspace.sql.
-- A contact's ID is unique in its workspace, as every other tenant-owned row's is, rather than across them: a client
-- names the ID of what it creates (offline, or an import keeping its source's), and an ID another workspace holds is
-- then no concern of this one's, and never told. The primary key leads with the workspace, and emails and phones
-- reference their contact by both. A workspace's export reads its contacts organizations first, so an import makes
-- each before the people in it.
--
-- Checking the new keys reads every workspace's rows, which row-level security forced on the owner would refuse: it's
-- lifted for this migration's statements alone, as for any migration that reads across workspaces.
ALTER TABLE contacts.contacts NO FORCE ROW LEVEL SECURITY;
ALTER TABLE contacts.contact_emails NO FORCE ROW LEVEL SECURITY;
ALTER TABLE contacts.contact_phones NO FORCE ROW LEVEL SECURITY;
ALTER TABLE contacts.contact_emails DROP CONSTRAINT contact_emails_contact_id_fkey;
ALTER TABLE contacts.contact_phones DROP CONSTRAINT contact_phones_contact_id_fkey;
ALTER TABLE contacts.contacts DROP CONSTRAINT contacts_pkey;
ALTER TABLE contacts.contacts ADD CONSTRAINT contacts_pkey PRIMARY KEY (tenant_id, id);
ALTER TABLE contacts.contact_emails ADD CONSTRAINT contact_emails_contact_id_fkey
  FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts.contacts (tenant_id, id) ON DELETE CASCADE;
ALTER TABLE contacts.contact_phones ADD CONSTRAINT contact_phones_contact_id_fkey
  FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts.contacts (tenant_id, id) ON DELETE CASCADE;
CREATE INDEX contacts_tenant_id_kind_id_idx ON contacts.contacts (tenant_id, kind, id) WHERE deleted_at IS NULL;
ALTER TABLE contacts.contacts FORCE ROW LEVEL SECURITY;
ALTER TABLE contacts.contact_emails FORCE ROW LEVEL SECURITY;
ALTER TABLE contacts.contact_phones FORCE ROW LEVEL SECURITY;
