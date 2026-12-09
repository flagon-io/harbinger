#!/bin/sh
# Harbinger's roles and database, made once, when Postgres's volume is new (compose.yml mounts this into
# /docker-entrypoint-initdb.d). The same as any install's (the self-hosting guide's "Postgres"):
#
#   harbinger_owner  owns the database, each service's schema and its tables, and runs `harbinger migrate`.
#   harbinger_app    what the API connects as: rows only, never tables, and never past row-level security.
#
# The passwords are psql variables, so no password is ever part of the SQL's text.
set -eu

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres \
  -v owner_password="$HARBINGER_OWNER_PASSWORD" -v app_password="$HARBINGER_APP_PASSWORD" <<'SQL'
CREATE ROLE harbinger_owner LOGIN PASSWORD :'owner_password' NOSUPERUSER NOBYPASSRLS;
CREATE ROLE harbinger_app LOGIN PASSWORD :'app_password' NOSUPERUSER NOBYPASSRLS;
CREATE DATABASE harbinger OWNER harbinger_owner;
REVOKE ALL ON DATABASE harbinger FROM PUBLIC;
GRANT CONNECT ON DATABASE harbinger TO harbinger_app;
\connect harbinger
REVOKE ALL ON SCHEMA public FROM PUBLIC;
SQL
