// Harbinger Cloud's pricing, as the pricing page shows it (docs/product/pricing.md says the same, in words). Two
// plans, which differ in capacity, never in features: Free, the monthly allowance as a hard ceiling, and pay as you
// go, the same allowance and then usage, metered at our cost times a markup we print, for a monthly minimum that is
// all usage credit. Packages sell service and commitments on top, never features. Kept free of Next.js and React so
// node --test runs it as it is. The numbers the API enforces and bills (the minimum, the member cap, the spend cap, the
// allowance, every limit, the markups and every meter's rates) come from the shared catalog
// (@harbinger/config/pricing), so the page can't print a price the API doesn't charge; the words around them are the
// page's own.

import { catalog, catalogLimit, catalogPlan, type CatalogMeter, type CatalogTier } from "@harbinger/config/pricing";

// A meter's free allowance, in its raw measure, from the catalog; throws for a meter it doesn't have.
function allowance(id: string): number {
  const meter = catalog.meters.find((m) => m.id === id);
  if (!meter) {
    throw new Error(`no meter ${id}`);
  }
  return meter.free;
}

/** A count as the page says it: 25k, 250k, 2M. */
export function compactCount(n: number): string {
  if (n >= 1_000_000) return `${n / 1_000_000}M`;
  if (n >= 1_000) return `${n / 1_000}k`;
  return String(n);
}

/** What every workspace gets free, every month, on either plan: the catalog's allowances, as the page says them. */
export const freeAllowance: readonly { name: string; amount: string }[] = [
  { name: "Records", amount: compactCount(allowance("records")) },
  { name: "File storage", amount: `${allowance("storage")} GB` },
  { name: "API and MCP requests", amount: `${compactCount(allowance("requests"))} a month` },
  { name: "Automation runs", amount: `${compactCount(allowance("runs"))} a month` },
  { name: "Notification email", amount: `${compactCount(allowance("email"))} a month` },
  { name: "Audit log history", amount: `${catalogLimit("audit_history_days", "free")} days` },
  { name: "AI", amount: `$${allowance("ai").toFixed(2)} of model cost a month` },
  { name: "Envelopes for signature", amount: `${allowance("envelopes")} a month` },
];

/**
 * The least a pay-as-you-go month costs, all of it usage credit: a month's bill is this or the usage past the free
 * allowance, whichever is more, never the two added up. It covers running and billing the workspace, payment fees
 * included.
 */
export const monthlyMinimumUsd = catalogPlan("pay_as_you_go").minimum_usd;

/**
 * The most members a Free workspace can have, its owner included. Pending invitations count; apps and MCP connections
 * aren't people, so they don't. Pay as you go has no cap, and never prices per seat. Moving to Free removes no one: a
 * workspace over the cap keeps everyone, and can't add or invite anyone until it's under the cap again.
 */
export const freeMemberCap = catalogLimit("members", "free") ?? 0;

/** The spend cap a new pay-as-you-go workspace starts with, so a mistake can't run up a surprise bill. */
export const defaultSpendCapUsd = catalogPlan("pay_as_you_go").default_spend_cap_usd ?? 0;

export type PlanId = "free" | "payg";

export type Plan = {
  id: PlanId;
  name: string;
  /** The price, as the plan's column heads it, the line beside it, and what the price is, under them. */
  price: string;
  priceNote: string;
  priceMeans: string;
  /** The least a month costs on it, in US dollars. */
  minimumUsd: number;
  /** Whether it needs billing set up (a card). */
  needsCard: boolean;
  /** What happens to metered usage past the free allowance. */
  pastAllowance: "pauses" | "billed";
  /** The most members a workspace on it can have, pending invitations included; null when there's no cap. */
  members: number | null;
  /** What it is, in a few short lines. */
  points: readonly string[];
  /**
   * Its own call to action: signing up, then a new workspace with this plan chosen (the app's /new?plan=, which it
   * ignores where the install doesn't bill). Someone already signed in goes straight to the new workspace.
   */
  start: { label: string; path: string };
};

const free = catalogPlan("free");
const payg = catalogPlan("pay_as_you_go");

/** Signing up, then a new workspace with the plan the app's address names (free or pay-as-you-go) chosen. */
export function startOn(plan: "free" | "pay-as-you-go"): string {
  return `/signup?return_to=${encodeURIComponent(`/new?plan=${plan}`)}`;
}

const pastAllowance = (p: typeof free) => (p.past_allowance === "pause" ? "pauses" : "billed");

export const plans: readonly Plan[] = [
  {
    id: "free",
    name: free.name,
    price: `$${free.minimum_usd}`,
    priceNote: "a month",
    priceMeans: "Nothing is ever billed",
    minimumUsd: free.minimum_usd,
    needsCard: free.needs_card,
    pastAllowance: pastAllowance(free),
    members: freeMemberCap,
    points: [
      "The allowance, as a ceiling",
      `Up to ${freeMemberCap} members`,
      "No card",
      "At the ceiling, metered usage pauses; nothing is deleted",
    ],
    start: { label: "Start on Free", path: startOn("free") },
  },
  {
    id: "payg",
    name: payg.name,
    price: `$${monthlyMinimumUsd}`,
    priceNote: "a month",
    priceMeans: "All of it usage credit",
    minimumUsd: monthlyMinimumUsd,
    needsCard: payg.needs_card,
    pastAllowance: pastAllowance(payg),
    members: catalogLimit("members", "pay_as_you_go"),
    points: [
      "The allowance, then usage at printed rates",
      `$${monthlyMinimumUsd} or your usage, whichever is more, never both`,
      "Unlimited members, never per seat",
      `A $${defaultSpendCapUsd} spend cap from the start, yours to change`,
    ],
    start: { label: "Start on pay as you go", path: startOn("pay-as-you-go") },
  },
];

// A limit on each plan, from the catalog.
const limit = (id: string) => ({ free: catalogLimit(id, "free"), payg: catalogLimit(id, "pay_as_you_go") });
const audit = limit("audit_history_days");
const perSecond = limit("requests_per_second");
const automations = limit("automations_at_once");
const backups = limit("backup_days");
const pointInTime = limit("point_in_time_days");

/** Where the two plans differ: capacity and care, never features. The page and the doc print the same table. */
export const planDifferences: readonly { name: string; free: string; payg: string }[] = [
  { name: "Members", free: `Up to ${freeMemberCap}`, payg: "Unlimited, never per seat" },
  { name: "Past the allowance", free: "Usage pauses at the ceiling", payg: "Keeps running, billed, within your cap" },
  { name: "Audit log history", free: `${audit.free} days`, payg: `${audit.payg} days included, longer metered` },
  {
    name: "API and MCP rate limit",
    free: `${perSecond.free} requests a second`,
    payg: `${perSecond.payg} a second, more on request`,
  },
  { name: "Automations running at once", free: `${automations.free}`, payg: `${automations.payg}` },
  {
    name: "Backups",
    free: `Daily, restore from the last ${backups.free} days`,
    payg: `Daily plus point-in-time, last ${pointInTime.payg} days`,
  },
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
export const markups = catalog.markups;

export type MarkupKind = CatalogMeter["markup"];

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
export type Tier = CatalogTier;

/** A meter: its free allowance (`free`, in the raw measure), its unit, and its graduated rates, cheapest last. */
export type Meter = CatalogMeter;

const M = 1_000_000;

export const meters: readonly Meter[] = catalog.meters;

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
