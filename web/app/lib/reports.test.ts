import assert from "node:assert/strict";
import { test } from "node:test";

import {
  canChange,
  checkCards,
  chosenDashboard,
  type Dashboard,
  dashboardsPath,
  formatDuration,
  formatValue,
  fromMeasureChoice,
  isReportKey,
  measureChoice,
  rangeLabel,
  rangeWordsOf,
  type ReportDefinition,
  reportQuery,
  reportSearch,
  reportsPath,
} from "./reports.ts";

test("paths are the workspace's", () => {
  assert.equal(reportsPath("workspace_1"), "/workspaces/workspace_1/reports");
  assert.equal(reportsPath("workspace_1", "production"), "/workspaces/workspace_1/reports/production");
  assert.equal(dashboardsPath("w", "dash_1", "card-values"), "/workspaces/w/dashboards/dash_1/card-values");
});

test("a report key is plain words", () => {
  assert.ok(isReportKey("route-efficiency"));
  assert.ok(!isReportKey("../secrets"));
  assert.ok(!isReportKey("Production"));
});

test("a report's query keeps only what's well formed, in a fixed order", () => {
  const q = reportQuery({ from: "2026-12-01", to: "nope", group_by: "technician", service: ["a", "b"], x: "y" });
  assert.deepEqual(q, { from: "2026-12-01", group_by: "technician" });
  assert.equal(reportSearch({ group_by: "day", from: "2026-12-01" }), "?from=2026-12-01&group_by=day");
  assert.equal(reportSearch({}), "");
});

test("values read in their unit", () => {
  assert.equal(formatValue(12500, "money", "USD"), "$125.00");
  assert.equal(formatValue(0.825, "ratio"), "82.5%");
  assert.equal(formatValue(1234, "count"), "1,234");
  assert.equal(formatValue(5400, "seconds"), "1 h 30 min");
  assert.equal(formatDuration(300), "5 min");
  assert.equal(formatDuration(7200), "2 h");
});

test("ranges read in words", () => {
  assert.equal(rangeLabel("last_30_days"), "Last 30 days");
  assert.equal(rangeWordsOf("2026-12-10", "2026-12-10"), "Dec 10, 2026");
  assert.equal(rangeWordsOf("2026-12-01", "2026-12-10"), "Dec 1, 2026 to Dec 10, 2026");
});

const production: ReportDefinition = {
  key: "production",
  name: "Production",
  description: "",
  version: "1",
  measures: [{ key: "revenue", label: "Revenue", unit: "money", definition: "" }],
  group_bys: [{ key: "technician", label: "Technician" }],
  default_group_by: "day",
  filters: [],
  chart: "bar",
  available: true,
  unavailable_reason: "",
};

test("cards are checked against the reports offered", () => {
  assert.deepEqual(
    checkCards([{ report: "production", measure: "revenue", group_by: null, range: "today" }], [production]),
    {
      ok: true,
    },
  );
  const res = checkCards([{ report: "production", measure: "visits", group_by: "zone", range: "today" }], [production]);
  assert.equal(res.ok, false);
  assert.ok(!res.ok && res.errors["cards.0.measure"]);
  assert.ok(!checkCards([], [production]).ok);
});

test("a measure choice goes both ways", () => {
  assert.deepEqual(fromMeasureChoice(measureChoice("route-efficiency", "stops")), {
    report: "route-efficiency",
    measure: "stops",
  });
  assert.equal(fromMeasureChoice("nothing"), null);
});

const dash = (id: string, is_default: boolean, owner_id: string | null): Dashboard => ({
  id,
  name: id,
  is_default,
  owner_id,
  cards: [],
  version: 1,
  created_at: "",
  updated_at: "",
});

test("the default dashboard is shown unless another is asked for", () => {
  const all = [dash("dash_mine", false, "user_1"), dash("dash_default", true, null)];
  assert.equal(chosenDashboard(all, undefined)?.id, "dash_default");
  assert.equal(chosenDashboard(all, "dash_mine")?.id, "dash_mine");
  assert.equal(chosenDashboard(all, "dash_gone")?.id, "dash_default");
});

test("one's own dashboard is one's to change; the default is its managers'", () => {
  assert.ok(canChange(dash("a", false, "user_1"), "user_1", false));
  assert.ok(!canChange(dash("a", false, "user_2"), "user_1", true));
  assert.ok(canChange(dash("d", true, null), "user_1", true));
  assert.ok(!canChange(dash("d", true, null), "user_1", false));
});
