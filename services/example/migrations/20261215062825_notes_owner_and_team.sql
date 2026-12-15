-- Who a note is someone's and which team's (docs/engineering/permissions.md#the-record-level): the record level reaches
-- a note by its owner and its team, once notes turn it on. A note is its writer's; one written before this has no
-- owner, so only a reach of all reaches it.
--
-- Expand only: the code before this one neither reads nor writes either column. Turning the record level on
-- (protect_records) is a migration of its own, a deploy after the code that sets each transaction's reach.

-- +goose Up
ALTER TABLE example.notes ADD COLUMN owner_id uuid, ADD COLUMN team_id uuid;
