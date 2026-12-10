// Harbinger Cloud's plans, limits, meters and markups, as the API enforces and bills them: pricing.json, which go
// generate writes from internal/entitlements/catalog.go. The pricing page, its estimator and the plan choice on a new
// workspace read their numbers here, so what's printed is what's charged. Change them in catalog.go, never here.

import data from "./pricing.json" with { type: "json" };

/** A plan as the API names it. */
export type PlanId = "free" | "pay_as_you_go";

export type CatalogPlan = {
  id: PlanId;
  name: string;
  /** The least a month costs on it, in US dollars, all of it usage credit. */
  minimum_usd: number;
  /** Whether it needs a payment method on file. */
  needs_card: boolean;
  /** What happens to metered usage past the free allowance: it pauses, or it's billed. */
  past_allowance: "pause" | "bill";
  /** The spend cap a workspace starts with on it, in US dollars, or null where nothing is billed. */
  default_spend_cap_usd: number | null;
  /** How many workspaces on it one person may own, or null for any number. */
  per_owner: number | null;
  /** The model role metered AI work runs on until the workspace's owners choose another: fast, standard or deep. */
  ai_default_model_role: "fast" | "standard" | "deep";
};

export type CatalogLimit = {
  id: string;
  name: string;
  /** Each plan's limit, or null for none. */
  plans: Record<PlanId, number | null>;
};

/** One step of a meter's graduated rates: upTo counts billable units past the allowance; null on the last. */
export type CatalogTier = { upTo: number | null; range: string; rate: number };

export type CatalogMeter = {
  id: string;
  name: string;
  /** What one unit of the rate is, as the page says it. */
  unit: string;
  /** How much of the meter's raw measure makes one unit. */
  unitSize: number;
  /** The free allowance, every month, on either plan, in the raw measure. */
  free: number;
  markup: "platform" | "passThrough";
  tiers: readonly CatalogTier[];
};

export type Catalog = {
  plans: readonly CatalogPlan[];
  limits: readonly CatalogLimit[];
  meters: readonly CatalogMeter[];
  /** Platform usage's multiples of our cost, stepping down at volume; pass-through's share over our cost. */
  markups: { platform: readonly number[]; passThrough: number };
};

export const catalog = data.catalog as Catalog;

/** The plan with this ID; throws for one the catalog doesn't have. */
export function catalogPlan(id: PlanId): CatalogPlan {
  const plan = catalog.plans.find((p) => p.id === id);
  if (!plan) {
    throw new Error(`no plan ${id}`);
  }
  return plan;
}

/** A plan's limit by the limit's ID: a number, or null for none; throws for a limit the catalog doesn't have. */
export function catalogLimit(id: string, plan: PlanId): number | null {
  const limit = catalog.limits.find((l) => l.id === id);
  if (!limit) {
    throw new Error(`no limit ${id}`);
  }
  return limit.plans[plan];
}
