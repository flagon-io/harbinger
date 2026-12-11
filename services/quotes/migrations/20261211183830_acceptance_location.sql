-- Where an acceptance's address is, approximately: its country (ISO 3166-1 alpha-2), region and city, looked up from
-- the API's GeoIP database when it's accepted (internal/geoip). Evidence beside the address, kept as long as the
-- acceptance; null when there's no address, no database, or the database doesn't place it.
--
-- Expand only: nullable columns the code before this one never writes or reads.

-- +goose Up
ALTER TABLE quotes.acceptances ADD COLUMN ip_country text,
  ADD COLUMN ip_region text,
  ADD COLUMN ip_city text,
  ADD CONSTRAINT acceptances_ip_country_check CHECK (ip_country ~ '^[A-Z]{2}$'),
  ADD CONSTRAINT acceptances_ip_region_check CHECK (char_length(ip_region) <= 200),
  ADD CONSTRAINT acceptances_ip_city_check CHECK (char_length(ip_city) <= 200);
