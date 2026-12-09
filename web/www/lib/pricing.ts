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
 * The flat fee a paid workspace pays each month, once it has a card and goes past the free allowance: support,
 * billing and payment fees.
 */
export const platformFeeUsd = 25;

/** What we charge over our own cost, printed on the page. */
export const markups = {
  /** Platform usage: our infrastructure cost times this. */
  platform: 2.5,
  /** AI: our model cost plus this share of it. */
  ai: 0.4,
} as const;

/** How a markup reads on the page: "2.5× our cost", "cost plus 40%". */
export function markupLabel(kind: keyof typeof markups): string {
  return kind === "platform" ? `${markups.platform}× our infrastructure cost` : `Our cost plus ${markups.ai * 100}%`;
}

/** One step of a meter's volume pricing: usage up to `upTo` (the last step has none) at `rate`. */
export type Tier = { upTo: string | null; rate: string };

export type Meter = {
  name: string;
  /** What one unit of the rate is. */
  unit: string;
  markup: keyof typeof markups;
  /** Cheapest last: the rate drops at volume. Rates are "$X" until they're published. */
  tiers: readonly Tier[];
};

export const meters: readonly Meter[] = [
  {
    name: "Records",
    unit: "per 10k records a month",
    markup: "platform",
    tiers: [
      { upTo: "250k", rate: "$X" },
      { upTo: "2M", rate: "$X" },
      { upTo: null, rate: "$X" },
    ],
  },
  {
    name: "File storage",
    unit: "per GB a month",
    markup: "platform",
    tiers: [
      { upTo: "25 GB", rate: "$X" },
      { upTo: "250 GB", rate: "$X" },
      { upTo: null, rate: "$X" },
    ],
  },
  {
    name: "API and MCP requests",
    unit: "per 1M requests",
    markup: "platform",
    tiers: [
      { upTo: "3M", rate: "$X" },
      { upTo: "20M", rate: "$X" },
      { upTo: null, rate: "$X" },
    ],
  },
  {
    name: "Automation runs",
    unit: "per 1k runs",
    markup: "platform",
    tiers: [
      { upTo: "25k", rate: "$X" },
      { upTo: "250k", rate: "$X" },
      { upTo: null, rate: "$X" },
    ],
  },
  {
    name: "Notification email",
    unit: "per 1k emails",
    markup: "platform",
    tiers: [
      { upTo: "10k", rate: "$X" },
      { upTo: "100k", rate: "$X" },
      { upTo: null, rate: "$X" },
    ],
  },
  {
    name: "Audit log history past 90 days",
    unit: "per GB of stored history a month",
    markup: "platform",
    tiers: [
      { upTo: "10 GB", rate: "$X" },
      { upTo: null, rate: "$X" },
    ],
  },
  {
    name: "AI",
    unit: "per $1 of model cost",
    markup: "ai",
    tiers: [{ upTo: null, rate: `$${(1 + markups.ai).toFixed(2)}` }],
  },
];

/** Worked examples of a month's bill: estimates, to show the shape, not quotes. */
export const examples: readonly { name: string; usage: string; monthlyUsd: number }[] = [
  {
    name: "A small team",
    usage: "A little past the free allowance on records and requests, and some AI.",
    monthlyUsd: 32,
  },
  {
    name: "A growing team",
    usage: "Several modules in daily use, automations running, files piling up.",
    monthlyUsd: 75,
  },
  {
    name: "A large company",
    usage: "Millions of records and requests, years of audit history, AI every day.",
    monthlyUsd: 400,
  },
];
