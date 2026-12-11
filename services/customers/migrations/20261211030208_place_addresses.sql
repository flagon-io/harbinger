-- A customer's place names its address in Places (docs/engineering/places.md): the one row per place in the
-- workspace, where the stored point, its precision and source, and the zone live. The place keeps its own copy of
-- the address and point beside it, what its readers read today, and records where its point came from and how good
-- it is.
--
-- Expand: every new column is nullable and nothing old writes them, so the code before this runs beside it. A place
-- made before, or while Places isn't wired, has none until its address is next saved.

-- +goose Up

ALTER TABLE customers.places
  -- The Places address it's at, or null until it's resolved.
  ADD COLUMN address_id uuid,
  -- How good the point is and where it came from (internal/geo): null with no point, or one entered before this.
  ADD COLUMN point_precision text
    CHECK (point_precision IN ('rooftop', 'parcel', 'street', 'locality', 'postal_code')),
  ADD COLUMN point_source text,
  -- The IANA time zone at the point, or null.
  ADD COLUMN zone text;
