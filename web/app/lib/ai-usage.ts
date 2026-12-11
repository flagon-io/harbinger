// What a workspace's AI used and cost this month (GET /workspaces/{id}/ai-usage-periods/current), for its owners and
// admins: the workspace's own work, metered, apart from setup and help, which aren't (docs/engineering/assistant.md).
// The numbers are the API's; the words are the app's. Kept free of Next.js and React, so node --test runs it as it is.

/** What some of a month's model calls used, and cost in millionths of a US dollar at the providers' prices. */
export type AIUsageTotals = {
  calls: number;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
  cost_micros: number;
  unpriced_calls: number;
};

/** One model's calls, metered or not. */
export type AIModelUsage = { model: string; name: string; metered: boolean; usage: AIUsageTotals };

/** One day's calls and cost, in UTC. */
export type AIDayUsage = {
  day: string;
  calls: number;
  metered_cost_micros: number;
  not_metered_cost_micros: number;
};

/** A workspace's AI this month. */
export type AIUsageMonth = {
  period_start: string;
  period_end: string;
  as_of: string;
  total: AIUsageTotals;
  metered: AIUsageTotals;
  not_metered: AIUsageTotals;
  models: AIModelUsage[];
  days: AIDayUsage[];
};

/**
 * Millionths of a US dollar as dollars: to the cent from a dollar up, and to a hundredth of a cent below one, since
 * a month's model cost is often a few cents. 1250000 is $1.25; 2200 is $0.0022.
 */
export function costLabel(micros: number): string {
  const dollars = Math.abs(micros) / 1_000_000;
  const sign = micros < 0 ? "-" : "";
  const places = dollars > 0 && dollars < 1 ? 4 : 2;
  return `${sign}$${dollars.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: places })}`;
}

/** A count, grouped: 120000 is 120,000. */
export function countLabel(n: number): string {
  return n.toLocaleString("en-US");
}

/** How many calls, said: "1 call", "42 calls". */
export function callsLabel(n: number): string {
  return `${countLabel(n)} ${n === 1 ? "call" : "calls"}`;
}

/** Tokens in and out, said: "120,000 in, 9,000 out, 340 through the cache". */
export function tokensLabel(t: AIUsageTotals): string {
  const cached = t.cache_read_tokens + t.cache_write_tokens;
  return `${countLabel(t.input_tokens)} in, ${countLabel(t.output_tokens)} out${cached ? `, ${countLabel(cached)} through the cache` : ""}`;
}

/** A part of the month's cost: its dollars, its calls, and any calls whose cost isn't known. */
export function costLine(t: AIUsageTotals): string {
  const unpriced = t.unpriced_calls ? `, ${callsLabel(t.unpriced_calls)} on a model with no price, not counted` : "";
  return `${costLabel(t.cost_micros)} · ${callsLabel(t.calls)}${unpriced}`;
}

/** The month's dates, as "December 1 to December 31". */
export function usagePeriodLabel(m: Pick<AIUsageMonth, "period_start" | "period_end">): string {
  const opts: Intl.DateTimeFormatOptions = { month: "long", day: "numeric", timeZone: "UTC" };
  const start = new Date(m.period_start);
  const last = new Date(new Date(m.period_end).getTime() - 1);
  return `${start.toLocaleDateString("en-US", opts)} to ${last.toLocaleDateString("en-US", opts)}`;
}
