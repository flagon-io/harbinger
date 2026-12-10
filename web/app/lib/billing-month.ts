// What the Billing page says of a workspace's month: its usage, meter by meter, on Free and on Pay as you go, and its
// limits. The numbers are the API's (GET /workspaces/{id}/billing-periods/current), worked out by the invoice
// arithmetic the install bills with; the words are the app's. Kept free of Next.js and React, so node --test runs it
// as it is.

import type { BillingMonth, FreeMeter, LimitMonth, MeterMonth } from "./api.ts";

/** US cents as dollars, to the cent: 2500 is $25.00. */
export function dollars(cents: number): string {
  const sign = cents < 0 ? "-" : "";
  const abs = Math.abs(Math.round(cents));
  return `${sign}$${Math.floor(abs / 100).toLocaleString("en-US")}.${String(abs % 100).padStart(2, "0")}`;
}

/** An amount of a meter, in its own measure: dollars of model cost for AI, GB for storage, a count for the rest. */
export function amount(meter: string, value: number): string {
  if (meter === "ai") {
    return `$${value.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
  }
  const n = value.toLocaleString("en-US", { maximumFractionDigits: meter === "storage" ? 2 : 0 });
  return meter === "storage" ? `${n} GB` : n;
}

/** The page's heading line for the month: plain that nothing is charged where billing is off. */
export function monthTitle(m: Pick<BillingMonth, "billing">): { title: string; description: string } {
  if (m.billing === "off") {
    return {
      title: "Billing is off: this is what this month would cost",
      description:
        "Nothing is charged. Usage is counted as it would be billed, and worked out with the same arithmetic, so " +
        "you can see what the month would come to on each plan.",
    };
  }
  return {
    title: "This month so far",
    description: "Usage as it's counted, and what it comes to, worked out the way the invoice will be.",
  };
}

/** The month's dates, as "December 1 to December 31". */
export function periodLabel(m: Pick<BillingMonth, "period_start" | "period_end">): string {
  const opts: Intl.DateTimeFormatOptions = { month: "long", day: "numeric", timeZone: "UTC" };
  const start = new Date(m.period_start);
  const last = new Date(new Date(m.period_end).getTime() - 1);
  return `${start.toLocaleDateString("en-US", opts)} to ${last.toLocaleDateString("en-US", opts)}`;
}

/** Where a meter stands on Free, where its allowance is a ceiling. */
export function freeState(meter: MeterMonth, free: FreeMeter | undefined): string {
  if (!meter.counted) {
    return "Not counted yet";
  }
  if (!free) {
    return "";
  }
  if (free.paused) {
    return free.over > 0 ? `Would pause: ${amount(meter.meter, free.over)} past the ceiling` : "At the ceiling";
  }
  if (free.pauses_by_month_end) {
    return "Would reach the ceiling by the month's end";
  }
  return `${amount(meter.meter, free.left)} left`;
}

/** A limit's cap on a plan, in words. */
export function capLabel(limit: LimitMonth): string {
  return limit.limit === null ? "Unlimited" : limit.limit.toLocaleString("en-US");
}

/** Where the workspace stands against a limit on a plan. */
export function limitState(limit: LimitMonth): string {
  if (limit.used === null) {
    return limit.enforced ? "Not counted" : "Not enforced yet";
  }
  if (limit.room === false) {
    return `${limit.used.toLocaleString("en-US")} used: full, adding more would be refused`;
  }
  return `${limit.used.toLocaleString("en-US")} used`;
}

/** The meters a Free workspace would have paused this month, by name: those past their ceiling. */
export function pausedOnFree(m: Pick<BillingMonth, "meters" | "free">): string[] {
  return m.meters.filter((meter, i) => meter.counted && m.free.meters[i]?.paused).map((meter) => meter.name);
}
