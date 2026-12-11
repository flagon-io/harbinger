-- Messaging: what a workspace sends the people it deals with, by email and text, and what they've agreed to receive
-- (docs/engineering/messaging.md). Every table is the workspace's: tenant_id leads every index, and row-level security
-- is enabled and forced with the one policy every tenant-owned table has.

-- +goose Up

-- A workspace's sending settings: the hours of the recipient's day its non-urgent messages may go out in, the zone a
-- recipient with none of their own is in, how many messages it sends a minute at most, and the postal address its
-- marketing email carries. One row a workspace, made by its first change; until then every value is its default.
CREATE TABLE messaging.settings (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  window_start text NOT NULL DEFAULT '08:00',
  window_end text NOT NULL DEFAULT '20:00',
  time_zone text,
  rate_per_minute integer NOT NULL DEFAULT 60,
  postal_address text NOT NULL DEFAULT '',
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  updated_by uuid,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT settings_pkey PRIMARY KEY (tenant_id),
  CONSTRAINT settings_window_start_check CHECK (window_start ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$'),
  CONSTRAINT settings_window_end_check CHECK (window_end ~ '^([01][0-9]|2[0-4]):[0-5][0-9]$'),
  CONSTRAINT settings_window_check CHECK (window_start < window_end),
  CONSTRAINT settings_time_zone_check CHECK (time_zone IS NULL OR char_length(time_zone) BETWEEN 1 AND 64),
  CONSTRAINT settings_rate_per_minute_check CHECK (rate_per_minute BETWEEN 1 AND 1000),
  CONSTRAINT settings_postal_address_check CHECK (char_length(postal_address) <= 500)
);

ALTER TABLE messaging.settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE messaging.settings FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON messaging.settings
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Senders: who a message is from. An email address at a domain the provider sends for, or a phone number. A phone
-- number sending through a carrier is registered with the carriers first, for the purposes it sends (registration,
-- purposes): messages of another purpose, or from a number not yet approved, are refused at the gate.
CREATE TABLE messaging.senders (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  channel text NOT NULL,
  name text NOT NULL,
  address text NOT NULL,
  reply_to text,
  is_default boolean NOT NULL DEFAULT false,
  registration text NOT NULL DEFAULT 'not_required',
  purposes text[] NOT NULL DEFAULT '{informational}',
  create_digest bytea,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  deleted_at timestamptz,
  created_by uuid,
  updated_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT senders_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT senders_channel_check CHECK (channel IN ('email', 'sms')),
  CONSTRAINT senders_name_check CHECK (char_length(name) BETWEEN 1 AND 100),
  CONSTRAINT senders_address_check CHECK (char_length(address) BETWEEN 3 AND 254),
  CONSTRAINT senders_reply_to_check CHECK (reply_to IS NULL OR char_length(reply_to) BETWEEN 3 AND 254),
  CONSTRAINT senders_registration_check CHECK (registration IN ('not_required', 'pending', 'approved', 'rejected')),
  CONSTRAINT senders_purposes_check CHECK (purposes <@ ARRAY['informational', 'marketing']::text[]),
  CONSTRAINT senders_version_check CHECK (version >= 1)
);

CREATE UNIQUE INDEX senders_tenant_id_channel_address_key ON messaging.senders (tenant_id, channel, address)
  WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX senders_tenant_id_channel_default_key ON messaging.senders (tenant_id, channel)
  WHERE is_default AND deleted_at IS NULL;
CREATE INDEX senders_tenant_id_change_xid_idx ON messaging.senders (tenant_id, change_xid, id);

ALTER TABLE messaging.senders ENABLE ROW LEVEL SECURITY;
ALTER TABLE messaging.senders FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON messaging.senders
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Templates: a message written once and sent many times, its purpose fixed when it's written, never at send time,
-- and whether it may break through the recipient's quiet hours (urgent). Its words are versions, each kept as it was:
-- a message keeps the version it was rendered from.
CREATE TABLE messaging.templates (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  key text NOT NULL,
  name text NOT NULL,
  purpose text NOT NULL,
  urgent boolean NOT NULL DEFAULT false,
  current_version integer NOT NULL DEFAULT 1,
  create_digest bytea,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  deleted_at timestamptz,
  created_by uuid,
  updated_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT templates_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT templates_key_check CHECK (key ~ '^[a-z][a-z0-9_]{0,62}$'),
  CONSTRAINT templates_name_check CHECK (char_length(name) BETWEEN 1 AND 100),
  CONSTRAINT templates_purpose_check CHECK (purpose IN ('informational', 'marketing')),
  CONSTRAINT templates_urgent_check CHECK (NOT (urgent AND purpose = 'marketing')),
  CONSTRAINT templates_current_version_check CHECK (current_version >= 1),
  CONSTRAINT templates_version_check CHECK (version >= 1)
);

CREATE UNIQUE INDEX templates_tenant_id_key_key ON messaging.templates (tenant_id, key) WHERE deleted_at IS NULL;
CREATE INDEX templates_tenant_id_change_xid_idx ON messaging.templates (tenant_id, change_xid, id);

ALTER TABLE messaging.templates ENABLE ROW LEVEL SECURITY;
ALTER TABLE messaging.templates FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON messaging.templates
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A template's words, a version each change to them: appended, never changed. Each channel has its own: an email's
-- subject and body, a text's body.
CREATE TABLE messaging.template_versions (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  template_id uuid NOT NULL,
  number integer NOT NULL,
  email_subject text NOT NULL DEFAULT '',
  email_body text NOT NULL DEFAULT '',
  sms_body text NOT NULL DEFAULT '',
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT template_versions_pkey PRIMARY KEY (tenant_id, template_id, number),
  CONSTRAINT template_versions_template_fkey FOREIGN KEY (tenant_id, template_id)
    REFERENCES messaging.templates (tenant_id, id),
  CONSTRAINT template_versions_email_subject_check CHECK (char_length(email_subject) <= 200),
  CONSTRAINT template_versions_email_body_check CHECK (char_length(email_body) <= 20000),
  CONSTRAINT template_versions_sms_body_check CHECK (char_length(sms_body) <= 1600),
  CONSTRAINT template_versions_words_check CHECK (email_body <> '' OR sms_body <> '')
);

ALTER TABLE messaging.template_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE messaging.template_versions FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON messaging.template_versions
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- The consent ledger: what each address or number has agreed to receive, by channel and purpose, appended and never
-- changed. A revocation is a new entry. Current consent is the newest entry for an address, channel and purpose. Each
-- keeps how it was given or taken back, where, the words shown, and who recorded it: the evidence, should anyone ask.
CREATE TABLE messaging.consents (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  address text NOT NULL,
  channel text NOT NULL,
  purpose text NOT NULL,
  action text NOT NULL,
  level text,
  names_seller boolean NOT NULL DEFAULT false,
  method text NOT NULL,
  source text NOT NULL DEFAULT '',
  evidence text NOT NULL DEFAULT '',
  contact_id uuid,
  message_id uuid,
  ip_address text,
  user_agent text,
  recorded_by uuid,
  create_digest bytea,
  occurred_at timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now(),
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  CONSTRAINT consents_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT consents_address_check CHECK (char_length(address) BETWEEN 3 AND 254),
  CONSTRAINT consents_channel_check CHECK (channel IN ('email', 'sms')),
  CONSTRAINT consents_purpose_check CHECK (purpose IN ('informational', 'marketing')),
  CONSTRAINT consents_action_check CHECK (action IN ('granted', 'revoked')),
  CONSTRAINT consents_level_check CHECK ((action = 'granted' AND level IN ('prior_express', 'prior_express_written'))
    OR (action = 'revoked' AND level IS NULL)),
  CONSTRAINT consents_method_check CHECK (method IN ('form', 'import', 'portal', 'member', 'keyword', 'unsubscribe',
    'provider_report', 'signed_agreement')),
  CONSTRAINT consents_source_check CHECK (char_length(source) <= 500),
  CONSTRAINT consents_evidence_check CHECK (char_length(evidence) <= 5000),
  CONSTRAINT consents_ip_address_check CHECK (ip_address IS NULL OR char_length(ip_address) <= 64),
  CONSTRAINT consents_user_agent_check CHECK (user_agent IS NULL OR char_length(user_agent) <= 500)
);

-- The newest entry for an address, channel and purpose: named for its leading columns.
CREATE INDEX consents_tenant_id_address_idx ON messaging.consents (tenant_id, address, channel, purpose, occurred_at DESC,
  id DESC);
CREATE INDEX consents_tenant_id_contact_id_idx ON messaging.consents (tenant_id, contact_id, id)
  WHERE contact_id IS NOT NULL;
CREATE INDEX consents_tenant_id_change_xid_idx ON messaging.consents (tenant_id, change_xid, id);

ALTER TABLE messaging.consents ENABLE ROW LEVEL SECURITY;
ALTER TABLE messaging.consents FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON messaging.consents
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Suppressions: addresses and numbers that can't be reached as they are, whatever was agreed: an email that bounced
-- for good or was marked as spam, a number that isn't a phone's. Lifted, never deleted.
CREATE TABLE messaging.suppressions (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  address text NOT NULL,
  channel text NOT NULL,
  reason text NOT NULL,
  message_id uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  lifted_at timestamptz,
  lifted_by uuid,
  CONSTRAINT suppressions_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT suppressions_channel_check CHECK (channel IN ('email', 'sms')),
  CONSTRAINT suppressions_reason_check CHECK (reason IN ('bounced', 'complained', 'unreachable'))
);

CREATE UNIQUE INDEX suppressions_tenant_id_address_key ON messaging.suppressions (tenant_id, channel, address)
  WHERE lifted_at IS NULL;

ALTER TABLE messaging.suppressions ENABLE ROW LEVEL SECURITY;
ALTER TABLE messaging.suppressions FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON messaging.suppressions
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Messages: each email or text to one address, from a sender, rendered from a template's version or written as it
-- is, for a purpose, about a record when it says. Its state is where it is on its way (queued, held, sending, sent,
-- delivered, failed, blocked, cancelled, expired), and reason why it's held, blocked or failed. Sending is never done
-- in a request: the outbox's messaging.send runs the gate, then the provider, when the message is due.
CREATE TABLE messaging.messages (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  channel text NOT NULL,
  purpose text NOT NULL,
  urgent boolean NOT NULL DEFAULT false,
  sender_id uuid NOT NULL,
  template_id uuid,
  template_version integer,
  variables jsonb NOT NULL DEFAULT '{}',
  to_address text NOT NULL,
  contact_id uuid,
  record_object text,
  record_id text,
  record_version bigint,
  key text,
  email_subject text NOT NULL DEFAULT '',
  body text NOT NULL,
  segments integer,
  time_zone text,
  region text,
  state text NOT NULL DEFAULT 'queued',
  reason text,
  not_before timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz,
  attempts integer NOT NULL DEFAULT 0,
  provider text,
  provider_message_id text,
  error_code text,
  decision jsonb NOT NULL DEFAULT '[]',
  unsubscribe_hash bytea,
  resend_of uuid,
  create_digest bytea,
  sent_at timestamptz,
  delivered_at timestamptz,
  failed_at timestamptz,
  version integer NOT NULL DEFAULT 1,
  change_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
  created_by uuid,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT messages_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT messages_sender_fkey FOREIGN KEY (tenant_id, sender_id) REFERENCES messaging.senders (tenant_id, id),
  CONSTRAINT messages_channel_check CHECK (channel IN ('email', 'sms')),
  CONSTRAINT messages_purpose_check CHECK (purpose IN ('informational', 'marketing')),
  CONSTRAINT messages_state_check CHECK (state IN ('queued', 'held', 'sending', 'sent', 'delivered', 'failed',
    'blocked', 'cancelled', 'expired')),
  CONSTRAINT messages_to_address_check CHECK (char_length(to_address) BETWEEN 3 AND 254),
  CONSTRAINT messages_record_check CHECK ((record_object IS NULL) = (record_id IS NULL)),
  CONSTRAINT messages_record_object_check CHECK (record_object IS NULL OR char_length(record_object) BETWEEN 1 AND 100),
  CONSTRAINT messages_record_id_check CHECK (record_id IS NULL OR char_length(record_id) BETWEEN 1 AND 100),
  CONSTRAINT messages_key_check CHECK (key IS NULL OR char_length(key) BETWEEN 1 AND 255),
  CONSTRAINT messages_email_subject_check CHECK (char_length(email_subject) <= 300),
  CONSTRAINT messages_body_check CHECK (char_length(body) BETWEEN 1 AND 30000),
  CONSTRAINT messages_region_check CHECK (region IS NULL OR region ~ '^[A-Z]{2}(-[A-Z0-9]{1,3})?$'),
  CONSTRAINT messages_version_check CHECK (version >= 1)
);

-- The newest first, a workspace's, a contact's and a record's: tenant_id leads each.
CREATE INDEX messages_tenant_id_id_idx ON messaging.messages (tenant_id, id DESC);
CREATE INDEX messages_tenant_id_contact_id_idx ON messaging.messages (tenant_id, contact_id, id DESC)
  WHERE contact_id IS NOT NULL;
CREATE INDEX messages_tenant_id_record_idx ON messaging.messages (tenant_id, record_object, record_id, id DESC)
  WHERE record_object IS NOT NULL;
-- One message a key: the record, the purpose and the occurrence it's for, so the same reminder is never sent twice.
CREATE UNIQUE INDEX messages_tenant_id_key_key ON messaging.messages (tenant_id, key) WHERE key IS NOT NULL;
-- What an address was sent lately, for the rules' limits on attempts, and what the workspace sent in the last minute.
CREATE INDEX messages_tenant_id_to_address_idx ON messaging.messages (tenant_id, to_address, sent_at)
  WHERE sent_at IS NOT NULL;
CREATE INDEX messages_tenant_id_sent_at_idx ON messaging.messages (tenant_id, sent_at) WHERE sent_at IS NOT NULL;
-- A provider's word about a message names it by its own ID.
CREATE INDEX messages_tenant_id_provider_message_id_idx ON messaging.messages (tenant_id, provider_message_id)
  WHERE provider_message_id IS NOT NULL;
CREATE INDEX messages_tenant_id_change_xid_idx ON messaging.messages (tenant_id, change_xid, id);

ALTER TABLE messaging.messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE messaging.messages FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON messaging.messages
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- The message log: what happened to each message, appended, never changed: queued, held until when and why, sent,
-- delivered, failed, blocked by which check, cancelled. "Why didn't they get it?" is answered here.
CREATE TABLE messaging.message_events (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  message_id uuid NOT NULL,
  kind text NOT NULL,
  reason text,
  detail text NOT NULL DEFAULT '',
  occurred_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT message_events_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT message_events_message_fkey FOREIGN KEY (tenant_id, message_id)
    REFERENCES messaging.messages (tenant_id, id),
  CONSTRAINT message_events_kind_check CHECK (kind IN ('queued', 'held', 'sending', 'sent', 'delivered', 'failed',
    'blocked', 'cancelled', 'expired', 'retrying')),
  CONSTRAINT message_events_detail_check CHECK (char_length(detail) <= 1000)
);

CREATE INDEX message_events_tenant_id_message_id_idx ON messaging.message_events (tenant_id, message_id, id);

ALTER TABLE messaging.message_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE messaging.message_events FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON messaging.message_events
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Texts received at a workspace's numbers: kept as they came, with the keyword read from them, the evidence for a
-- STOP's revocation.
CREATE TABLE messaging.inbound_messages (
  id uuid NOT NULL DEFAULT uuidv7(),
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  sender_id uuid,
  from_address text NOT NULL,
  body text NOT NULL,
  keyword text,
  provider_message_id text NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT inbound_messages_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT inbound_messages_body_check CHECK (char_length(body) <= 1600),
  CONSTRAINT inbound_messages_keyword_check CHECK (keyword IS NULL OR keyword IN ('stop', 'start', 'help'))
);

-- The same message from the provider twice is kept once.
CREATE UNIQUE INDEX inbound_messages_tenant_id_provider_message_id_key ON messaging.inbound_messages (tenant_id,
  provider_message_id);
CREATE INDEX inbound_messages_tenant_id_from_address_idx ON messaging.inbound_messages (tenant_id, from_address,
  received_at);

ALTER TABLE messaging.inbound_messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE messaging.inbound_messages FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON messaging.inbound_messages
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Idempotency keys (internal/idempotency): a write's key, claimed in the transaction of its write, and its answer, for
-- a retry with the same key to get again rather than run twice. The workspace's, as every write here is.
CREATE TABLE messaging.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON messaging.idempotency_keys (tenant_id, created_at);

ALTER TABLE messaging.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE messaging.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON messaging.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);
