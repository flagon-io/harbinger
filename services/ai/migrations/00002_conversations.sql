-- The assistant's conversations (docs/engineering/assistant.md#conversations): each a person's, in a workspace, with
-- its messages; what each model call used; the limits on how often a person and a workspace may ask; and the keys
-- that make starting a conversation safe to retry. Every table is the tenant's, isolated as every tenant-owned
-- table's are: tenant_id leading every index, row-level security enabled and forced. A conversation is private to its
-- person too, which every query holds to by naming them.
--
-- Expand only: the code before this one never reads these tables.

-- +goose Up
CREATE TABLE ai.conversations (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  user_id uuid NOT NULL,
  -- assistant: the panel and the overview's chat; onboarding: the interview a new workspace starts with.
  purpose text NOT NULL,
  title text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT conversations_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT conversations_purpose_check CHECK (purpose IN ('assistant', 'onboarding')),
  CONSTRAINT conversations_title_check CHECK (char_length(title) <= 200)
);

-- A person's conversations, newest first.
CREATE INDEX conversations_tenant_id_user_id_id_idx ON ai.conversations (tenant_id, user_id, id DESC);

ALTER TABLE ai.conversations ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai.conversations FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON ai.conversations
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- A conversation's messages, in order: the person's (their text, or the results of the tools the assistant ran) and
-- the assistant's, as the provider-neutral blocks the service speaks (provider.go), with the provider's own form of
-- an assistant message, which it's handed back as it was.
CREATE TABLE ai.messages (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  conversation_id uuid NOT NULL,
  role text NOT NULL,
  blocks jsonb NOT NULL,
  raw jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT messages_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT messages_conversation_id_fkey FOREIGN KEY (tenant_id, conversation_id)
    REFERENCES ai.conversations (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT messages_role_check CHECK (role IN ('user', 'assistant'))
);

CREATE INDEX messages_tenant_id_conversation_id_id_idx ON ai.messages (tenant_id, conversation_id, id);

ALTER TABLE ai.messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai.messages FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON ai.messages
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- What each model call used and cost, by person and conversation, and whether it's metered: setup and help aren't.
-- Kept when its conversation is deleted (conversation_id then names nothing), since what was used was used.
CREATE TABLE ai.usage (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  user_id uuid NOT NULL,
  conversation_id uuid,
  model text NOT NULL,
  input_tokens bigint NOT NULL,
  output_tokens bigint NOT NULL,
  cache_read_tokens bigint NOT NULL,
  cache_write_tokens bigint NOT NULL,
  -- Millionths of a US dollar, at the provider's published prices.
  cost_micros bigint NOT NULL,
  metered boolean NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT usage_pkey PRIMARY KEY (tenant_id, id)
);

CREATE INDEX usage_tenant_id_created_at_idx ON ai.usage (tenant_id, created_at);

ALTER TABLE ai.usage ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai.usage FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON ai.usage
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- The limits on asking (docs/engineering/assistant.md#metering-and-limits), by the generic cell rate algorithm: one
-- row per limit and what it counts (a person, the workspace), holding when its whole allowance is back. The key is a
-- SHA-256 hash of the limit's name and what it counts.
CREATE TABLE ai.limits (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  key bytea NOT NULL,
  full_at timestamptz NOT NULL,
  CONSTRAINT limits_pkey PRIMARY KEY (tenant_id, key),
  CONSTRAINT limits_key_check CHECK (octet_length(key) = 32)
);

CREATE INDEX limits_tenant_id_full_at_idx ON ai.limits (tenant_id, full_at);

ALTER TABLE ai.limits ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai.limits FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON ai.limits
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- Idempotency keys (internal/idempotency), for starting a conversation: the tenant's, as services/example's are.
CREATE TABLE ai.idempotency_keys (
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

CREATE INDEX idempotency_keys_tenant_id_created_at_idx ON ai.idempotency_keys (tenant_id, created_at);

ALTER TABLE ai.idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai.idempotency_keys FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON ai.idempotency_keys
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE ai.idempotency_keys;
DROP TABLE ai.limits;
DROP TABLE ai.usage;
DROP TABLE ai.messages;
DROP TABLE ai.conversations;
