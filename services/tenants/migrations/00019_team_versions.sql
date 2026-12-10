-- A team's version: 1 as it's made, and one more with each change to it, so a client that worked offline knows
-- whether the team it changed is still the one it read, and an export says which of a team's versions it holds.
-- Existing teams start at 1.

-- +goose Up
ALTER TABLE tenants.teams ADD COLUMN version bigint NOT NULL DEFAULT 1,
  ADD CONSTRAINT teams_version_check CHECK (version >= 1);
