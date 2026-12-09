// Harbinger Cloud's pricing, as the pricing page shows it (docs/product/pricing.md says the same, in words). There are
// no plans: every workspace gets a free allowance each month; past it, a paid workspace pays a flat platform fee plus
// its usage, metered at our cost times a markup we print. Every feature is on for everyone. Kept free of Next.js and
// React so node --test runs it as it is.

/** What every workspace gets free, every month. */
export const freeAllowance: readonly { name: string; amount: string }[] = [
  { name: "Records", amount: "25k" },
  { name: "File storage", amount: "1 GB" },
  { name: "API and MCP requests", amount: "250k a month" },
  { name: "Automation runs", amount: "1k a month" },
  { name: "Notification email", amount: "1k a month" },
  { name: "Audit log history", amount: "90 days" },
  { name: "AI", amount: "$0.50 of model cost a month" },
];

/**
 * The flat fee a paid workspace pays each month, once it has a card and goes past the free allowance: running
 * and billing the workspace, payment fees included. It buys no support level: every workspace gets the same community
 * support, and dedicated support is Enterprise's.
 */
export const platformFeeUsd = 25;

/**
 * What we charge over our own cost, printed on the page. Platform usage, what we run ourselves, is our cost times
 * 2.5, stepping down to 2 and then 1.6 at volume. Anything we buy and resell as it is (AI and email now, SMS later)
 * is our cost plus 40%.
 */
export const markups = {
  platform: [2.5, 2, 1.6],
  passThrough: 0.4,
} as const;

export type MarkupKind = keyof typeof markups;

/** How a markup reads on the page. */
export function markupLabel(kind: MarkupKind): string {
  return kind === "platform"
    ? `${markups.platform[0]}× our cost, stepping down to ${markups.platform[1]}× and ${markups.platform[2]}× at volume`
    : `Our cost plus ${Math.round(markups.passThrough * 100)}%`;
}

/**
 * One step of a meter's volume pricing. `upTo` counts billable usage, in the meter's own units, past the free
 * allowance (the last step has none); `rate` is US dollars per unit.
 */
export type Tier = { upTo: number | null; range: string; rate: number };

export type Meter = {
  id: string;
  name: string;
  /** What one unit of the rate is, as the page says it. */
  unit: string;
  /** How much of the meter's raw measure makes one unit (a million requests, 10k records). */
  unitSize: number;
  /** The free allowance, in the raw measure. */
  free: number;
  markup: MarkupKind;
  /** Graduated: each step's usage at its own rate, cheapest last. */
  tiers: readonly Tier[];
};

const M = 1_000_000;

export const meters: readonly Meter[] = [
  {
    id: "requests",
    name: "API and MCP requests",
    unit: "per million requests",
    unitSize: M,
    free: 250_000,
    markup: "platform",
    tiers: [
      { upTo: 10, range: "Up to 10M", rate: 6 },
      { upTo: 100, range: "10M to 100M", rate: 5 },
      { upTo: null, range: "Past 100M", rate: 4 },
    ],
  },
  {
    id: "records",
    name: "Records",
    unit: "per 10k records a month",
    unitSize: 10_000,
    free: 25_000,
    markup: "platform",
    tiers: [
      { upTo: 100, range: "Up to 1M", rate: 0.05 },
      { upTo: 1_000, range: "1M to 10M", rate: 0.04 },
      { upTo: null, range: "Past 10M", rate: 0.03 },
    ],
  },
  {
    id: "storage",
    name: "File storage",
    unit: "per GB a month",
    unitSize: 1,
    free: 1,
    markup: "platform",
    tiers: [
      { upTo: 1_000, range: "Up to 1 TB", rate: 0.05 },
      { upTo: 10_000, range: "1 TB to 10 TB", rate: 0.04 },
      { upTo: null, range: "Past 10 TB", rate: 0.03 },
    ],
  },
  {
    id: "runs",
    name: "Automation runs",
    unit: "per 10k runs",
    unitSize: 10_000,
    free: 1_000,
    markup: "platform",
    tiers: [
      { upTo: 100, range: "Up to 1M", rate: 1.25 },
      { upTo: 1_000, range: "1M to 10M", rate: 1 },
      { upTo: null, range: "Past 10M", rate: 0.8 },
    ],
  },
  {
    id: "audit",
    name: "Audit history past 90 days",
    unit: "per million stored events a month",
    unitSize: M,
    free: 0,
    markup: "platform",
    tiers: [
      { upTo: 100, range: "Up to 100M", rate: 1 },
      { upTo: 1_000, range: "100M to 1B", rate: 0.8 },
      { upTo: null, range: "Past 1B", rate: 0.6 },
    ],
  },
  {
    id: "email",
    name: "Notification email",
    unit: "per 1,000 emails",
    unitSize: 1_000,
    free: 1_000,
    markup: "passThrough",
    tiers: [
      { upTo: 100, range: "Up to 100k", rate: 1 },
      { upTo: 1_000, range: "100k to 1M", rate: 0.8 },
      { upTo: null, range: "Past 1M", rate: 0.65 },
    ],
  },
  {
    id: "ai",
    name: "AI",
    unit: "per $1 of model cost, at the providers' published prices",
    unitSize: 1,
    free: 0.5,
    markup: "passThrough",
    tiers: [{ upTo: null, range: "Any amount", rate: 1 + markups.passThrough }],
  },
];

/** A rate as the page shows it: dollars to the cent. */
export function rateLabel(rate: number): string {
  return `$${rate.toFixed(2)}`;
}

/** What a month of one meter costs, for usage in its raw measure: past the allowance, each step at its own rate. */
export function meterCost(meter: Meter, usage: number): number {
  let billable = Math.max(0, usage - meter.free) / meter.unitSize;
  let cost = 0;
  let from = 0;
  for (const tier of meter.tiers) {
    const size = tier.upTo === null ? billable : Math.min(billable, tier.upTo - from);
    cost += size * tier.rate;
    billable -= size;
    if (tier.upTo !== null) from = tier.upTo;
    if (billable <= 0) break;
  }
  return cost;
}

export type Usage = Partial<Record<string, number>>;

/** A month's bill for a paid workspace: the platform fee plus every meter. */
export function monthlyCost(usage: Usage): number {
  return platformFeeUsd + meters.reduce((sum, m) => sum + meterCost(m, usage[m.id] ?? 0), 0);
}

/** Worked examples of a month's bill, computed from the rates: estimates, to show the shape, not quotes. */
export const examples: readonly { name: string; usage: Usage; summary: string }[] = [
  {
    name: "A small team",
    summary: "75k records, 10 GB of files, 1M requests, 5k automation runs, 2k emails and $1 of AI.",
    usage: { records: 75_000, storage: 10, requests: M, runs: 5_000, email: 2_000, ai: 1 },
  },
  {
    name: "A growing team",
    summary: "1M records, 100 GB of files, 4.75M requests, 50k runs, 5k emails and $3 of AI.",
    usage: { records: M, storage: 100, requests: 4_750_000, runs: 50_000, email: 5_000, ai: 3 },
  },
  {
    name: "A large company",
    summary:
      "10M records, 1 TB of files, 28M requests, 500k runs, 27k emails, 20M events of older audit history and $20 of AI.",
    usage: {
      records: 10 * M,
      storage: 1_000,
      requests: 28 * M,
      runs: 500_000,
      email: 27_000,
      audit: 20 * M,
      ai: 20,
    },
  },
];

/** An example's bill, rounded to the dollar, as the page says it ("about $32"). */
export function exampleCost(example: (typeof examples)[number]): number {
  return Math.round(monthlyCost(example.usage));
}
