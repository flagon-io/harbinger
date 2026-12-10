-- A workspace can hold sample data: a seeded workspace filled with made-up records for trying the product
-- (internal/seed's Demo), which the app labels, so nobody mistakes it for a real business. Only seeding sets it.
--
-- Expand only: a new column with a default, which the code before never reads.

-- +goose Up
ALTER TABLE tenants.workspaces ADD COLUMN sample_data boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE tenants.workspaces DROP COLUMN sample_data;
