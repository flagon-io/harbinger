// A workspace's catalog: the services it performs and the products it supplies, each with its price, as the app shows
// them, filters them and writes changes to them. Kept free of Next.js so node --test runs it as it is. The API checks
// everything (services/catalog); the app only says what it would refuse before asking.

import { majorToMinor, minorToMajor, type Rate } from "./money.ts";

/** What an item is: a service the business performs, or a product it supplies. */
export type ItemKind = "service" | "product";

/** Whether tax is added to an item's price (exclusive) or already in it (inclusive). */
export type TaxBehavior = "exclusive" | "inclusive";

/** One of a workspace's catalog items, as every member sees it. */
export type Item = {
  id: string;
  kind: ItemKind;
  name: string;
  description: string;
  unit_price: Rate;
  tax_behavior: TaxBehavior;
  tax_code: string;
  /** how long a service usually takes, in whole seconds, or null */
  duration: number | null;
  /** whether it's offered: an inactive item stays on what used it, but isn't offered for anything new */
  active: boolean;
  /** a regulated product's registration number with its regulator, as its label gives it, or "": one with it is regulated */
  registration_number: string;
  /** a regulated product's active ingredients and their share, as its label gives them, or "" */
  active_ingredient: string;
  /** how many times it's been written: sent back in If-Match, so a change made since isn't lost unseen */
  version: number;
  created_at: string;
  updated_at: string;
};

export const ITEM_KINDS = ["service", "product"] as const;

export const TAX_BEHAVIORS = ["exclusive", "inclusive"] as const;

/** An item's kind as people read it: "Service", "Product"; one the app doesn't know yet as the API wrote it. */
export function kindLabel(kind: string): string {
  return kind === "service" ? "Service" : kind === "product" ? "Product" : kind;
}

/** A tax behavior as people read it. */
export function taxBehaviorLabel(behavior: string): string {
  return behavior === "exclusive"
    ? "Tax added on top"
    : behavior === "inclusive"
      ? "Tax included in the price"
      : behavior;
}

/** The longest a service may take, in minutes: 30 days, the API's limit. */
export const MAX_DURATION_MINUTES = 30 * 24 * 60;

/** How long a service takes, in words: 5400 seconds as "1 h 30 min", 86400 as "1 d", 2700 as "45 min". */
export function formatDuration(seconds: number): string {
  const minutes = Math.round(seconds / 60);
  if (minutes < 1) {
    return "Under a minute";
  }
  const days = Math.floor(minutes / 1440);
  const hours = Math.floor((minutes % 1440) / 60);
  const rest = minutes % 60;
  return [days && `${days} d`, hours && `${hours} h`, rest && `${rest} min`].filter(Boolean).join(" ");
}

/** The list's filters: what kind, whether offered, and words in the name; each undefined for any. */
export type CatalogFilter = { kind?: ItemKind; active?: boolean; q?: string };

/** One value of a page's query, or undefined: a repeated one is none. */
function one(value: string | string[] | undefined): string | undefined {
  return typeof value === "string" ? value : undefined;
}

/** The filters a page was given (?kind=&active=&q=): anything it doesn't know is no filter, q at most 200 characters. */
export function catalogFilter(params: {
  kind?: string | string[];
  active?: string | string[];
  q?: string | string[];
}): CatalogFilter {
  const kind = one(params.kind);
  const active = one(params.active);
  const q = one(params.q)?.trim().slice(0, 200);
  return {
    ...(kind === "service" || kind === "product" ? { kind } : {}),
    ...(active === "true" || active === "false" ? { active: active === "true" } : {}),
    ...(q ? { q } : {}),
  };
}

/** Whether any filter is on. */
export function filtered(filter: CatalogFilter): boolean {
  return filter.kind !== undefined || filter.active !== undefined || filter.q !== undefined;
}

/**
 * A page's query for the catalog: its filters, then a page's cursor, each only when it's there. With the API's path,
 * it's what to ask for; with the app's, where a page links to.
 */
export function catalogQuery(filter: CatalogFilter, cursor?: string): string {
  const params = new URLSearchParams();
  if (filter.kind) {
    params.set("kind", filter.kind);
  }
  if (filter.active !== undefined) {
    params.set("active", String(filter.active));
  }
  if (filter.q) {
    params.set("q", filter.q);
  }
  if (cursor) {
    params.set("cursor", cursor);
  }
  const query = params.toString();
  return query === "" ? "" : `?${query}`;
}

/** What an item's form holds, as typed: the price in major units, the duration in minutes, "" for none. */
export type ItemFields = {
  kind: string;
  name: string;
  description: string;
  price: string;
  currency: string;
  per: string;
  duration: string;
  tax_behavior: string;
  tax_code: string;
  registration_number: string;
  active_ingredient: string;
};

/** An item as its form starts: what it is now, the price in major units and the duration in minutes. */
export function itemFields(item: Item): ItemFields {
  return {
    kind: item.kind,
    name: item.name,
    description: item.description,
    price: minorToMajor(item.unit_price.amount, item.unit_price.currency) ?? item.unit_price.amount,
    currency: item.unit_price.currency,
    per: item.unit_price.per,
    duration: item.duration === null ? "" : String(Math.round(item.duration / 60)),
    tax_behavior: item.tax_behavior,
    tax_code: item.tax_code,
    registration_number: item.registration_number ?? "",
    active_ingredient: item.active_ingredient ?? "",
  };
}

/** The fields a form sent, by name, each trimmed, "" for one it didn't. */
export function fieldsOf(form: { get(name: string): unknown }): ItemFields {
  const get = (name: string) => {
    const value = form.get(name);
    return typeof value === "string" ? value.trim() : "";
  };
  return {
    kind: get("kind"),
    name: get("name"),
    description: get("description"),
    price: get("price"),
    currency: get("currency"),
    per: get("per"),
    duration: get("duration"),
    tax_behavior: get("tax_behavior"),
    tax_code: get("tax_code"),
    registration_number: get("registration_number"),
    active_ingredient: get("active_ingredient"),
  };
}

/** What's wrong with a form's fields before asking the API, by the API's field names. */
export type FieldErrors = Record<string, string>;

/** A form's price, as the API takes it, or the error to show on its field. */
function rateOf(fields: ItemFields): { rate: Rate } | { errors: FieldErrors } {
  const amount = majorToMinor(fields.price, fields.currency);
  if (amount === undefined) {
    return { errors: { "unit_price.amount": "Enter a price of zero or more, such as 125.00." } };
  }
  return { rate: { amount, currency: fields.currency, per: fields.per } };
}

/** A form's duration, in seconds, or null for none; only a service has one. */
function durationOf(fields: ItemFields): { duration: number | null } | { errors: FieldErrors } {
  if (fields.kind !== "service" || fields.duration === "") {
    return { duration: null };
  }
  const minutes = Number(fields.duration);
  if (!Number.isInteger(minutes) || minutes < 1 || minutes > MAX_DURATION_MINUTES) {
    return { errors: { duration: `Enter whole minutes, from 1 to ${MAX_DURATION_MINUTES.toLocaleString("en-US")}.` } };
  }
  return { duration: minutes * 60 };
}

/** A product's registration number and active ingredients, those given; a service carries neither. */
function regulatedOf(fields: ItemFields): { registration_number?: string; active_ingredient?: string } {
  if (fields.kind !== "product") {
    return {};
  }
  return {
    ...(fields.registration_number ? { registration_number: fields.registration_number } : {}),
    ...(fields.active_ingredient ? { active_ingredient: fields.active_ingredient } : {}),
  };
}

/** The body making an item (POST /catalog-items), or what's wrong with the form first. */
export function newItemBody(fields: ItemFields): { body: Record<string, unknown> } | { errors: FieldErrors } {
  const price = rateOf(fields);
  const duration = durationOf(fields);
  if ("errors" in price || "errors" in duration) {
    return { errors: { ...("errors" in price ? price.errors : {}), ...("errors" in duration ? duration.errors : {}) } };
  }
  return {
    body: {
      kind: fields.kind,
      name: fields.name,
      ...(fields.description ? { description: fields.description } : {}),
      unit_price: price.rate,
      ...(fields.tax_behavior ? { tax_behavior: fields.tax_behavior } : {}),
      ...(duration.duration !== null ? { duration: duration.duration } : {}),
      ...regulatedOf(fields),
    },
  };
}

/**
 * The merge patch changing an item to what its form holds (PATCH /catalog-items/{id}): only what differs, a cleared
 * description or duration as null, a product's duration cleared. Empty when nothing changed; or what's wrong first.
 */
export function itemPatch(
  item: Item,
  fields: ItemFields,
): { patch: Record<string, unknown> } | { errors: FieldErrors } {
  const price = rateOf(fields);
  const duration = durationOf(fields);
  if ("errors" in price || "errors" in duration) {
    return { errors: { ...("errors" in price ? price.errors : {}), ...("errors" in duration ? duration.errors : {}) } };
  }
  const patch: Record<string, unknown> = {};
  if (fields.kind !== item.kind) {
    patch.kind = fields.kind;
  }
  if (fields.name !== item.name) {
    patch.name = fields.name;
  }
  if (fields.description !== item.description) {
    patch.description = fields.description === "" ? null : fields.description;
  }
  const was = item.unit_price;
  // The same price written another way ("125.50" for "125.5") is no change: compared in minor units, as kept.
  const amount = majorToMinor(minorToMajor(was.amount, was.currency) ?? was.amount, was.currency);
  if (price.rate.amount !== amount || price.rate.currency !== was.currency || price.rate.per !== was.per) {
    patch.unit_price = price.rate;
  }
  if (fields.tax_behavior !== item.tax_behavior) {
    patch.tax_behavior = fields.tax_behavior;
  }
  if (fields.tax_code !== "" && fields.tax_code !== item.tax_code) {
    patch.tax_code = fields.tax_code;
  }
  // Compared in whole minutes, as the form shows it.
  const kept = item.duration === null ? null : Math.round(item.duration / 60) * 60;
  if (duration.duration !== kept) {
    patch.duration = duration.duration;
  }
  // A service carries neither: one made a service drops what it had as a product.
  const regulated = regulatedOf(fields);
  for (const key of ["registration_number", "active_ingredient"] as const) {
    const next = regulated[key] ?? "";
    if (next !== (item[key] ?? "")) {
      patch[key] = next === "" ? null : next;
    }
  }
  return { patch };
}

/** The API's path for a workspace's catalog, or one of its items. */
export function catalogPath(workspaceId: string, itemId?: string): string {
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/catalog-items`;
  return itemId === undefined ? base : `${base}/${encodeURIComponent(itemId)}`;
}
