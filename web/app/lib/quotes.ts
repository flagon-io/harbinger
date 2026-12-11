// The Quotes app's quotes: what's offered a customer, priced from the catalog, once or on a schedule, sent as a link
// they sign at, as the app shows them, filters them and builds what it sends (services/quotes). And the public page a
// customer opens from that link. Kept free of Next.js so node --test runs it as it is. The API checks everything; the
// app only says what it would refuse before asking.

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

import { describeRule, formatLocal, formatPrice, isDay, isZone, type PricePer, type Recurrence } from "./agreements.ts";
import { formatAmount, majorToMinor, minorToMajor, type Amount, type Rate } from "./money.ts";

export type QuoteStatus = "draft" | "sent" | "accepted" | "declined" | "expired" | "void" | "superseded";

/** Every status, in the order a quote moves through them. */
export const QUOTE_STATUSES: readonly QuoteStatus[] = [
  "draft",
  "sent",
  "accepted",
  "declined",
  "expired",
  "void",
  "superseded",
];

/** Where a quote stands for the customer who opened its link. */
export type PublicStatus = "open" | "accepted" | "declined" | "expired" | "withdrawn";

/** How a line is billed: once, on acceptance, or on a schedule (an agreement once accepted). */
export type Billing = "one_time" | "recurring";

/** An address in its country's shape, as Customers keeps a place's. */
export type QuoteAddress = {
  country: string;
  lines: string[];
  dependent_locality?: string;
  locality?: string;
  region?: string;
  postal_code?: string;
  sorting_code?: string;
};

/** A wall-clock time in an IANA zone. */
export type LocalTime = { local: string; zone: string };

/** A recurring line's first visit apart from the rest, at its own time and price. */
export type Initial = { at: LocalTime; price: Amount };

/** The totals of a quote: what's paid once, and what recurs, one entry per currency and period. */
export type Totals = { one_time: Amount; recurring: (Amount & { per: string })[] };

export type QuoteLine = {
  id: string;
  item_id: string;
  name: string;
  description: string;
  kind: string;
  billing: Billing;
  quantity: { value: string; unit: string };
  unit_price: Rate;
  amount: Amount;
  tax_behavior: string;
  tax_code: string;
  duration: number | null;
  recurrence: Recurrence | null;
  per: string | null;
  initial: Initial | null;
  agreement_id: string | null;
};

export type Acceptance = {
  signed_name: string;
  /** the signature drawn, a PNG data URL */
  signature: string;
  accepted_at: string;
  ip_address: string | null;
  /** where the address's network is, approximately; null when it couldn't be placed */
  ip_location: { country: string; region: string | null; city: string | null } | null;
  user_agent: string;
  document_sha256: string;
  consent_version: string;
  /** consent to electronic records, its own record; null for an acceptance from before it was kept apart */
  consent: GivenConsent | null;
  /** the quote as shown and as signed, kept in Files write-once; null until they're kept, just after accepting */
  documents: AcceptedDocuments | null;
};

/** Consent to electronic records, as it was given on the quote's link. */
export type GivenConsent = {
  version: string;
  text: string;
  channel: "quote_link";
  given_at: string;
  ip_address: string | null;
  ip_location: Acceptance["ip_location"];
  user_agent: string;
};

/** An acceptance's rendered documents: each a write-once file, with its SHA-256. */
export type AcceptedDocuments = {
  content_type: string;
  template_version: string;
  presented_file_id: string;
  presented_sha256: string;
  signed_file_id: string;
  signed_sha256: string;
  kept_at: string;
};

export type Quote = {
  id: string;
  /** given when it's first sent; null while it's a draft */
  number: number | string | null;
  revision: number;
  supersedes_id: string | null;
  title: string;
  status: QuoteStatus;
  customer: { id: string | null; name: string };
  contact_id: string | null;
  place: { id: string; label: string; address: QuoteAddress } | null;
  zone: string;
  currency: string;
  expires_on: string | null;
  message: string;
  lines: QuoteLine[];
  totals: Totals;
  sent_at: string | null;
  sent_to: string | null;
  decided_at: string | null;
  decline_reason: string | null;
  void_reason: string | null;
  acceptance: Acceptance | null;
  job_id: string | null;
  fulfilment: "pending" | "done" | "failed" | null;
  fulfilment_error: string | null;
  version: number;
  created_at: string;
  updated_at: string;
};

/** What POST /quotes/{id}/deliveries answers: the quote, sent, and its link, shown this once. */
export type Delivery = { quote: Quote; link: string; delivered: boolean };

export type PublicLine = {
  name: string;
  description: string;
  billing: Billing;
  quantity: { value: string; unit: string };
  unit_price: Rate;
  amount: Amount;
  recurrence: Recurrence | null;
  per: string | null;
  initial: Initial | null;
};

/** A quote as its link shows it, to whoever has the link. */
export type PublicQuote = {
  number: number | string | null;
  revision: number;
  title: string;
  message: string;
  /** the workspace's name: who the quote is from */
  from: string;
  customer_name: string;
  address: QuoteAddress | null;
  currency: string;
  lines: PublicLine[];
  totals: Totals;
  expires_on: string | null;
  zone: string;
  status: PublicStatus;
  consent: { version: string; text: string };
  acceptance: { signed_name: string; accepted_at: string } | null;
  decided_at: string | null;
};

// ---- Words ----

const STATUS_LABELS: Record<string, string> = {
  draft: "Draft",
  sent: "Sent",
  accepted: "Accepted",
  declined: "Declined",
  expired: "Expired",
  void: "Void",
  superseded: "Revised",
};

/** A status as people read it; one the app doesn't know yet as the API wrote it. */
export function statusLabel(status: string): string {
  return STATUS_LABELS[status] ?? status;
}

/** A status's badge: won is live, waiting is pending, lost is failed, and what's set aside is quiet. */
export function statusTone(status: string): "live" | "settled" | "pending" | "failed" {
  switch (status) {
    case "accepted":
      return "live";
    case "sent":
      return "pending";
    case "declined":
      return "failed";
    default:
      return "settled";
  }
}

const PUBLIC_LABELS: Record<string, string> = {
  open: "Waiting for your answer",
  accepted: "Accepted",
  declined: "Declined",
  expired: "Expired",
  withdrawn: "Withdrawn",
};

/** Where a quote stands, as its customer reads it. */
export function publicStatusLabel(status: string): string {
  return PUBLIC_LABELS[status] ?? status;
}

/** A quote's number and revision as people say them: "Draft", "Quote 1042", "Quote 1042, revision 2". */
export function quoteNumber(quote: Pick<Quote, "number" | "revision">): string {
  if (quote.number === null || quote.number === "") {
    return quote.revision > 1 ? `Draft, revision ${quote.revision}` : "Draft";
  }
  return quote.revision > 1 ? `Quote ${quote.number}, revision ${quote.revision}` : `Quote ${quote.number}`;
}

/**
 * Where an acceptance came from: its address, and the place its network is in, approximately, as the server placed it
 * ("203.0.113.7, near San Francisco, California, US"); "Unknown" without an address.
 */
export function acceptedFrom(acceptance: Pick<Acceptance, "ip_address" | "ip_location">): string {
  if (!acceptance.ip_address) return "Unknown";
  const l = acceptance.ip_location;
  if (!l) return acceptance.ip_address;
  const place = [l.city, l.region, l.country].filter(Boolean).join(", ");
  return `${acceptance.ip_address}, near ${place}`;
}

/** How a line is billed, in words. */
export function billingLabel(billing: string): string {
  return billing === "recurring" ? "Recurring" : "One time";
}

// ---- What can be done ----

/** A draft can be changed, sent, or deleted; nothing else can. */
export function isDraft(status: string): boolean {
  return status === "draft";
}

/** A sent quote's link can be sent again: a new link, the old one stopped. */
export function canSendAgain(status: string): boolean {
  return status === "sent";
}

/** A quote that's out or answered no can be revised (a new draft) or voided. */
export function canRevise(status: string): boolean {
  return status === "sent" || status === "declined" || status === "expired";
}

// ---- Filters and paths ----

/** The list's filters: a status, and words in the title, number or customer's name. */
export type QuoteFilter = { status?: QuoteStatus; q?: string };

function one(value: string | string[] | undefined): string | undefined {
  return typeof value === "string" ? value : undefined;
}

/** The filters a page was given (?status=&q=): a status it knows, and q at most 200 characters; else no filter. */
export function quotesFilter(params: { status?: string | string[]; q?: string | string[] }): QuoteFilter {
  const status = one(params.status);
  const q = one(params.q)?.trim().slice(0, 200);
  return {
    ...(status && (QUOTE_STATUSES as readonly string[]).includes(status) ? { status: status as QuoteStatus } : {}),
    ...(q ? { q } : {}),
  };
}

/** Whether any filter is on. */
export function filtered(filter: QuoteFilter): boolean {
  return filter.status !== undefined || filter.q !== undefined;
}

/** A page's query for the quotes: its filters, then a page's cursor, each only when it's there. */
export function quotesQuery(filter: QuoteFilter & { limit?: number }, cursor?: string): string {
  const params = new URLSearchParams();
  if (filter.status) params.set("status", filter.status);
  if (filter.q) params.set("q", filter.q);
  if (filter.limit !== undefined) params.set("limit", String(filter.limit));
  if (cursor) params.set("cursor", cursor);
  const query = params.toString();
  return query === "" ? "" : `?${query}`;
}

/** The API's path for a workspace's quotes, or one of them. */
export function quotesPath(workspaceId: string, quoteId?: string): string {
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/quotes`;
  return quoteId === undefined ? base : `${base}/${encodeURIComponent(quoteId)}`;
}

/** The API's path for something of a quote's: its deliveries, revisions, status changes. */
export function quotePath(workspaceId: string, quoteId: string, ...rest: string[]): string {
  return [quotesPath(workspaceId, quoteId), ...rest.map(encodeURIComponent)].join("/");
}

/** The API's public path for a quote's link, or its acceptances and declines: no session. */
export function quoteLinkPath(token: string, ...rest: string[]): string {
  return [`/quote-links/${encodeURIComponent(token)}`, ...rest.map(encodeURIComponent)].join("/");
}

/** Whether s could be a quote link's token, so anything else is the page's 404, never asked about. */
export function isQuoteToken(s: string): boolean {
  return /^[A-Za-z0-9_-]{16,256}$/.test(s);
}

/** Whether s is a quote's ID. */
export function isQuoteId(s: string): boolean {
  return isTypeId(idPrefixes.quote, s);
}

// ---- Money and schedules in words ----

/** What's paid once, as people read it: "$125.00". */
export function formatOneTime(totals: Totals, locale = "en-US"): string {
  return formatAmount(totals.one_time, locale);
}

/** A recurring amount as people read it: "$45.00 a visit", "$120.00 a month". */
export function formatRecurring(amount: Amount & { per: string }, locale = "en-US"): string {
  return formatPrice({ amount: amount.amount, currency: amount.currency, per: amount.per as PricePer }, locale);
}

/** A quote's totals on one line: "$125.00 now, then $45.00 a visit"; "Nothing yet" with no lines. */
export function totalsLine(totals: Totals, locale = "en-US"): string {
  const once = totals.one_time.amount !== 0 ? formatOneTime(totals, locale) : "";
  const recurring = totals.recurring.map((r) => formatRecurring(r, locale)).join(" + ");
  if (once && recurring) return `${once} now, then ${recurring}`;
  return once || recurring || "Nothing yet";
}

/**
 * A recurring line's schedule in words: "Every 2 weeks, from Jan 5, 2027, 9:00 AM (America/New York)"; its rule as
 * written when it can't be said.
 */
export function recurrenceSummary(recurrence: Recurrence, locale = "en-US"): string {
  const how = describeRule(recurrence.rule) ?? recurrence.rule;
  return `${how}, from ${formatLocal(recurrence.starts, locale)} (${recurrence.zone.replaceAll("_", " ")})`;
}

/** How often, as the form's editor says it: every so many weeks or months. */
export type Every = { every: number; unit: "week" | "month" };

/** The RRULE every so many weeks or months makes: "FREQ=WEEKLY", "FREQ=MONTHLY;INTERVAL=3". */
export function everyRule({ every, unit }: Every): string {
  const freq = unit === "week" ? "FREQ=WEEKLY" : "FREQ=MONTHLY";
  const n = Math.max(1, Math.floor(every));
  return n > 1 ? `${freq};INTERVAL=${n}` : freq;
}

/** The editor's choice a rule is, to show it again; null for a rule the editor can't say. */
export function everyOf(rule: string): Every | null {
  const m = /^FREQ=(WEEKLY|MONTHLY)(?:;INTERVAL=([1-9]\d{0,2}))?$/.exec(rule.trim().toUpperCase());
  if (!m) return null;
  return { every: m[2] ? Number(m[2]) : 1, unit: m[1] === "WEEKLY" ? "week" : "month" };
}

// ---- What the form sends ----

/** A line of the form, as typed. */
export type LineDraft = {
  item_id: string;
  quantity: string;
  /** its price, in major units: "" for the catalog's, filled in for a line the quote already has */
  price: string;
  description: string;
  billing: Billing;
  every: string;
  unit: "week" | "month";
  first_day: string;
  first_time: string;
  per: string;
  initial: boolean;
  initial_day: string;
  initial_time: string;
  initial_price: string;
};

/** The form, as typed. */
export type QuoteDraft = {
  id?: string;
  title: string;
  /** who it's for: a customer (with a place), or a contact */
  for: "customer" | "contact";
  customer_id: string;
  place_id: string;
  contact_id: string;
  expires_on: string;
  message: string;
  zone: string;
  lines: LineDraft[];
};

/** What a line's item says about its price: what an override is in. */
export type ItemPrice = { currency: string; per: string };

export type LineBody = {
  item_id: string;
  quantity?: string;
  unit_price?: Rate;
  description?: string;
  billing: Billing;
  recurrence?: Recurrence;
  per?: string;
  initial?: Initial;
};

export type QuoteBody = {
  id?: string;
  title: string;
  customer_id?: string;
  place_id?: string;
  contact_id?: string;
  zone?: string;
  expires_on?: string;
  message?: string;
  lines: LineBody[];
};

/** A new line, empty: once, at the catalog's price, a visit every week if it's made recurring. */
export function emptyLine(): LineDraft {
  return {
    item_id: "",
    quantity: "1",
    price: "",
    description: "",
    billing: "one_time",
    every: "1",
    unit: "week",
    first_day: "",
    first_time: "09:00",
    per: "visit",
    initial: false,
    initial_day: "",
    initial_time: "09:00",
    initial_price: "",
  };
}

const QUANTITY = /^[0-9]{1,18}(\.[0-9]{1,12})?$/;

/**
 * The body a draft makes (POST /quotes), or each field's problem by the name the API gives it (title,
 * lines.0.quantity), so what the browser can see is said before anything is sent. A price typed for a line is in its
 * item's currency and unit.
 */
export function quoteBody(
  d: QuoteDraft,
  items: ReadonlyMap<string, ItemPrice>,
): { ok: true; body: QuoteBody } | { ok: false; errors: Record<string, string> } {
  const errors: Record<string, string> = {};
  const title = d.title.trim();
  if (title === "") errors.title = "Say what the quote is for.";
  if (d.for === "customer" && d.customer_id === "") errors.customer_id = "Choose who it's for.";
  if (d.for === "contact" && d.contact_id === "") errors.contact_id = "Choose who it's for.";
  if (d.expires_on !== "" && !isDay(d.expires_on)) errors.expires_on = "Choose a day.";
  const recurring = d.lines.some((l) => l.billing === "recurring");
  if (recurring && !isZone(d.zone)) errors.zone = "Choose a time zone, such as America/New_York.";
  const lines: LineBody[] = [];
  d.lines.forEach((l, i) => {
    const at = (field: string) => `lines.${i}.${field}`;
    if (l.item_id === "") {
      errors[at("item_id")] = "Choose an item.";
      return;
    }
    const quantity = l.quantity.trim();
    if (quantity !== "" && !(QUANTITY.test(quantity) && /[1-9]/.test(quantity))) {
      errors[at("quantity")] = "Enter how many, more than zero, such as 1 or 2.5.";
    }
    const item = items.get(l.item_id);
    let unit_price: Rate | undefined;
    if (l.price.trim() !== "") {
      const minor = item ? majorToMinor(l.price, item.currency) : undefined;
      if (minor === undefined) errors[at("unit_price")] = "Enter a price in numbers, such as 45 or 1250.00.";
      else if (item) unit_price = { amount: minor, currency: item.currency, per: item.per };
    }
    const line: LineBody = { item_id: l.item_id, billing: l.billing };
    if (quantity !== "") line.quantity = quantity;
    if (unit_price) line.unit_price = unit_price;
    if (l.description.trim() !== "") line.description = l.description.trim();
    if (l.billing === "recurring") {
      const every = Number(l.every);
      if (!Number.isInteger(every) || every < 1 || every > 52) {
        errors[at("recurrence")] = "Repeat every 1 to 52 weeks or months.";
      }
      if (!isDay(l.first_day)) errors[at("recurrence.starts")] = "Choose the first regular visit's day.";
      else if (!/^\d{2}:\d{2}$/.test(l.first_time)) errors[at("recurrence.starts")] = "Choose its time.";
      line.recurrence = {
        rule: everyRule({ every, unit: l.unit }),
        starts: `${l.first_day}T${l.first_time}:00`,
        zone: d.zone,
        exclusions: [],
        additions: [],
      };
      line.per = l.per || "visit";
      if (l.initial) {
        const currency = item?.currency ?? "USD";
        const price = majorToMinor(l.initial_price, currency);
        if (!isDay(l.initial_day) || !/^\d{2}:\d{2}$/.test(l.initial_time)) {
          errors[at("initial.at")] = "Choose the first visit's day and time.";
        } else if (price === undefined || price.includes(".")) {
          errors[at("initial.price")] = "Enter the first visit's price, such as 95.";
        } else {
          line.initial = {
            at: { local: `${l.initial_day}T${l.initial_time}:00`, zone: d.zone },
            price: { amount: Number(price), currency },
          };
        }
      }
    }
    lines.push(line);
  });
  if (Object.keys(errors).length > 0) {
    return { ok: false, errors };
  }
  const message = d.message.trim();
  return {
    ok: true,
    body: {
      ...(d.id ? { id: d.id } : {}),
      title,
      ...(d.for === "customer"
        ? { customer_id: d.customer_id, ...(d.place_id ? { place_id: d.place_id } : {}) }
        : { contact_id: d.contact_id }),
      ...(recurring ? { zone: d.zone } : {}),
      ...(d.expires_on ? { expires_on: d.expires_on } : {}),
      ...(message ? { message } : {}),
      lines,
    },
  };
}

/** A quote's line as the form shows it again, to change a draft. */
export function lineDraftOf(line: QuoteLine): LineDraft {
  const every = line.recurrence ? everyOf(line.recurrence.rule) : null;
  const [first_day = "", time = ""] = line.recurrence ? line.recurrence.starts.split("T") : [];
  const [initial_day = "", initialTime = ""] = line.initial ? line.initial.at.local.split("T") : [];
  return {
    item_id: line.item_id,
    quantity: line.quantity.value,
    price: minorToMajor(line.unit_price.amount, line.unit_price.currency) ?? "",
    description: line.description,
    billing: line.billing,
    every: String(every?.every ?? 1),
    unit: every?.unit ?? "week",
    first_day,
    first_time: time ? time.slice(0, 5) : "09:00",
    per: line.per ?? "visit",
    initial: line.initial !== null,
    initial_day,
    initial_time: initialTime ? initialTime.slice(0, 5) : "09:00",
    initial_price: line.initial
      ? (minorToMajor(String(line.initial.price.amount), line.initial.price.currency) ?? "")
      : "",
  };
}

/** A draft quote as the form shows it again. */
export function quoteDraftOf(quote: Quote): QuoteDraft {
  return {
    id: quote.id,
    title: quote.title,
    for: quote.customer.id ? "customer" : quote.contact_id ? "contact" : "customer",
    customer_id: quote.customer.id ?? "",
    place_id: quote.place?.id ?? "",
    contact_id: quote.customer.id ? "" : (quote.contact_id ?? ""),
    expires_on: quote.expires_on ?? "",
    message: quote.message,
    zone: quote.zone,
    lines: quote.lines.map(lineDraftOf),
  };
}

/**
 * A change to a draft as a merge patch (PATCH): only what's different from the quote as it was shown, a field cleared
 * null, and its lines all of them when any changed (lines replaces every line). A line kept carries its ID; every line
 * its price, which the form shows filled in. Empty when nothing changed.
 */
export function quotePatch(before: Quote, after: QuoteBody): Record<string, unknown> {
  const patch: Record<string, unknown> = {};
  if (after.title !== before.title) patch.title = after.title;
  if (after.customer_id !== undefined) {
    if (after.customer_id !== before.customer.id) patch.customer_id = after.customer_id;
    if ((after.place_id ?? null) !== (before.place?.id ?? null)) patch.place_id = after.place_id ?? null;
  } else {
    if (before.customer.id !== null) {
      patch.customer_id = null;
      if (before.place) patch.place_id = null;
    }
    if ((after.contact_id ?? null) !== before.contact_id) patch.contact_id = after.contact_id ?? null;
  }
  if (after.zone !== undefined && after.zone !== before.zone) patch.zone = after.zone;
  if ((after.expires_on ?? null) !== before.expires_on) patch.expires_on = after.expires_on ?? null;
  if ((after.message ?? "") !== before.message) patch.message = after.message ?? null;
  const was = before.lines.map((l) => JSON.stringify(lineBodyOf(l)));
  const now = after.lines.map((l) => JSON.stringify(l));
  if (was.length !== now.length || was.some((w, i) => w !== now[i])) {
    patch.lines = after.lines.map((l, i) => {
      const kept = before.lines[i];
      return kept && kept.item_id === l.item_id ? { id: kept.id, ...l } : l;
    });
  }
  return patch;
}

/** A line as the form would send it unchanged: what the patch compares against. */
function lineBodyOf(line: QuoteLine): LineBody {
  const out: LineBody = { item_id: line.item_id, billing: line.billing };
  out.quantity = line.quantity.value;
  const price = majorToMinor(
    minorToMajor(line.unit_price.amount, line.unit_price.currency) ?? "",
    line.unit_price.currency,
  );
  if (price !== undefined) out.unit_price = { ...line.unit_price, amount: price };
  if (line.description.trim() !== "") out.description = line.description.trim();
  if (line.billing === "recurring" && line.recurrence) {
    out.recurrence = { ...line.recurrence, exclusions: [], additions: [] };
    out.per = line.per ?? "visit";
    if (line.initial) out.initial = line.initial;
  }
  return out;
}

// ---- The public page ----

/** The most a drawn signature may be, as the API takes it: a PNG data URL of 200 KB. */
export const MAX_QUOTE_SIGNATURE = 200 * 1024;

/** The body accepting a quote (POST /quote-links/{token}/acceptances), or each field's problem first. */
export function acceptanceBody(fields: {
  signed_name: string;
  signature: string | null;
  agreed: boolean;
  consent_version: string;
}):
  | { ok: true; body: { signed_name: string; signature: string; consent_version: string } }
  | { ok: false; errors: Record<string, string> } {
  const errors: Record<string, string> = {};
  const name = fields.signed_name.trim();
  if (name === "") errors.signed_name = "Type your full name.";
  else if (name.length > 200) errors.signed_name = "Your name is 200 characters at most.";
  if (!fields.signature || !fields.signature.startsWith("data:image/png;base64,")) {
    errors.signature = "Sign in the box.";
  } else if (fields.signature.length > MAX_QUOTE_SIGNATURE) {
    errors.signature = "That signature is too detailed to keep: clear it and sign again, more simply.";
  }
  if (!fields.agreed) errors.consent_version = "Tick the box to agree.";
  if (Object.keys(errors).length > 0 || !fields.signature) {
    return { ok: false, errors };
  }
  return {
    ok: true,
    body: { signed_name: name, signature: fields.signature, consent_version: fields.consent_version },
  };
}
