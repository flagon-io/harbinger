-- Models by role and metering from the registry (docs/engineering/assistant.md#models-by-role): what each call used
-- now says which provider answered and whether the model had a price, so usage of a model without one is recorded,
-- flagged unpriced, and never billed at zero; and a workspace's AI policy keeps its owners' choice of model for its
-- metered AI work (a role, a model's provider:id, or empty for its plan's default), and which deprecated model its
-- owners were last told of, so they're told once.
--
-- Expand only: every column has a default, so the code before this one, which never names them, inserts as it did.

-- +goose Up
ALTER TABLE ai.usage
  ADD COLUMN provider text NOT NULL DEFAULT '',
  ADD COLUMN priced boolean NOT NULL DEFAULT true,
  ADD CONSTRAINT usage_priced_check CHECK (priced OR cost_micros = 0);

ALTER TABLE ai.policies
  ADD COLUMN model_choice text NOT NULL DEFAULT '',
  ADD COLUMN model_noticed text NOT NULL DEFAULT '',
  ADD CONSTRAINT policies_model_choice_check CHECK (char_length(model_choice) <= 200),
  ADD CONSTRAINT policies_model_noticed_check CHECK (char_length(model_noticed) <= 200);

-- +goose Down
ALTER TABLE ai.policies DROP COLUMN model_noticed, DROP COLUMN model_choice;
ALTER TABLE ai.usage DROP COLUMN priced, DROP COLUMN provider;
