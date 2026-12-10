-- A contact's ID is unique in its workspace, as every other tenant-owned row's is, rather than across them: a client
-- names the ID of what it creates (offline, or an import keeping its source's), and an ID another workspace holds is
-- then no concern of this one's, and never told. The primary key leads with the workspace, and emails and phones
-- reference their contact by both. A workspace's export reads its contacts organizations first, so an import makes
-- each before the people in it.
--
-- Checking the new keys reads every workspace's rows, which row-level security forced on the owner would refuse: it's
-- lifted for this migration's statements alone, as for any migration that reads across workspaces.

-- +goose Up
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

-- +goose Down
ALTER TABLE contacts.contacts NO FORCE ROW LEVEL SECURITY;
ALTER TABLE contacts.contact_emails NO FORCE ROW LEVEL SECURITY;
ALTER TABLE contacts.contact_phones NO FORCE ROW LEVEL SECURITY;
DROP INDEX contacts.contacts_tenant_id_kind_id_idx;
ALTER TABLE contacts.contact_emails DROP CONSTRAINT contact_emails_contact_id_fkey;
ALTER TABLE contacts.contact_phones DROP CONSTRAINT contact_phones_contact_id_fkey;
ALTER TABLE contacts.contacts DROP CONSTRAINT contacts_pkey;
ALTER TABLE contacts.contacts ADD CONSTRAINT contacts_pkey PRIMARY KEY (id);
ALTER TABLE contacts.contact_emails ADD CONSTRAINT contact_emails_contact_id_fkey
  FOREIGN KEY (contact_id) REFERENCES contacts.contacts (id) ON DELETE CASCADE;
ALTER TABLE contacts.contact_phones ADD CONSTRAINT contact_phones_contact_id_fkey
  FOREIGN KEY (contact_id) REFERENCES contacts.contacts (id) ON DELETE CASCADE;
ALTER TABLE contacts.contacts FORCE ROW LEVEL SECURITY;
ALTER TABLE contacts.contact_emails FORCE ROW LEVEL SECURITY;
ALTER TABLE contacts.contact_phones FORCE ROW LEVEL SECURITY;
