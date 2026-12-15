-- Stored queries (internal/filter, docs/engineering/filters.md#lists-sorting-and-paging), in the service's own schema:
-- this file runs in each schema that keeps them, with that schema as its search path. A QUERY to an object's list is
-- kept here, so its URL (.../queries/{queryId}) runs it again by a plain GET, and its pages' Link points there: the
-- filter never lands in a URL or a log. The ID is a hash of the list's operation and the normalized query, so the same
-- query is the same row; a row unused for 24 hours is gone, cleared a few at a time as queries are stored.
--
-- A query is the tenant's data, so its rows are the tenant's: tenant_id leading every index, and row-level security
-- enabled and forced.

-- +goose Up
CREATE TABLE stored_queries (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL,
  operation text NOT NULL,
  query text NOT NULL,
  used_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT stored_queries_pkey PRIMARY KEY (tenant_id, id),
  CONSTRAINT stored_queries_operation_check CHECK (char_length(operation) BETWEEN 1 AND 200),
  CONSTRAINT stored_queries_query_check CHECK (octet_length(query) <= 131072)
);

-- Clearing those unused for 24 hours.
CREATE INDEX stored_queries_used_at_idx ON stored_queries (tenant_id, used_at);

ALTER TABLE stored_queries ENABLE ROW LEVEL SECURITY;
ALTER TABLE stored_queries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON stored_queries
  USING (tenant_id = current_setting('app.tenant_id')::uuid)
  WITH CHECK (tenant_id = current_setting('app.tenant_id')::uuid);

-- +goose Down
DROP TABLE stored_queries;
