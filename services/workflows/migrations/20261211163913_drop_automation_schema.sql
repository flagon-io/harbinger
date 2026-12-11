-- The automation schema is Workflows' as it was first written, before it was renamed and began again in its own
-- schema: nothing reads or writes it, so it goes, wherever an install still has it.

-- +goose Up
DROP SCHEMA IF EXISTS automation CASCADE;

-- +goose Down
-- Nothing to put back: what it held was never used.
