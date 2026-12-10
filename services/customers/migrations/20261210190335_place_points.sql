-- A place's point on the map, as the core's geo_point keeps it (docs/engineering/objects-and-fields.md): a longitude
-- and a latitude in WGS 84 degrees, both or neither. Routing and maps read it; a place without one is only an address.

-- +goose Up
ALTER TABLE customers.places
  ADD COLUMN longitude double precision,
  ADD COLUMN latitude double precision,
  ADD CONSTRAINT places_point_check CHECK ((longitude IS NULL) = (latitude IS NULL)
    AND (longitude IS NULL OR (longitude BETWEEN -180 AND 180 AND latitude BETWEEN -90 AND 90)));
