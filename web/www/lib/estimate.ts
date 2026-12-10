// The pricing page's estimator: a month's bill from a few amounts, worked out from the same rates the page prints
// (pricing.ts), and the plan it implies. Inside the free allowance, Free works and the month is $0; past it, pay as you
// go, where the month is its usage past the allowance, graduated, or the monthly minimum if that's more: the minimum
// is usage credit, never added on top. Kept free of Next.js and React so node --test runs it as it is.

import {
  defaultSpendCapUsd,
  examples,
  meterCost,
  meters,
  monthlyCost,
  monthlyMinimumUsd,
  type PlanId,
  type Usage,
} from "./pricing.ts";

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
  /** The plan this usage needs: Free while every meter is inside its allowance, pay as you go past it. */
  plan: PlanId;
  /** The meters, in the page's order. */
  lines: readonly Line[];
  /** Usage past the free allowance, every line added up. */
  usage: number;
  /** The plan's monthly minimum: none on Free. */
  minimum: number;
  /** The part of the minimum the usage doesn't use: credit paid for, not spent. */
  unusedCredit: number;
  /** What the volume step-downs take off the month, past the minimum (below it, they change nothing). */
  volumeSavings: number;
  total: number;
};

// A pay-as-you-go month for this much usage: the usage, or the minimum if that's more.
const month = (usage: number) => Math.max(monthlyMinimumUsd, usage);

/** A month's bill for this usage, each meter in its own raw measure (records, GB, requests, dollars of AI). */
export function estimate(usage: Usage): Estimate {
  const lines = meters.map((m) => {
    const used = usage[m.id] ?? 0;
    const billable = Math.max(0, used - m.free) / m.unitSize;
    return { id: m.id, name: m.name, usage: used, cost: meterCost(m, used), atBaseRate: billable * m.tiers[0].rate };
  });
  const used = lines.reduce((sum, l) => sum + l.cost, 0);
  if (used === 0) {
    return { plan: "free", lines, usage: 0, minimum: 0, unusedCredit: 0, volumeSavings: 0, total: 0 };
  }
  const atBaseRate = lines.reduce((sum, l) => sum + l.atBaseRate, 0);
  return {
    plan: "payg",
    lines,
    usage: used,
    minimum: monthlyMinimumUsd,
    unusedCredit: Math.max(0, monthlyMinimumUsd - used),
    volumeSavings: month(atBaseRate) - month(used),
    total: month(used),
  };
}

/**
 * What a month comes to under a spend cap: when usage would pass the cap, the metered extras pause there. A cap can't
 * go below the plan's minimum, so one set under it counts as the minimum (`cap` is the cap that applies). Free bills
 * nothing, so there's nothing to cap; no cap (null) leaves the bill as it is.
 */
export function withCap(
  e: Pick<Estimate, "usage" | "minimum" | "total">,
  cap: number | null,
): { bill: number; paused: boolean; cap: number | null } {
  if (cap === null) return { bill: e.total, paused: false, cap: null };
  const applied = Math.max(cap, e.minimum);
  if (e.usage <= applied) return { bill: e.total, paused: false, cap: applied };
  return { bill: applied, paused: true, cap: applied };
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
    id: "envelopes",
    label: "Envelopes sent for signature a month",
    format: "count",
    stops: [0, 5, 10, 25, 50, 100, 250, 500, k, 2.5 * k, 5 * k],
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

/**
 * Where the estimator starts, and what its buttons set: a workspace inside the allowance, then the page's examples,
 * each with the spend cap it comes with. A workspace starts at pay as you go's default cap; an example that passes it
 * has lifted its cap (null), so the estimate shows its whole month, the one the docs quote, not a month paused.
 */
export const presets: readonly { name: string; usage: Usage; cap: number | null }[] = [
  {
    name: "Just starting",
    usage: { records: 10 * k, storage: 1, requests: 100 * k, runs: 500, email: 500, ai: 0.5 },
    cap: defaultSpendCapUsd,
  },
  ...examples.map((e) => ({
    name: e.name,
    usage: e.usage,
    cap: monthlyCost(e.usage) > defaultSpendCapUsd ? null : defaultSpendCapUsd,
  })),
];

/** How the estimator's cap field reads a cap: empty is no cap. */
export function capText(cap: number | null): string {
  return cap === null ? "" : String(cap);
}

/** What the estimator's cap field says, as a cap: empty, or not a number, is no cap; never below nothing. */
export function parseCap(text: string): number | null {
  const n = Number(text);
  return text.trim() === "" || !Number.isFinite(n) ? null : Math.max(0, n);
}
