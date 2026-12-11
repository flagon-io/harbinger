-- What each workspace's AI cost this month, across the install (docs/engineering/assistant.md#what-it-costs): the
-- aggregate the ai service publishes for the operators' console, which ranks workspaces by what their AI costs. A
-- report across every workspace is an aggregate its owning service keeps, never a reader across tenants
-- (docs/engineering/operators.md#decided-and-when-to-revisit): so this holds only a workspace's ID, the month, and its
-- counts and costs, metered and not, never who asked, what, or on which model. Global, as tenants' workspace
-- directory is, since the operators' ranking reads across workspaces.
--
-- Its rows follow ai.usage alone, by the triggers below, in the statement that records or deletes usage: so no path
-- can record a call and leave the month behind, and a deleted workspace's purge empties its rows here as it empties
-- its usage. A month is the calendar's, in UTC, as billing's is (services/billing/month.go).
--
-- The backfill reads as the owner, past row-level security for that statement alone: the policy is forced again
-- before the transaction ends.
--
-- Expand only: a new table, filled by triggers the code before this one never sees.

-- +goose Up
CREATE TABLE ai.monthly_costs (
  workspace_id uuid NOT NULL,
  -- The month's first day, in UTC.
  month date NOT NULL,
  calls bigint NOT NULL,
  metered_calls bigint NOT NULL,
  -- Calls on a model with no price: their cost is unknown, never zero.
  unpriced_calls bigint NOT NULL,
  -- Millionths of a US dollar, at the providers' published prices: the workspace's own work, and setup and help.
  metered_cost_micros bigint NOT NULL,
  unmetered_cost_micros bigint NOT NULL,
  cost_micros bigint NOT NULL GENERATED ALWAYS AS (metered_cost_micros + unmetered_cost_micros) STORED,
  CONSTRAINT monthly_costs_pkey PRIMARY KEY (month, workspace_id),
  CONSTRAINT monthly_costs_month_check CHECK (extract(day FROM month) = 1)
);

-- The ranking: a month's workspaces, costing most first.
CREATE INDEX monthly_costs_month_cost_micros_idx ON ai.monthly_costs (month, cost_micros DESC, workspace_id);

-- +goose StatementBegin
CREATE FUNCTION ai.count_usage() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO ai.monthly_costs AS m (workspace_id, month, calls, metered_calls, unpriced_calls, metered_cost_micros,
                                     unmetered_cost_micros)
  SELECT tenant_id, date_trunc('month', created_at AT TIME ZONE 'UTC')::date, count(*), count(*) FILTER (WHERE metered),
         count(*) FILTER (WHERE NOT priced), coalesce(sum(cost_micros) FILTER (WHERE metered), 0),
         coalesce(sum(cost_micros) FILTER (WHERE NOT metered), 0)
  FROM added GROUP BY 1, 2
  ON CONFLICT (month, workspace_id) DO UPDATE
  SET calls = m.calls + excluded.calls, metered_calls = m.metered_calls + excluded.metered_calls,
      unpriced_calls = m.unpriced_calls + excluded.unpriced_calls,
      metered_cost_micros = m.metered_cost_micros + excluded.metered_cost_micros,
      unmetered_cost_micros = m.unmetered_cost_micros + excluded.unmetered_cost_micros;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION ai.uncount_usage() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  UPDATE ai.monthly_costs m
  SET calls = m.calls - g.calls, metered_calls = m.metered_calls - g.metered_calls,
      unpriced_calls = m.unpriced_calls - g.unpriced_calls,
      metered_cost_micros = m.metered_cost_micros - g.metered_cost_micros,
      unmetered_cost_micros = m.unmetered_cost_micros - g.unmetered_cost_micros
  FROM (SELECT tenant_id, date_trunc('month', created_at AT TIME ZONE 'UTC')::date AS month, count(*) AS calls,
               count(*) FILTER (WHERE metered) AS metered_calls, count(*) FILTER (WHERE NOT priced) AS unpriced_calls,
               coalesce(sum(cost_micros) FILTER (WHERE metered), 0) AS metered_cost_micros,
               coalesce(sum(cost_micros) FILTER (WHERE NOT metered), 0) AS unmetered_cost_micros
        FROM gone GROUP BY 1, 2) g
  WHERE m.workspace_id = g.tenant_id AND m.month = g.month;
  -- A month with no calls left is no row.
  DELETE FROM ai.monthly_costs m
  WHERE m.calls <= 0
    AND (m.month, m.workspace_id) IN (SELECT DISTINCT date_trunc('month', created_at AT TIME ZONE 'UTC')::date, tenant_id
                                      FROM gone);
  RETURN NULL;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER usage_counted AFTER INSERT ON ai.usage REFERENCING NEW TABLE AS added
  FOR EACH STATEMENT EXECUTE FUNCTION ai.count_usage();

CREATE TRIGGER usage_uncounted AFTER DELETE ON ai.usage REFERENCING OLD TABLE AS gone
  FOR EACH STATEMENT EXECUTE FUNCTION ai.uncount_usage();

ALTER TABLE ai.usage NO FORCE ROW LEVEL SECURITY;
INSERT INTO ai.monthly_costs (workspace_id, month, calls, metered_calls, unpriced_calls, metered_cost_micros,
                              unmetered_cost_micros)
SELECT tenant_id, date_trunc('month', created_at AT TIME ZONE 'UTC')::date, count(*), count(*) FILTER (WHERE metered),
       count(*) FILTER (WHERE NOT priced), coalesce(sum(cost_micros) FILTER (WHERE metered), 0),
       coalesce(sum(cost_micros) FILTER (WHERE NOT metered), 0)
FROM ai.usage GROUP BY 1, 2;
ALTER TABLE ai.usage FORCE ROW LEVEL SECURITY;
