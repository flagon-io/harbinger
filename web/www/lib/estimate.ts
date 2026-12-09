// The pricing page's estimator: a month's bill from a few amounts, worked out from the same rates the page prints
// (pricing.ts). A workspace inside its free allowance pays nothing, not even the platform fee; past it, the fee and
// each meter's usage past the allowance, graduated. Kept free of Next.js and React so node --test runs it as it is.

import { examples, meterCost, meters, platformFeeUsd, type Usage } from "./pricing.ts";

/** One meter's part of a bill. */
export type Line = {
  id: string;
  name: string;
  usage: number;
  /** What it costs, its volume steps applied. */
  cost: number;
  /** What it would cost if every unit were at the first step's rate: what the step-downs save is the difference. */
  atBaseRate: number;
};

export type Estimate = {
  /** Every meter inside its free allowance: the workspace pays nothing. */
  free: boolean;
  /** The platform fee, if the workspace pays at all. */
  platformFee: number;
  /** The meters, in the page's order. */
  lines: readonly Line[];
  /** What the volume step-downs take off, already in the lines. */
  volumeSavings: number;
  total: number;
};

/** A month's bill for this usage, each meter in its own raw measure (records, GB, requests, dollars of AI). */
export function estimate(usage: Usage): Estimate {
  const lines = meters.map((m) => {
    const used = usage[m.id] ?? 0;
    const billable = Math.max(0, used - m.free) / m.unitSize;
    return { id: m.id, name: m.name, usage: used, cost: meterCost(m, used), atBaseRate: billable * m.tiers[0].rate };
  });
  const usageCost = lines.reduce((sum, l) => sum + l.cost, 0);
  const free = usageCost === 0;
  const platformFee = free ? 0 : platformFeeUsd;
  return {
    free,
    platformFee,
    lines,
    volumeSavings: lines.reduce((sum, l) => sum + l.atBaseRate - l.cost, 0),
    total: platformFee + usageCost,
  };
}

/**
 * What a month comes to under a spend cap: when the bill would pass the cap, the metered extras pause there. A cap
 * pauses only those, so the platform fee is the least it can hold a paying workspace to. No cap (null) leaves the bill
 * as it is.
 */
export function withCap(
  e: Pick<Estimate, "total" | "platformFee">,
  cap: number | null,
): { bill: number; paused: boolean } {
  if (cap === null || e.total <= cap) return { bill: e.total, paused: false };
  return { bill: Math.max(cap, e.platformFee), paused: true };
}

/** How each of the estimator's sliders reads its amount. */
export type Format = "count" | "gigabytes" | "dollars";

/** One slider: a meter, its label, and the amounts it stops at (a scale that grows, as usage does). */
export type Input = { id: string; label: string; format: Format; stops: readonly number[] };

const k = 1_000;
const M = 1_000_000;

export const inputs: readonly Input[] = [
  {
    id: "records",
    label: "Records kept",
    format: "count",
    stops: [0, 10 * k, 25 * k, 50 * k, 100 * k, 250 * k, 500 * k, M, 2.5 * M, 5 * M, 10 * M, 25 * M, 50 * M],
  },
  {
    id: "requests",
    label: "API and MCP requests a month",
    format: "count",
    stops: [0, 100 * k, 250 * k, 500 * k, M, 2.5 * M, 5 * M, 10 * M, 25 * M, 50 * M, 100 * M, 250 * M],
  },
  {
    id: "runs",
    label: "Automation runs a month",
    format: "count",
    stops: [0, 500, k, 2.5 * k, 5 * k, 10 * k, 25 * k, 50 * k, 100 * k, 250 * k, 500 * k, M, 2.5 * M],
  },
  {
    id: "email",
    label: "Notification emails a month",
    format: "count",
    stops: [0, 500, k, 2.5 * k, 5 * k, 10 * k, 25 * k, 50 * k, 100 * k, 250 * k, 500 * k, M],
  },
  {
    id: "storage",
    label: "File storage",
    format: "gigabytes",
    stops: [0, 1, 5, 10, 25, 50, 100, 250, 500, k, 2.5 * k, 5 * k, 10 * k],
  },
  {
    id: "audit",
    label: "Audit events kept past 90 days",
    format: "count",
    stops: [0, M, 5 * M, 10 * M, 20 * M, 50 * M, 100 * M, 250 * M, 500 * M, k * M],
  },
  {
    id: "ai",
    label: "AI, in model cost a month",
    format: "dollars",
    stops: [0, 0.5, 1, 2, 3, 5, 10, 20, 50, 100, 250, 500],
  },
];

/** Where a slider sits for an amount: the highest stop at or under it. */
export function stopIndex(input: Input, value: number): number {
  let index = 0;
  input.stops.forEach((stop, i) => {
    if (stop <= value) index = i;
  });
  return index;
}

// 4.75M, 25k, 1B: at most two decimals, none when they'd be zero.
function short(n: number): string {
  return String(Math.round(n * 100) / 100);
}

/** An amount as a slider says it: "25k", "4.75M", "10 GB", "1 TB", "$0.50". */
export function formatAmount(format: Format, value: number): string {
  if (format === "dollars") return usd(value, true);
  if (format === "gigabytes") return value >= k ? `${short(value / k)} TB` : `${short(value)} GB`;
  if (value >= k * M) return `${short(value / (k * M))}B`;
  if (value >= M) return `${short(value / M)}M`;
  if (value >= k) return `${short(value / k)}k`;
  return short(value);
}

/** Dollars, to the cent or to the dollar: "$31.56", "$32". */
export function usd(value: number, cents = false): string {
  return value.toLocaleString("en-US", {
    style: "currency",
    currency: "USD",
    minimumFractionDigits: cents ? 2 : 0,
    maximumFractionDigits: cents ? 2 : 0,
  });
}

/** Where the estimator starts, and what its buttons set: a workspace inside the allowance, then the page's examples. */
export const presets: readonly { name: string; usage: Usage }[] = [
  {
    name: "Just starting",
    usage: { records: 10 * k, storage: 1, requests: 100 * k, runs: 500, email: 500, ai: 0.5 },
  },
  ...examples.map((e) => ({ name: e.name, usage: e.usage })),
];
