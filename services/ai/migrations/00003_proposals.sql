-- The assistant's proposals (docs/engineering/assistant.md#tools): a change a tool would make, recorded for the
-- person to confirm or decline in the panel, never made by the tool. Each is its conversation's, so its person's, in
-- its workspace; decided once.
--
-- Expand only: the code before this one never reads this table.

-- +goose Up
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

-- +goose Down
DROP TABLE ai.proposals;
