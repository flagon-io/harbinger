-- The ai service's baseline: every migration it had, in the order they ran, squashed into one when the
-- environments' databases were reset before launch. Each part keeps the comment it was written with. Everything
-- after this is a migration of its own, named for the UTC time it was written (`make migration`).

-- +goose Up

-- From 00001_policies.sql.
-- A workspace's AI policy: whether its members have the assistant. A workspace without a row has the default, on; its
-- owners turn it off. The rows are the tenant's, isolated as every tenant-owned table's are.
CREATE TABLE ai.policies (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  assistant_enabled boolean NOT NULL DEFAULT true,
  -- The owner who last changed it.
  updated_by uuid NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT policies_pkey PRIMARY KEY (tenant_id)
);

ALTER TABLE ai.policies ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai.policies FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON ai.policies
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 00002_conversations.sql.
-- The assistant's conversations (docs/engineering/assistant.md#conversations): each a person's, in a workspace, with
-- its messages; what each model call used; the limits on how often a person and a workspace may ask; and the keys
-- that make starting a conversation safe to retry. Every table is the tenant's, isolated as every tenant-owned
-- table's are: tenant_id leading every index, row-level security enabled and forced. A conversation is private to its
-- person too, which every query holds to by naming them.
--
-- Expand only: the code before this one never reads these tables.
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

-- From 00003_proposals.sql.
-- The assistant's proposals (docs/engineering/assistant.md#tools): a change a tool would make, recorded for the
-- person to confirm or decline in the panel, never made by the tool. Each is its conversation's, so its person's, in
-- its workspace; decided once.
--
-- Expand only: the code before this one never reads this table.
CREATE TABLE ai.proposals (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  conversation_id uuid NOT NULL,
  -- The tool call that proposed it, as the provider named it: how the conversation shows it where it was proposed.
  call_id text NOT NULL,
  -- setup_plan: saving the workspace's setup plan (the apps service's), its plan in payload.
  kind text NOT NULL,
  payload jsonb NOT NULL,
  summary text NOT NULL,
  status text NOT NULL DEFAULT 'pending',
  created_at timestamptz NOT NULL DEFAULT now(),
  decided_at timestamptz,
  CONSTRAINT proposals_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT proposals_conversation_id_fkey FOREIGN KEY (tenant_id, conversation_id)
    REFERENCES ai.conversations (tenant_id, id) ON DELETE CASCADE,
  CONSTRAINT proposals_kind_check CHECK (kind IN ('setup_plan')),
  CONSTRAINT proposals_summary_check CHECK (char_length(summary) <= 300),
  CONSTRAINT proposals_status_check CHECK (status IN ('pending', 'confirmed', 'declined')
                                           AND (status = 'pending') = (decided_at IS NULL))
);

CREATE INDEX proposals_tenant_id_conversation_id_id_idx ON ai.proposals (tenant_id, conversation_id, id);

ALTER TABLE ai.proposals ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai.proposals FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON ai.proposals
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- From 20261210190423_model_choice_and_pricing.sql.
-- Models by role and metering from the registry (docs/engineering/assistant.md#models-by-role): what each call used
-- now says which provider answered and whether the model had a price, so usage of a model without one is recorded,
-- flagged unpriced, and never billed at zero; and a workspace's AI policy keeps its owners' choice of model for its
-- metered AI work (a role, a model's provider:id, or empty for its plan's default), and which deprecated model its
-- owners were last told of, so they're told once.
--
-- Expand only: every column has a default, so the code before this one, which never names them, inserts as it did.
ALTER TABLE ai.usage
  ADD COLUMN provider text NOT NULL DEFAULT '',
  ADD COLUMN priced boolean NOT NULL DEFAULT true,
  ADD CONSTRAINT usage_priced_check CHECK (priced OR cost_micros = 0);

ALTER TABLE ai.policies
  ADD COLUMN model_choice text NOT NULL DEFAULT '',
  ADD COLUMN model_noticed text NOT NULL DEFAULT '',
  ADD CONSTRAINT policies_model_choice_check CHECK (char_length(model_choice) <= 200),
  ADD CONSTRAINT policies_model_noticed_check CHECK (char_length(model_noticed) <= 200);

-- From 20261210190424_actions.sql.
-- The assistant's actions (docs/engineering/assistant.md#actions): a change it would make through one of the API's
-- operations is proposed, as a setup plan is, and carried out as the person once they confirm it; what it did is kept
-- with the proposal, to show where it was proposed.
--
-- Expand only: a kind the code before this one never writes, and a nullable column it never reads.
ALTER TABLE ai.proposals DROP CONSTRAINT proposals_kind_check,
  ADD CONSTRAINT proposals_kind_check CHECK (kind IN ('setup_plan', 'action'));

-- What confirming did: a sentence saying so, and the page showing what it made or changed, when it has one. Null until
-- it's confirmed, and for a setup plan.
ALTER TABLE ai.proposals ADD COLUMN outcome jsonb,
  ADD CONSTRAINT proposals_outcome_check CHECK (outcome IS NULL OR jsonb_typeof(outcome) = 'object');
