-- A usage event's dimensions (docs/engineering/billing.md#the-usage-ledger): what its price may vary on, such as the
-- model a token was used on. An event is a measurement, never money: AI is recorded as tokens by kind, with the model
-- as a dimension, and rated into the catalog's `ai` meter, in dollars of model cost, when a month is worked out, at
-- the prices then (services/billing/rating.go). A string to a string, at most 8 of them, as billing checks them.
--
-- The `ai` events recorded before this one were dollars, one a call: they're removed, read as the owner past
-- row-level security for that statement alone, the policy forced again before the transaction ends. The ai service's
-- migration of the same day queues every billable call again, so each is recorded as its tokens instead. Nothing
-- records `ai` itself from now on: billing refuses it, as a rated meter, and a month leaves out any such row.
--
-- Expand only: a column with a default, which the code before this one never names.

-- +goose Up
ALTER TABLE billing.usage_events ADD COLUMN dimensions jsonb NOT NULL DEFAULT '{}',
  ADD CONSTRAINT usage_events_dimensions_check CHECK (jsonb_typeof(dimensions) = 'object');

ALTER TABLE billing.usage_events NO FORCE ROW LEVEL SECURITY;
DELETE FROM billing.usage_events WHERE meter = 'ai';
ALTER TABLE billing.usage_events FORCE ROW LEVEL SECURITY;
