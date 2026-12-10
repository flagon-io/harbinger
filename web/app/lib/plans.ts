// What the app says about a workspace's plan: the choice on a new workspace, and its Billing page. The numbers come
// from the shared catalog (@harbinger/config/pricing), what the API enforces and bills, so what's shown is what
// applies; the words are the app's. Shown only where the install bills its workspaces: where it doesn't, there's no
// plan, and none of this is said. Kept free of Next.js and React, so node --test runs it as it is.

import { catalogLimit, catalogPlan, type PlanId } from "@harbinger/config/pricing";

import type { PlanChoice, WorkspacePlan } from "./api.ts";

export type { PlanId };

/** A plan as its card says it: its name, its price and the line beside it, one line on what it is, its key numbers. */
export type PlanCard = {
  id: PlanId;
  name: string;
  price: string;
  priceNote: string;
  summary: string;
  facts: readonly string[];
};

const members = (plan: PlanId) => {
  const cap = catalogLimit("members", plan);
  return cap === null ? "Unlimited members" : `Up to ${cap} members`;
};

const perSecond = (plan: PlanId) => `${catalogLimit("requests_per_second", plan)} API requests a second`;

/** The card for a plan. */
export function planCard(id: PlanId): PlanCard {
  const plan = catalogPlan(id);
  if (id === "free") {
    return {
      id,
      name: plan.name,
      price: "$0",
      priceNote: "a month",
      summary: "The free allowance as a ceiling: past it, usage pauses until next month. No card.",
      facts: [members(id), perSecond(id)],
    };
  }
  return {
    id,
    name: plan.name,
    price: `$${plan.minimum_usd}`,
    priceNote: "a month, all of it usage credit",
    summary: "The same allowance, then usage at the printed rates. Starts once you add a card.",
    facts: [members(id), perSecond(id), `A $${plan.default_spend_cap_usd} spend cap to start`],
  };
}

/** How a plan is named in an address (?plan=), as the pricing page links to it. */
const addressNames: Record<string, PlanId> = { free: "free", "pay-as-you-go": "pay_as_you_go" };

/**
 * The plan a new workspace starts chosen: the one the address names (?plan=free or ?plan=pay-as-you-go) where it's
 * open to you, else the first that is, Free before Pay as you go. Null when none is offered: the install doesn't bill.
 */
export function chosenPlan(choices: readonly PlanChoice[], asked: string | string[] | undefined): PlanId | null {
  const named = typeof asked === "string" ? addressNames[asked] : undefined;
  const open = choices.filter((c) => c.available);
  return open.find((c) => c.id === named)?.id ?? open[0]?.id ?? null;
}

/** A workspace's plan in a few words, as its Billing page heads it. */
export function planLabel(plan: WorkspacePlan): string {
  if (plan.complimentary === "unlimited") {
    return "Unlimited, complimentary";
  }
  if (plan.complimentary === "pay_as_you_go") {
    return `${catalogPlan("pay_as_you_go").name}, complimentary`;
  }
  const name = catalogPlan(plan.id).name;
  return plan.status === "pending" ? `${name}: add a card to start` : name;
}

/** A day as the Billing page says it, in UTC, where a grant's end falls: "30 June 2027". */
function dayLabel(iso: string): string {
  return new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });
}

/**
 * What a workspace's owners are told of a complimentary grant, or null where it has none: what it gives and until
 * when, never why or who granted it (docs/engineering/operators.md, "What the owners see"). endsAt is the grant's end,
 * absent for none.
 */
export function complimentaryNote(plan: WorkspacePlan, endsAt = plan.complimentary_ends_at): string | null {
  if (!plan.complimentary) {
    return null;
  }
  const what = plan.complimentary === "unlimited" ? "Unlimited" : `${catalogPlan("pay_as_you_go").name}'s capacity`;
  const until = endsAt && !Number.isNaN(Date.parse(endsAt)) ? `until ${dayLabel(endsAt)}` : "with no end date";
  return `${what}, complimentary from this install's operators, ${until}. Nothing is billed while it lasts.`;
}

/** Whether the workspace is waiting for a payment method: Pay as you go chosen, nothing but adding one until it's on file. */
export function waitingForCard(plan: WorkspacePlan | undefined): boolean {
  return plan?.status === "pending" && !plan.complimentary;
}

/** A card as a line says it: its brand and its last four digits. */
export function cardLabel(brand: string, last4: string): string {
  const names: Record<string, string> = {
    amex: "American Express",
    diners: "Diners Club",
    discover: "Discover",
    jcb: "JCB",
    mastercard: "Mastercard",
    unionpay: "UnionPay",
    visa: "Visa",
  };
  const name = names[brand] ?? (brand ? brand[0].toUpperCase() + brand.slice(1) : "Card");
  return last4 ? `${name} ending in ${last4}` : name;
}
