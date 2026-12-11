-- One model for a conversation's whole life, and the prompt version with each result
-- (docs/engineering/assistant.md#models-for-setup-and-for-work): a conversation keeps the model it started on, as
-- <provider>:<model>, so every request of it reads the same cached prefix and hands back reasoning the same model
-- wrote; and what each model call used says which version of the instructions and tools it was asked with.
--
-- Expand only: both columns default to empty, which the code before this one never names. A conversation started
-- before it takes its model at its next message.

-- +goose Up
ALTER TABLE ai.conversations
  ADD COLUMN model text NOT NULL DEFAULT '',
  ADD CONSTRAINT conversations_model_check CHECK (char_length(model) <= 200);

ALTER TABLE ai.usage
  ADD COLUMN prompt_version text NOT NULL DEFAULT '',
  ADD CONSTRAINT usage_prompt_version_check CHECK (char_length(prompt_version) <= 64);
