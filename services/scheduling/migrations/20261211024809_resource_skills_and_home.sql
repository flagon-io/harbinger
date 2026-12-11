-- What a resource can do, and where its day starts: its skills, its licenses (each a skill it holds only while the
-- license is valid, with the license's number, for regulated work), and its home, where a route planned for it starts
-- and ends instead of the territory's depot. Route planning reads them through the client, with the resource's
-- calendar for the day.
--
-- Expand only: each column has a default the code before this one never reads.

-- +goose Up
ALTER TABLE scheduling.resources
  ADD COLUMN skills text[] NOT NULL DEFAULT '{}',
  -- Each license: {"skill": …, "number": …, "valid_from": "2026-01-01", "valid_until": "2027-12-31" or null}.
  ADD COLUMN licenses jsonb NOT NULL DEFAULT '[]',
  ADD COLUMN home_longitude double precision,
  ADD COLUMN home_latitude double precision,
  ADD CONSTRAINT resources_skills_check CHECK (cardinality(skills) <= 50),
  ADD CONSTRAINT resources_licenses_check CHECK (jsonb_typeof(licenses) = 'array' AND jsonb_array_length(licenses) <= 50),
  ADD CONSTRAINT resources_home_check CHECK ((home_longitude IS NULL) = (home_latitude IS NULL));
