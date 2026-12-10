-- Locked accounts (docs/engineering/operators.md#a-person): an operator locks an account that's been taken over, or
-- is being abused, so nothing signs in to it and none of its credentials work until an admin unlocks it. Its sessions
-- are ended when it's locked; its tokens are kept, refused while it's locked.
--
-- Expand only: a nullable column the code before this one never reads or writes.

-- +goose Up
ALTER TABLE identity.users ADD COLUMN locked_at timestamptz;

-- +goose Down
ALTER TABLE identity.users DROP COLUMN locked_at;
