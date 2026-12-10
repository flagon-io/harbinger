-- The assistant's actions (docs/engineering/assistant.md#actions): a change it would make through one of the API's
-- operations is proposed, as a setup plan is, and carried out as the person once they confirm it; what it did is kept
-- with the proposal, to show where it was proposed.
--
-- Expand only: a kind the code before this one never writes, and a nullable column it never reads.

-- +goose Up
ALTER TABLE ai.proposals DROP CONSTRAINT proposals_kind_check,
  ADD CONSTRAINT proposals_kind_check CHECK (kind IN ('setup_plan', 'action'));

-- What confirming did: a sentence saying so, and the page showing what it made or changed, when it has one. Null until
-- it's confirmed, and for a setup plan.
ALTER TABLE ai.proposals ADD COLUMN outcome jsonb,
  ADD CONSTRAINT proposals_outcome_check CHECK (outcome IS NULL OR jsonb_typeof(outcome) = 'object');

-- +goose Down
ALTER TABLE ai.proposals DROP COLUMN outcome;
ALTER TABLE ai.proposals DROP CONSTRAINT proposals_kind_check,
  ADD CONSTRAINT proposals_kind_check CHECK (kind IN ('setup_plan'));
