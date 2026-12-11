-- A regulated product: an item that carries its registration number with the regulator and its active ingredients,
-- as its label gives them. Application records copy both when a product is applied, so a technician picks the
-- product and never types them. An item with a registration number is a regulated product.
--
-- Expand only: both columns default to empty, which the code before this one never reads.

-- +goose Up
ALTER TABLE catalog.items
  ADD COLUMN registration_number text NOT NULL DEFAULT '',
  ADD COLUMN active_ingredient text NOT NULL DEFAULT '',
  ADD CONSTRAINT items_regulated_check CHECK (char_length(registration_number) <= 100
    AND char_length(active_ingredient) <= 500);
