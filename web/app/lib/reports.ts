// Reports and dashboards (services/reporting), as the API answers them, and what the pages make of them: the paths,
// a report's query, a value in its unit, a card's range in words. Kept free of Next.js, so node --test runs it as it is.

import { formatAmount } from "./money.ts";

/** What a measure counts in: a count, an amount in the result's currency (minor units), a share (0 to 1), seconds, or a quantity. */
export type MeasureUnit = "count" | "money" | "ratio" | "seconds" | "quantity";

/** One number a report gives, with what it means: its definition, written once in the API. */
export type Measure = { key: string; label: string; unit: MeasureUnit; definition: string };

/** A report, as GET /reports lists it: what it measures, how it can be grouped and filtered, and whether it's built. */
export type ReportDefinition = {
  key: string;
  name: string;
  description: string;
  version: string;
  measures: Measure[];
  group_bys: { key: string; label: string }[];
  default_group_by: string;
  filters: { key: string; label: string }[];
  chart: "bar" | "line";
  available: boolean;
  unavailable_reason: string;
};

/** One row of a report: what it's grouped by, and its measures' values. */
export type ReportRow = { key: string; label: string; values: Record<string, number> };

/** A report run over a range, grouped one way. */
export type ReportResult = {
  report: string;
  name: string;
  from: string;
  to: string;
  group_by: string;
  version: string;
  currency: string;
  measures: Measure[];
  rows: ReportRow[];
  totals: Record<string, number>;
  as_of: string | null;
};

/** The ranges a dashboard's card covers, always up to today. */
export const RANGES = ["today", "last_7_days", "last_30_days", "last_90_days", "this_month", "this_year"] as const;
export type Range = (typeof RANGES)[number];

/** A dashboard's card: one measure of one report, over a range, perhaps grouped. */
export type DashboardCard = { report: string; measure: string; group_by: string | null; range: Range };

export type Dashboard = {
  id: string;
  name: string;
  is_default: boolean;
  owner_id: string | null;
  cards: DashboardCard[];
  version: number;
  created_at: string;
  updated_at: string;
};

/** A card's value, as GET /dashboards/{id}/card-values gives it, in the order of the cards. */
export type CardValue = {
  report: string;
  measure: string;
  label: string;
  unit: MeasureUnit;
  currency: string;
  from: string;
  to: string;
  value: number;
  series: { key: string; label: string; value: number }[];
};

export const reportsPath = (workspaceId: string, key?: string) =>
  `/workspaces/${workspaceId}/reports` + (key ? `/${encodeURIComponent(key)}` : "");

export const dashboardsPath = (workspaceId: string, id?: string, sub?: string) =>
  `/workspaces/${workspaceId}/dashboards` + (id ? `/${id}` : "") + (sub ? `/${sub}` : "");

/** A report's key as a URL may carry one: lowercase words and hyphens, nothing that could be a path. */
export function isReportKey(s: string): boolean {
  return /^[a-z][a-z0-9-]{0,63}$/.test(s);
}

/** What a report is asked for: a range of days, a grouping, and its filters. */
export type ReportQuery = { from?: string; to?: string; group_by?: string; technician_id?: string; service?: string };

const DAY = /^\d{4}-\d{2}-\d{2}$/;

/** The report's query from a page's search parameters: only what's well formed, the rest left to the API's defaults. */
export function reportQuery(params: Record<string, string | string[] | undefined>): ReportQuery {
  const one = (name: string) => {
    const v = params[name];
    return typeof v === "string" ? v.trim() : "";
  };
  const out: ReportQuery = {};
  for (const name of ["from", "to"] as const) {
    if (DAY.test(one(name))) out[name] = one(name);
  }
  for (const name of ["group_by", "technician_id", "service"] as const) {
    const v = one(name);
    if (v !== "" && v.length <= 200) out[name] = v;
  }
  return out;
}

/** The query string of a report's query, its parameters in a fixed order, or "" for none. */
export function reportSearch(q: ReportQuery): string {
  const params = new URLSearchParams();
  for (const name of ["from", "to", "group_by", "technician_id", "service"] as const) {
    if (q[name]) params.set(name, q[name]);
  }
  const s = params.toString();
  return s ? `?${s}` : "";
}

/** A value in its measure's unit, as people read it: money in the currency, a ratio as a percentage, seconds as time. */
export function formatValue(value: number, unit: MeasureUnit, currency = "", locale = "en-US"): string {
  if (!Number.isFinite(value)) return "—";
  switch (unit) {
    case "money":
      return currency ? formatAmount({ amount: value, currency }, locale) : value.toLocaleString(locale);
    case "ratio":
      return new Intl.NumberFormat(locale, { style: "percent", maximumFractionDigits: 1 }).format(value);
    case "seconds":
      return formatDuration(value);
    case "quantity":
      return value.toLocaleString(locale, { maximumFractionDigits: 2 });
    default:
      return Math.round(value).toLocaleString(locale);
  }
}

/** Seconds as hours and minutes: 5400 as "1 h 30 min", 300 as "5 min". */
export function formatDuration(seconds: number): string {
  const minutes = Math.round(Math.abs(seconds) / 60);
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  const sign = seconds < 0 ? "-" : "";
  if (h === 0) return `${sign}${m} min`;
  return m === 0 ? `${sign}${h} h` : `${sign}${h} h ${m} min`;
}

const rangeWords: Record<Range, string> = {
  today: "Today",
  last_7_days: "Last 7 days",
  last_30_days: "Last 30 days",
  last_90_days: "Last 90 days",
  this_month: "This month",
  this_year: "This year",
};

/** A card's range in words. */
export function rangeLabel(range: string): string {
  return rangeWords[range as Range] ?? range;
}

/** Whether s is one of the ranges a card may cover. */
export function isRange(s: string): s is Range {
  return (RANGES as readonly string[]).includes(s);
}

/** A day (YYYY-MM-DD) as people read it, without moving it across a zone: "Dec 10, 2026". */
export function formatDay(day: string, locale = "en-US"): string {
  if (!DAY.test(day)) return day;
  const [y, m, d] = day.split("-").map(Number);
  return new Intl.DateTimeFormat(locale, { month: "short", day: "numeric", year: "numeric", timeZone: "UTC" }).format(
    new Date(Date.UTC(y, m - 1, d)),
  );
}

/** The range a result covers, in words: one day, or from one to the other. */
export function rangeWordsOf(from: string, to: string): string {
  return from === to ? formatDay(from) : `${formatDay(from)} to ${formatDay(to)}`;
}

/**
 * The cards a dashboard form built, checked against the reports offered: each names an available report's measure, a
 * grouping it offers (or none) and a range. What's wrong is said per card, by its place.
 */
export function checkCards(
  cards: DashboardCard[],
  reports: ReportDefinition[],
): { ok: true } | { ok: false; errors: Record<string, string> } {
  const errors: Record<string, string> = {};
  if (cards.length === 0) {
    errors.cards = "Add a card: one number from a report.";
  }
  if (cards.length > 24) {
    errors.cards = "A dashboard holds 24 cards at most.";
  }
  cards.forEach((c, i) => {
    const report = reports.find((r) => r.key === c.report && r.available);
    if (!report) {
      errors[`cards.${i}.report`] = "Choose a report.";
    } else if (!report.measures.some((m) => m.key === c.measure)) {
      errors[`cards.${i}.measure`] = "Choose one of the report's measures.";
    } else if (c.group_by !== null && !report.group_bys.some((g) => g.key === c.group_by)) {
      errors[`cards.${i}.group_by`] = "Choose one of the report's groupings, or none.";
    }
    if (!isRange(c.range)) {
      errors[`cards.${i}.range`] = "Choose a range.";
    }
  });
  return Object.keys(errors).length === 0 ? { ok: true } : { ok: false, errors };
}

/** A measure's key and its report's as one choice's value ("production:revenue"), and back. */
export const measureChoice = (report: string, measure: string) => `${report}:${measure}`;
export function fromMeasureChoice(value: string): { report: string; measure: string } | null {
  const i = value.indexOf(":");
  return i > 0 && i < value.length - 1 ? { report: value.slice(0, i), measure: value.slice(i + 1) } : null;
}

/** The dashboard a page shows: the one asked for, else the workspace's default, else the first. */
export function chosenDashboard(dashboards: Dashboard[], id: string | undefined): Dashboard | undefined {
  return (
    (id ? dashboards.find((d) => d.id === id) : undefined) ?? dashboards.find((d) => d.is_default) ?? dashboards[0]
  );
}

/** Whether this person may change a dashboard: their own, or the default when they manage the workspace. */
export function canChange(d: Dashboard, userId: string | undefined, manages: boolean): boolean {
  return d.is_default ? manages : d.owner_id !== null && d.owner_id === userId;
}
