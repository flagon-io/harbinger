-- Notes turn the record level on (docs/engineering/permissions.md#the-record-level): restrictive policies reach a note
-- by its owner, its team, a share, or a reach of all, beside the tenant's policy.
--
-- A deploy after the code that sets every transaction's reach (database.InTenant), so the code beside it always has
-- one: a transaction without it is refused.

-- +goose Up
CALL example.protect_records('example.notes', 'example.note');
