// A workspace's pipelines and deals, as the app shows them and builds what it sends (the Sales app, services/sales).
// Kept free of Next.js so node --test runs it as it is.

/** Where a stage leaves a deal: still being worked, or closed, won or lost. */
export type StageCategory = "open" | "won" | "lost";

export type Stage = { key: string; label: string; category: StageCategory };

/** A pipeline as the API answers it: its stages, in order. */
export type Pipeline = {
  id: string;
  name: string;
  stages: Stage[];
  version: number;
  created_at: string;
  updated_at: string;
  /** when it was deleted: null, except in a changes feed */
  deleted_at: string | null;
};

/** An amount in its currency's minor unit (cents), and its currency, always together. */
export type Money = { amount: number; currency: string };

/** A deal as the API answers it. */
export type Deal = {
  id: string;
  name: string;
  pipeline_id: string;
  stage: string;
  stage_category: StageCategory;
  value: Money | null;
  /** a day, "2027-01-15", with no zone */
  expected_close_on: string | null;
  customer_id: string | null;
  contact_ids: string[];
  owner_id: string | null;
  description: string | null;
  version: number;
  created_at: string;
  updated_at: string;
  /** when it was deleted: null, except in a changes feed */
  deleted_at: string | null;
  created_by: string | null;
  updated_by: string | null;
};

/** The stages a workspace's first pipeline starts with. */
export const DEFAULT_STAGES: readonly Stage[] = [
  { key: "lead", label: "Lead", category: "open" },
  { key: "qualified", label: "Qualified", category: "open" },
  { key: "proposal", label: "Proposal", category: "open" },
  { key: "negotiation", label: "Negotiation", category: "open" },
  { key: "won", label: "Won", category: "won" },
  { key: "lost", label: "Lost", category: "lost" },
];

/** A stage's name in its pipeline; its key, where the pipeline no longer has it. */
export function stageLabel(pipeline: Pipeline | undefined, key: string): string {
  return pipeline?.stages.find((s) => s.key === key)?.label ?? key;
}

/** How many places a currency's minor unit has: 2 for USD, 0 for JPY, 3 for KWD. */
export function minorDigits(currency: string): number {
  try {
    return new Intl.NumberFormat("en", { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2;
  } catch {
    return 2;
  }
}

/**
 * An amount in minor units, shown in its currency for the reader's locale: 1250000 USD is "$12,500.00". `compact`
 * drops what's past the whole unit, for a board's cards and totals.
 */
export function formatMoney(value: Money, locale = "en-US", compact = false): string {
  const digits = minorDigits(value.currency);
  const major = value.amount / 10 ** digits;
  try {
    return new Intl.NumberFormat(locale, {
      style: "currency",
      currency: value.currency,
      ...(compact ? { maximumFractionDigits: 0, minimumFractionDigits: 0 } : {}),
    }).format(major);
  } catch {
    return `${major.toFixed(compact ? 0 : digits)} ${value.currency}`;
  }
}

/**
 * An amount as typed ("12,500.50", "12500"), in minor units of its currency, exactly, without floating point; or an
 * error in words. Commas and spaces between digits are dropped; more places than the currency has are refused.
 */
export function parseAmount(
  input: string,
  currency: string,
): { ok: true; value: number } | { ok: false; message: string } {
  const s = input.trim().replace(/[,\s]/g, "");
  const digits = minorDigits(currency);
  const m = /^(\d+)(?:\.(\d*))?$/.exec(s);
  if (!m) {
    return { ok: false, message: "Enter an amount in numbers, such as 12500 or 12,500.00." };
  }
  const fraction = m[2] ?? "";
  if (fraction.length > digits) {
    return {
      ok: false,
      message:
        digits === 0
          ? `${currency} has no smaller unit: enter a whole amount.`
          : `${currency} has ${digits} decimal places at most.`,
    };
  }
  const minor = BigInt(m[1]) * BigInt(10) ** BigInt(digits) + BigInt(fraction.padEnd(digits, "0") || "0");
  if (minor > BigInt(Number.MAX_SAFE_INTEGER)) {
    return { ok: false, message: "That's more than an amount can be." };
  }
  return { ok: true, value: Number(minor) };
}

/** An amount in minor units as a form's field shows it, in major units with its places: 1250050 USD is "12500.50". */
export function amountInput(value: Money): string {
  const digits = minorDigits(value.currency);
  if (digits === 0) {
    return String(value.amount);
  }
  const s = String(value.amount).padStart(digits + 1, "0");
  return `${s.slice(0, -digits)}.${s.slice(-digits)}`;
}

/** The deals in each of a pipeline's stages, in its order; deals in a stage it no longer has are left out. */
export function byStage<D extends Deal>(pipeline: Pipeline, deals: readonly D[]): Map<string, D[]> {
  const out = new Map<string, D[]>(pipeline.stages.map((s) => [s.key, []]));
  for (const d of deals) {
    if (d.pipeline_id === pipeline.id) {
      out.get(d.stage)?.push(d);
    }
  }
  return out;
}

/** What a stage's deals add up to, a total per currency, largest first: amounts in two currencies are never added. */
export function totals(deals: readonly Deal[]): Money[] {
  const sums = new Map<string, number>();
  for (const d of deals) {
    if (d.value) {
      sums.set(d.value.currency, (sums.get(d.value.currency) ?? 0) + d.value.amount);
    }
  }
  return [...sums].map(([currency, amount]) => ({ currency, amount })).sort((a, b) => b.amount - a.amount);
}

/** A day with no zone ("2027-01-15") as people read it: "Jan 15, 2027". Read as UTC, so it's the same day everywhere. */
export function formatDay(day: string, locale = "en-US"): string {
  const d = new Date(`${day}T00:00:00Z`);
  return Number.isNaN(d.getTime()) ? day : d.toLocaleDateString(locale, { dateStyle: "medium", timeZone: "UTC" });
}

/** A count of deals in words: "No deals", "1 deal", "12 deals". */
export function dealCount(n: number): string {
  if (n === 0) {
    return "No deals";
  }
  return n === 1 ? "1 deal" : `${n.toLocaleString("en-US")} deals`;
}

const CATEGORY_LABEL: Record<StageCategory, string> = { open: "Open", won: "Won", lost: "Lost" };

/**
 * Whether a workspace has Sales, an app it installs: its pages and its sidebar's group are there only when it has.
 * Every workspace has it until installing apps is built, when this asks what the workspace has installed.
 */
export function salesInstalled(workspace: { id: string }): boolean {
  return workspace.id !== "";
}

/** Where a stage leaves a deal, in a word. */
export function categoryLabel(category: string): string {
  return Object.hasOwn(CATEGORY_LABEL, category) ? CATEGORY_LABEL[category as StageCategory] : category;
}
