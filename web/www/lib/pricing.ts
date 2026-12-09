// Harbinger Cloud's pricing, as the pricing page shows it (docs/product/pricing.md says the same, in words). Two
// plans, which differ in capacity, never in features: Free, the monthly allowance as a hard ceiling, and pay as you
// go, the same allowance and then usage, metered at our cost times a markup we print, for a monthly minimum that is
// all usage credit. Packages sell service and commitments on top, never features. Kept free of Next.js and React so
// node --test runs it as it is.

/** What every workspace gets free, every month, on either plan. */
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
 * The least a pay-as-you-go month costs, all of it usage credit: a month's bill is this or the usage past the free
 * allowance, whichever is more, never the two added up. It covers running and billing the workspace, payment fees
 * included.
 */
export const monthlyMinimumUsd = 25;

/**
 * The most members a Free workspace can have, its owner included. Pending invitations count; apps and MCP connections
 * aren't people, so they don't. Pay as you go has no cap, and never prices per seat. Moving to Free removes no one: a
 * workspace over the cap keeps everyone, and can't add or invite anyone until it's under the cap again.
 */
export const freeMemberCap = 3;

/** The spend cap a new pay-as-you-go workspace starts with, so a mistake can't run up a surprise bill. */
export const defaultSpendCapUsd = 100;

export type PlanId = "free" | "payg";

export type Plan = {
  id: PlanId;
  name: string;
  /** The price, as the card heads it, and the line beside it. */
  price: string;
  priceNote: string;
  summary: string;
  /** The least a month costs on it, in US dollars. */
  minimumUsd: number;
  /** Whether it needs billing set up (a card). */
  needsCard: boolean;
  /** What happens to metered usage past the free allowance. */
  pastAllowance: "pauses" | "billed";
  /** The most members a workspace on it can have, pending invitations included; null when there's no cap. */
  members: number | null;
  points: readonly string[];
  /** What starting on it takes, under its call to action. */
  note: string;
};

export const plans: readonly Plan[] = [
  {
    id: "free",
    name: "Free",
    price: "$0",
    priceNote: "a month",
    summary: "The free allowance, as a ceiling. Nothing is ever billed.",
    minimumUsd: 0,
    needsCard: false,
    pastAllowance: "pauses",
    members: freeMemberCap,
    points: [
      "The free allowance, every month",
      `Every feature, for up to ${freeMemberCap} members`,
      "At the ceiling, metered usage pauses until next month. Nothing is deleted.",
    ],
    note: "No card.",
  },
  {
    id: "payg",
    name: "Pay as you go",
    price: `$${monthlyMinimumUsd}`,
    priceNote: "a month, all of it usage credit",
    summary: "The same allowance, then usage past it at the printed rates.",
    minimumUsd: monthlyMinimumUsd,
    needsCard: true,
    pastAllowance: "billed",
    members: null,
    points: [
      "The free allowance, every month, then usage at the printed rates",
      "Unlimited members, never priced per seat",
      `A month costs $${monthlyMinimumUsd} or your usage, whichever is more, never both`,
      `A spend cap from the start: $${defaultSpendCapUsd}, until you change it`,
    ],
    note: "Add a card when you want to go past the ceiling.",
  },
];

/** Where the two plans differ: capacity and care, never features. The page and the doc print the same table. */
export const planDifferences: readonly { name: string; free: string; payg: string }[] = [
  { name: "Members", free: `Up to ${freeMemberCap}`, payg: "Unlimited, never per seat" },
  { name: "Past the allowance", free: "Usage pauses at the ceiling", payg: "Keeps running, billed, within your cap" },
  { name: "Audit log history", free: "90 days", payg: "90 days included, longer metered" },
  { name: "API and MCP rate limit", free: "10 requests a second", payg: "100 a second, more on request" },
  { name: "Automations running at once", free: "2", payg: "20" },
  { name: "Backups", free: "Daily, restore from the last 7 days", payg: "Daily plus point-in-time, last 30 days" },
  {
    name: "Support",
    free: "Community, on Discord; security reports always answered",
    payg: "Email, a reply within one business day",
  },
];

/** Every security feature, on every workspace, on every plan. */
export const securityFeatures: readonly string[] = [
  "single sign-on",
  "SAML",
  "two-factor authentication",
  "SCIM",
  "roles",
  "approvals",
  "the audit log",
];

/**
 * Optional add-ons on top of pay as you go. They sell service and commitments, never features: everything Harbinger
 * does is on every plan. Their prices are still to be set, so the page offers a conversation, or says they're
 * coming, and never prints a number.
 */
export type Package = {
  id: string;
  name: string;
  summary: string;
  includes: readonly string[];
  status: "Talk to us" | "Coming soon";
};

export const packages: readonly Package[] = [
  {
    id: "support",
    name: "Support",
    summary: "People who know your workspace, on times we commit to.",
    includes: ["Response-time targets", "A private channel with the team", "Help with onboarding"],
    status: "Talk to us",
  },
  {
    id: "assurance",
    name: "Assurance",
    summary: "The paperwork and guarantees a regulated business needs.",
    includes: [
      "A BAA or DPA",
      "Security questionnaires, answered",
      "Compliance reports",
      "An uptime SLA, with credits",
    ],
    status: "Talk to us",
  },
  {
    id: "retention",
    name: "Retention",
    summary: "More history, kept longer, where you say.",
    includes: [
      "Longer audit and security log history",
      "Backups kept longer than 30 days",
      "Your data pinned to a region",
    ],
    status: "Coming soon",
  },
];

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

/** What a month's usage past the free allowance comes to, every meter added up. */
export function usageCost(usage: Usage): number {
  return meters.reduce((sum, m) => sum + meterCost(m, usage[m.id] ?? 0), 0);
}

/** A pay-as-you-go month's bill: its usage past the allowance, or the monthly minimum if that's more. */
export function monthlyCost(usage: Usage): number {
  return Math.max(monthlyMinimumUsd, usageCost(usage));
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
