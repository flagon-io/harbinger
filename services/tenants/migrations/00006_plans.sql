-- A workspace's plan, where it stands with the payment provider, and an operator's grant: what its entitlements are
-- decided from (internal/entitlements). An installation without billing stores them all the same and gives every
-- workspace unlimited entitlements whatever they say, so turning billing on later finds every workspace on Free, and
-- nothing is lost either way.
--
-- Additions with constant defaults: no rewrite, and safe beside code that doesn't know them (its inserts take the
-- defaults).

-- +goose Up
ALTER TABLE tenants.workspaces
  ADD COLUMN plan text NOT NULL DEFAULT 'free',
  -- pending: Pay as you go chosen, its payment method not yet on file.
  ADD COLUMN plan_status text NOT NULL DEFAULT 'active',
  -- An operator's grant, without payment: Pay as you go's capacity, or unlimited. Never set by the workspace.
  ADD COLUMN complimentary text,
  ADD CONSTRAINT workspaces_plan_check CHECK (plan IN ('free', 'pay_as_you_go')),
  ADD CONSTRAINT workspaces_plan_status_check
    CHECK (plan_status = 'active' OR (plan_status = 'pending' AND plan = 'pay_as_you_go')),
  ADD CONSTRAINT workspaces_complimentary_check CHECK (complimentary IN ('pay_as_you_go', 'unlimited'));

-- +goose Down
ALTER TABLE tenants.workspaces
  DROP COLUMN complimentary,
  DROP COLUMN plan_status,
  DROP COLUMN plan;
