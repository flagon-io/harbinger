-- Local Postgres's roles and databases, as every environment has them (on Fly, Managed Postgres's own users stand in
-- for the two roles: docs/engineering/deployment.md). Runs once, when the container's volume is first created.
--
--   harbinger_owner  owns the databases, each service's schema and its tables, and runs migrations (harbinger migrate).
--   harbinger_app    what the API connects as: rows only, never tables, and never past row-level security
--                    (NOSUPERUSER NOBYPASSRLS, which database.Open checks).
--
-- harbinger is for `make dev`; harbinger_test for `make test`, so tests never touch what you're working with.

CREATE ROLE harbinger_owner LOGIN PASSWORD 'harbinger_owner' NOSUPERUSER NOBYPASSRLS;
CREATE ROLE harbinger_app LOGIN PASSWORD 'harbinger_app' NOSUPERUSER NOBYPASSRLS;

CREATE DATABASE harbinger OWNER harbinger_owner;
CREATE DATABASE harbinger_test OWNER harbinger_owner;

REVOKE ALL ON DATABASE harbinger FROM PUBLIC;
REVOKE ALL ON DATABASE harbinger_test FROM PUBLIC;
GRANT CONNECT ON DATABASE harbinger, harbinger_test TO harbinger_app;

-- Nothing lives in public: each service has its own schema.
\connect harbinger
REVOKE ALL ON SCHEMA public FROM PUBLIC;
\connect harbinger_test
REVOKE ALL ON SCHEMA public FROM PUBLIC;
