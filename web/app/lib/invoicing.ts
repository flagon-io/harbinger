// A workspace's invoices, what's applied to them, what its customers owe, and its invoicing settings, as the app shows
// them and builds what it sends (the Invoicing app, services/invoicing): the types the API answers, statuses and
// reasons in words, the list's filters, the aging buckets, and the bodies the forms send. Kept free of Next.js and
// React so node --test runs it as it is.

import { type Amount, exponent, majorToMinor, minorToMajor, type Rate } from "./money.ts";

/** A quantity: an exact decimal string, and its unit. */
export type Quantity = { value: string; unit: string };

export type InvoiceStatus = "draft" | "open" | "paid" | "void" | "uncollectible";

/** One line of an invoice, as the API answers it. */
export type InvoiceLine = {
  id: string;
  kind: "item" | "free" | "late_fee";
  item_id: string | null;
  description: string;
  quantity: Quantity;
  unit_price: Rate;
  amount: Amount;
  tax_code: string;
  /** a decimal percent, or null with no rate on file where the work was done */
  tax_rate: string | null;
  tax_reason: string;
  taxable: Amount;
  tax: Amount;
};

/** A payment applied to an invoice: taken through payments (payment_id), or recorded by hand. */
export type AppliedPayment = {
  id: string;
  amount: Amount;
  method: string;
  payment_id: string | null;
  reference: string;
  received_on: string;
  created_at: string;
};

/** One line a credit note credits, in minor units of the invoice's currency. */
export type CreditLine = { invoice_line_id: string; description: string; amount: number; tax: number };

export type CreditNote = {
  id: string;
  number: string;
  reason: string;
  subtotal: Amount;
  tax_total: Amount;
  total: Amount;
  lines: CreditLine[];
  created_at: string;
};

/** A charge of a payment method on file for an invoice: autopay's, or by hand. */
export type ChargeAttempt = {
  autopay: boolean;
  payment_id: string | null;
  status: string;
  failure_code: string;
  decline: string;
  created_at: string;
};

/** An invoice as the API answers it. */
export type Invoice = {
  id: string;
  /** empty on a draft */
  number: string;
  status: InvoiceStatus;
  customer_id: string;
  customer_name: string;
  place: { id: string | null; country: string; region: string; postal_code: string; line: string } | null;
  currency: string;
  tax_behavior: "exclusive" | "inclusive";
  source: { kind: string; key: string };
  memo: string;
  issued_on: string | null;
  due_on: string | null;
  subtotal: Amount;
  tax_total: Amount;
  total: Amount;
  amount_paid: Amount;
  amount_credited: Amount;
  balance: Amount;
  autopay: { status: string; attempts: number; next_attempt_at: string | null };
  lines: InvoiceLine[];
  payments: AppliedPayment[];
  credit_notes: CreditNote[];
  charges: ChargeAttempt[];
  version: number;
  created_at: string;
  paid_at: string | null;
  voided_at: string | null;
};

/** What a customer owes, and whether autopay charges them. */
export type CustomerBalance = {
  customer_id: string;
  customer_name: string;
  /** one amount each currency owed in: empty when nothing */
  balances: Amount[];
  open_invoices: number;
  oldest_due_on: string | null;
  autopay: boolean;
  version: number;
};

/** What's owed in one currency, by how late it is, in minor units. */
export type Aging = {
  currency: string;
  current: number;
  days_1_30: number;
  days_31_60: number;
  days_61_90: number;
  days_over_90: number;
  total: number;
};

export type Receivables = { as_of: string; currencies: Aging[] };

/** What billing a span of work made. */
export type Batch = { source: string; created: string[]; skipped: number; failures: string[] };

export type LateFeeKind = "none" | "flat" | "percent";

export type LateFee = { kind: LateFeeKind; amount: number; percent: string; after_days: number };

export type InvoicingSettings = {
  number_prefix: string;
  net_days: number;
  autopay_retry_days: number[];
  late_fee: LateFee;
  bill_agreements: boolean;
  version: number;
};

export type TaxRate = {
  id: string;
  country: string;
  region: string;
  tax_code: string;
  percent: string;
  label: string;
  created_at: string;
};

// ---- Words ----

export const INVOICE_STATUSES: readonly InvoiceStatus[] = ["draft", "open", "paid", "void", "uncollectible"];

const STATUS_LABEL: Record<string, string> = {
  draft: "Draft",
  open: "Open",
  paid: "Paid",
  void: "Void",
  uncollectible: "Written off",
};

/** An invoice's status in words; one the app doesn't know as the API wrote it. */
export function invoiceStatusLabel(status: string): string {
  return Object.hasOwn(STATUS_LABEL, status) ? STATUS_LABEL[status] : status;
}

export type BadgeVariant = "default" | "secondary" | "outline" | "destructive" | "ghost";

/**
 * An invoice's status as a badge: what's owed in the plain one, what's settled in the quiet one, a draft in the
 * outline, a cancelled one in the ghost, and one written off, or overdue, in the destructive.
 */
export function invoiceStatusVariant(status: string, overdue = false): BadgeVariant {
  if (overdue) return "destructive";
  switch (status) {
    case "open":
      return "default";
    case "paid":
      return "secondary";
    case "draft":
      return "outline";
    case "uncollectible":
      return "destructive";
    default:
      return "ghost";
  }
}

/** Whether an invoice is open and past its due date, on the day given ("2026-12-10"). */
export function isOverdue(invoice: Pick<Invoice, "status" | "due_on">, today: string): boolean {
  return invoice.status === "open" && invoice.due_on !== null && invoice.due_on < today;
}

const SOURCE_LABEL: Record<string, string> = {
  manual: "Made by hand",
  job: "A job",
  visit: "A visit",
  agreement: "An agreement",
  late_fee: "A late fee",
};

/** What made an invoice, in words. */
export function sourceLabel(kind: string): string {
  return Object.hasOwn(SOURCE_LABEL, kind) ? SOURCE_LABEL[kind] : kind;
}

/** How a payment recorded by hand was made, as the API names it, in the form's order. */
export const PAYMENT_METHODS = ["cash", "check", "bank", "card", "other"] as const;
export type PaymentMethodKind = (typeof PAYMENT_METHODS)[number];

const METHOD_LABEL: Record<string, string> = {
  cash: "Cash",
  check: "Check",
  bank: "Bank transfer",
  card: "Card",
  other: "Other",
};

/** How a payment was made, in words. */
export function paymentMethodLabel(method: string): string {
  return Object.hasOwn(METHOD_LABEL, method) ? METHOD_LABEL[method] : method;
}

const TAX_REASON_LABEL: Record<string, string> = {
  taxable: "Taxable",
  zero_rated: "Zero rated",
  not_registered: "No rate on file",
  exempt: "Exempt",
};

/** Why a line is taxed as it is, in words. */
export function taxReasonLabel(reason: string): string {
  return Object.hasOwn(TAX_REASON_LABEL, reason) ? TAX_REASON_LABEL[reason] : reason;
}

/** A tax rate, a decimal percent, as people read it: "8.25" as "8.25%", null as "None". */
export function formatPercent(rate: string | null): string {
  if (rate === null || rate === "") return "None";
  const n = /^(\d+)(?:\.(\d*?))?0*$/.exec(rate);
  if (!n) return `${rate}%`;
  return `${n[1]}${n[2] ? `.${n[2]}` : ""}%`;
}

const CHARGE_LABEL: Record<string, string> = {
  pending: "Pending",
  processing: "Processing",
  succeeded: "Succeeded",
  failed: "Failed",
};

/** Where a charge stands, in words. */
export function chargeStatusLabel(status: string): string {
  return Object.hasOwn(CHARGE_LABEL, status) ? CHARGE_LABEL[status] : status;
}

/** Where a charge stands, as a badge. */
export function chargeStatusVariant(status: string): BadgeVariant {
  return status === "succeeded"
    ? "secondary"
    : status === "failed"
      ? "destructive"
      : status === "processing"
        ? "default"
        : "outline";
}

/** Why a charge failed, in words: the provider's code, made readable, and whether trying again may help. */
export function chargeFailure(attempt: Pick<ChargeAttempt, "failure_code" | "decline">): string {
  if (!attempt.failure_code) return "";
  const words = attempt.failure_code.replaceAll("_", " ");
  const said = words.charAt(0).toUpperCase() + words.slice(1);
  return attempt.decline === "soft"
    ? `${said}: trying again later may work`
    : attempt.decline === "hard"
      ? `${said}: it needs another payment method`
      : said;
}

const AUTOPAY_LABEL: Record<string, string> = {
  off: "Off",
  scheduled: "Scheduled",
  processing: "Processing",
  succeeded: "Paid by autopay",
  stopped: "Stopped",
};

/** Where autopay stands on an invoice, in words. */
export function autopayLabel(status: string): string {
  return Object.hasOwn(AUTOPAY_LABEL, status) ? AUTOPAY_LABEL[status] : status;
}

// ---- What can be done to it ----

/** What an invoice's page offers, by where it stands: the API refuses the rest. */
export type InvoiceActions = {
  issue: boolean;
  remove: boolean;
  recordPayment: boolean;
  charge: boolean;
  credit: boolean;
  void: boolean;
  writeOff: boolean;
};

export function invoiceActions(invoice: Pick<Invoice, "status" | "balance" | "amount_paid">): InvoiceActions {
  const draft = invoice.status === "draft";
  const open = invoice.status === "open";
  const owed = open && invoice.balance.amount > 0;
  return {
    issue: draft,
    remove: draft,
    recordPayment: owed,
    charge: owed,
    credit: owed,
    void: open && invoice.amount_paid.amount === 0,
    writeOff: open,
  };
}

// ---- Aging ----

export type AgingBucket = Exclude<keyof Aging, "currency" | "total">;

/** The aging buckets, the newest first, each with its words. */
export const AGING_BUCKETS: readonly { key: AgingBucket; label: string }[] = [
  { key: "current", label: "Current" },
  { key: "days_1_30", label: "1–30 days" },
  { key: "days_31_60", label: "31–60 days" },
  { key: "days_61_90", label: "61–90 days" },
  { key: "days_over_90", label: "Over 90 days" },
];

/** A currency's aging as its buckets' amounts, in order, then its total. */
export function agingAmounts(aging: Aging): { key: AgingBucket | "total"; label: string; amount: Amount }[] {
  return [
    ...AGING_BUCKETS.map((b) => ({ ...b, amount: { amount: aging[b.key], currency: aging.currency } })),
    { key: "total" as const, label: "Total", amount: { amount: aging.total, currency: aging.currency } },
  ];
}

// ---- The list's filters ----

export type InvoiceFilter = { status: InvoiceStatus[]; overdue: boolean; q?: string; customer?: string };

/** The views the list's status links offer: each a filter. */
export const INVOICE_VIEWS: readonly { id: string; label: string; status?: InvoiceStatus; overdue?: true }[] = [
  { id: "all", label: "All" },
  { id: "draft", label: "Draft", status: "draft" },
  { id: "open", label: "Open", status: "open" },
  { id: "overdue", label: "Overdue", overdue: true },
  { id: "paid", label: "Paid", status: "paid" },
  { id: "void", label: "Void", status: "void" },
  { id: "uncollectible", label: "Written off", status: "uncollectible" },
];

const many = (v: string | string[] | undefined): string[] => (v === undefined ? [] : Array.isArray(v) ? v : [v]);
const one = (v: string | string[] | undefined): string | undefined => (typeof v === "string" ? v : undefined);

/** The filters a page was given (?status=&overdue=&q=&customer_id=): what it doesn't know is no filter. */
export function invoicesFilter(params: {
  status?: string | string[];
  overdue?: string | string[];
  q?: string | string[];
  customer_id?: string | string[];
}): InvoiceFilter {
  const status = [
    ...new Set(many(params.status).filter((s): s is InvoiceStatus => INVOICE_STATUSES.includes(s as InvoiceStatus))),
  ];
  const q = one(params.q)?.trim().slice(0, 200);
  const customer = one(params.customer_id)?.trim();
  return {
    status,
    overdue: one(params.overdue) === "true",
    ...(q ? { q } : {}),
    ...(customer ? { customer } : {}),
  };
}

/** Whether any filter is on. */
export function invoicesFiltered(filter: InvoiceFilter): boolean {
  return filter.status.length > 0 || filter.overdue || filter.q !== undefined || filter.customer !== undefined;
}

/** A query for the list: its filters, then a page's cursor and a page's size, each only when there. */
export function invoicesQuery(filter: InvoiceFilter, cursor?: string, limit?: number): string {
  const params = new URLSearchParams();
  for (const s of filter.status) params.append("status", s);
  if (filter.overdue) params.set("overdue", "true");
  if (filter.customer) params.set("customer_id", filter.customer);
  if (filter.q) params.set("q", filter.q);
  if (cursor) params.set("cursor", cursor);
  if (limit) params.set("limit", String(limit));
  const query = params.toString();
  return query === "" ? "" : `?${query}`;
}

/** Which of the views a filter is: the one it matches, or none. */
export function currentView(filter: InvoiceFilter): string | undefined {
  if (filter.overdue) return filter.status.length === 0 ? "overdue" : undefined;
  if (filter.status.length === 0) return "all";
  return filter.status.length === 1 ? filter.status[0] : undefined;
}

// ---- Money people type ----

/** An amount people typed in major units ("45.50"), as whole minor units (4550), or why it isn't one. */
export function parseMinor(
  text: string,
  currency: string,
): { ok: true; value: number } | { ok: false; message: string } {
  const minor = majorToMinor(text, currency);
  if (minor === undefined || text.trim() === "") return { ok: false, message: "Enter an amount, such as 45.00." };
  if (minor.includes(".")) {
    const places = exponent(currency);
    return {
      ok: false,
      message: places === 0 ? `${currency} has no fractions.` : `At most ${places} decimal places.`,
    };
  }
  const value = Number(minor);
  if (!Number.isSafeInteger(value)) return { ok: false, message: "That's more than can be recorded." };
  return { ok: true, value };
}

/** Whole minor units (4550) as people type them in major units ("45.50"). */
export function minorInput(amount: number, currency: string): string {
  return minorToMajor(String(Math.max(0, Math.trunc(amount))), currency) ?? "";
}

/** Whether s is a quantity the API takes: a positive exact decimal. */
export function isQuantity(s: string): boolean {
  return /^\d{1,18}(\.\d{1,12})?$/.test(s) && /[1-9]/.test(s);
}

// ---- A new invoice ----

/** A line as the form holds it: an item of the catalog's, or one written in, each as typed. */
export type LineDraft = {
  key: number;
  /** the catalog item, or "" for a line written in */
  item_id: string;
  description: string;
  quantity: string;
  /** in major units, "" to take the item's price */
  unit_price: string;
};

/** What the form knows of a catalog item: its price's currency and unit. */
export type ItemPrice = { id: string; unit_price: Rate };

/** A line as the API takes it (lineIn). */
export type LineBody = {
  item_id?: string;
  description?: string;
  quantity?: Quantity;
  unit_price?: Rate;
};

export type FieldErrors = Record<string, string>;

/**
 * The lines the form holds, as the API takes them, or the form's errors, by the API's own names (lines.0.quantity):
 * an item's line takes its unit, and its price unless one is typed; a line written in needs what it's for and a price,
 * one each. A line with nothing in it is left out.
 */
export function linesBody(
  drafts: readonly LineDraft[],
  currency: string,
  items: readonly ItemPrice[],
): { ok: true; lines: LineBody[] } | { ok: false; errors: FieldErrors } {
  const errors: FieldErrors = {};
  const lines: LineBody[] = [];
  const kept = drafts.filter((d) => d.item_id || d.description.trim() || d.unit_price.trim());
  kept.forEach((d, i) => {
    const at = `lines.${i}`;
    const item = d.item_id ? items.find((it) => it.id === d.item_id) : undefined;
    if (d.item_id && !item) {
      errors[`${at}.item_id`] = "That item isn't offered any more.";
      return;
    }
    const lineCurrency = item ? item.unit_price.currency : currency;
    const unit = item ? item.unit_price.per : "each";
    const quantity = d.quantity.trim() || "1";
    if (!isQuantity(quantity)) errors[`${at}.quantity`] = "Enter how many, such as 1 or 2.5.";
    const line: LineBody = item ? { item_id: item.id } : {};
    const description = d.description.trim();
    if (description) line.description = description;
    else if (!item) errors[`${at}.description`] = "Say what it's for.";
    line.quantity = { value: quantity, unit };
    const typed = d.unit_price.trim();
    if (typed) {
      const minor = majorToMinor(typed, lineCurrency);
      if (minor === undefined) errors[`${at}.unit_price`] = "Enter a price, such as 45.00.";
      else line.unit_price = { amount: minor, currency: lineCurrency, per: unit };
    } else if (!item) {
      errors[`${at}.unit_price`] = "Enter a price, such as 45.00.";
    }
    lines.push(line);
  });
  if (kept.length === 0) errors.lines = "Add a line: an item from the catalog, or one written in.";
  return Object.keys(errors).length > 0 ? { ok: false, errors } : { ok: true, lines };
}

// ---- Credit notes ----

/** A line chosen to credit, as the dialog holds it: whether it's credited, and how much, typed in major units. */
export type CreditChoice = { invoice_line_id: string; chosen: boolean; amount: string; max: number };

/**
 * The credit note's lines as the API takes them, or the dialog's errors: a line credited in full sends no amount, so
 * the API credits all of it; part of one, its amount in minor units, never more than the line.
 */
export function creditBody(
  choices: readonly CreditChoice[],
  currency: string,
): { ok: true; lines: { invoice_line_id: string; amount?: number }[] } | { ok: false; errors: FieldErrors } {
  const errors: FieldErrors = {};
  const lines: { invoice_line_id: string; amount?: number }[] = [];
  for (const c of choices) {
    if (!c.chosen) continue;
    const parsed = parseMinor(c.amount, currency);
    if (!parsed.ok) {
      errors[c.invoice_line_id] = parsed.message;
    } else if (parsed.value <= 0) {
      errors[c.invoice_line_id] = "Credit more than nothing.";
    } else if (parsed.value > c.max) {
      errors[c.invoice_line_id] = `At most ${minorInput(c.max, currency)}.`;
    } else {
      lines.push(
        parsed.value === c.max
          ? { invoice_line_id: c.invoice_line_id }
          : { invoice_line_id: c.invoice_line_id, amount: parsed.value },
      );
    }
  }
  if (Object.keys(errors).length > 0) return { ok: false, errors };
  if (lines.length === 0) return { ok: false, errors: { lines: "Choose a line to credit." } };
  return { ok: true, lines };
}

// ---- Billing a span of work ----

/** Whether s is a day on the calendar, "2026-12-10". */
export function isDay(s: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(s)) return false;
  const d = new Date(`${s}T00:00:00Z`);
  return !Number.isNaN(d.getTime()) && d.toISOString().slice(0, 10) === s;
}

/** The day so many days after (or before) another. */
export function addDays(day: string, days: number): string {
  const d = new Date(`${day}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

/**
 * A batch's body from the span the form chose, its first and last days, both counted: the API takes the day after
 * the last (until), so a span is half-open.
 */
export function batchBody(
  from: string,
  through: string,
  issue: boolean,
):
  | { ok: true; body: { source: "jobs"; from: string; until: string; issue: boolean } }
  | { ok: false; errors: FieldErrors } {
  const errors: FieldErrors = {};
  if (!isDay(from)) errors.from = "Choose the first day.";
  if (!isDay(through)) errors.until = "Choose the last day.";
  else if (isDay(from) && through < from) errors.until = "The last day can't be before the first.";
  if (Object.keys(errors).length > 0) return { ok: false, errors };
  return { ok: true, body: { source: "jobs", from, until: addDays(through, 1), issue } };
}

/** What a batch did, in a sentence. */
export function batchSentence(batch: Batch): string {
  const made = batch.created.length;
  const parts = [
    made === 0 ? "No invoices were made" : made === 1 ? "1 invoice was made" : `${made} invoices were made`,
  ];
  if (batch.skipped > 0) parts.push(`${batch.skipped} already invoiced or not billable`);
  if (batch.failures.length > 0) parts.push(`${batch.failures.length} couldn't be`);
  return `${parts.join("; ")}.`;
}

// ---- Settings ----

/** Autopay's retry days as people type them, "3, 7, 14", as the API's list, or why they aren't. */
export function parseRetryDays(text: string): { ok: true; value: number[] } | { ok: false; message: string } {
  const parts = text
    .split(/[\s,]+/)
    .map((p) => p.trim())
    .filter(Boolean);
  if (parts.length > 10) return { ok: false, message: "At most 10 retries." };
  const days: number[] = [];
  for (const p of parts) {
    if (!/^\d{1,3}$/.test(p) || Number(p) < 1 || Number(p) > 365) {
      return { ok: false, message: "Whole days, 1 to 365 each, such as 3, 7, 14." };
    }
    days.push(Number(p));
  }
  return { ok: true, value: days };
}

/** The settings form's fields, as typed. */
export type SettingsFields = {
  number_prefix: string;
  net_days: string;
  autopay_retry_days: string;
  late_fee_kind: string;
  late_fee_amount: string;
  late_fee_percent: string;
  late_fee_after_days: string;
  bill_agreements: boolean;
};

/** A late fee's flat amount is in the late invoice's own currency: typed in major units, sent as two places. */
const FEE_CURRENCY = "USD";

/** The settings form's fields as the merge patch the API takes, or the form's errors by the API's names. */
export function settingsPatch(
  fields: SettingsFields,
): { ok: true; patch: Omit<InvoicingSettings, "version"> } | { ok: false; errors: FieldErrors } {
  const errors: FieldErrors = {};
  const prefix = fields.number_prefix.trim();
  if (prefix.length > 12) errors.number_prefix = "At most 12 characters.";
  const net = Number(fields.net_days);
  if (!/^\d{1,3}$/.test(fields.net_days.trim()) || net > 365) errors.net_days = "Whole days, 0 to 365.";
  const retry = parseRetryDays(fields.autopay_retry_days);
  if (!retry.ok) errors.autopay_retry_days = retry.message;
  const kind = (["none", "flat", "percent"] as const).find((k) => k === fields.late_fee_kind) ?? "none";
  let amount = 0;
  let percent = "0";
  let after = 30;
  if (kind !== "none") {
    if (
      !/^\d{1,3}$/.test(fields.late_fee_after_days.trim()) ||
      Number(fields.late_fee_after_days) < 1 ||
      Number(fields.late_fee_after_days) > 365
    ) {
      errors["late_fee.after_days"] = "Whole days, 1 to 365.";
    } else {
      after = Number(fields.late_fee_after_days);
    }
  }
  if (kind === "flat") {
    const parsed = parseMinor(fields.late_fee_amount, FEE_CURRENCY);
    if (!parsed.ok) errors["late_fee.amount"] = parsed.message;
    else if (parsed.value <= 0) errors["late_fee.amount"] = "A flat fee is more than nothing.";
    else amount = parsed.value;
  }
  if (kind === "percent") {
    const p = fields.late_fee_percent.trim();
    if (!/^[0-9]{1,3}(\.[0-9]{1,4})?$/.test(p) || !/[1-9]/.test(p)) {
      errors["late_fee.percent"] = "A percent, such as 1.5.";
    } else {
      percent = p;
    }
  }
  if (Object.keys(errors).length > 0) return { ok: false, errors };
  return {
    ok: true,
    patch: {
      number_prefix: prefix,
      net_days: net,
      autopay_retry_days: retry.ok ? retry.value : [],
      late_fee: { kind, amount, percent, after_days: after },
      bill_agreements: fields.bill_agreements,
    },
  };
}

/** A late fee rule in words. */
export function lateFeeSentence(fee: LateFee): string {
  if (fee.kind === "none") return "No late fee";
  const what =
    fee.kind === "flat"
      ? `${minorInput(fee.amount, FEE_CURRENCY)} flat`
      : `${formatPercent(fee.percent)} of the balance`;
  return `${what}, ${fee.after_days} ${fee.after_days === 1 ? "day" : "days"} past due`;
}

/** The late fee's flat amount as the form shows it, in major units. */
export function lateFeeAmountInput(fee: LateFee): string {
  return fee.amount > 0 ? minorInput(fee.amount, FEE_CURRENCY) : "";
}

/** A tax rate the form sent, as the API takes it, or the form's errors. */
export function taxRateBody(fields: {
  country: string;
  region: string;
  tax_code: string;
  percent: string;
  label: string;
}): { ok: true; body: Omit<TaxRate, "id" | "created_at"> } | { ok: false; errors: FieldErrors } {
  const errors: FieldErrors = {};
  const country = fields.country.trim().toUpperCase();
  if (!/^[A-Z]{2}$/.test(country)) errors.country = "Choose a country.";
  const region = fields.region.trim().toUpperCase();
  if (region.length > 8) errors.region = "A region's code, such as CA: at most 8 characters.";
  const percent = fields.percent.trim();
  if (!/^[0-9]{1,3}(\.[0-9]{1,6})?$/.test(percent)) errors.percent = "A percent, such as 8.25, or 0 for none.";
  const label = fields.label.trim();
  if (label.length > 100) errors.label = "At most 100 characters.";
  const taxCode = fields.tax_code.trim();
  if (taxCode.length > 64) errors.tax_code = "At most 64 characters.";
  if (Object.keys(errors).length > 0) return { ok: false, errors };
  return { ok: true, body: { country, region, tax_code: taxCode, percent, label } };
}

/** Where a tax rate applies, in words: "US", "US · CA". */
export function rateWhere(rate: Pick<TaxRate, "country" | "region">): string {
  return rate.region ? `${rate.country} · ${rate.region}` : rate.country;
}
