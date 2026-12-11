// A workspace's application records: regulated products applied at a place, kept as regulators require and never
// changed (services/applicationrecords). What the technician's form holds and checks before sending, from the rules of
// the stop's jurisdiction, the body it sends, a correction's chain, and the office's list's filters. Kept free of
// Next.js and React so node --test runs it as it is. The API checks everything again; the app only says first what it
// would refuse.

import type { Address, Point } from "./agreements.ts";
import type { Recorded } from "./visits.ts";
import { instantOf, isDate, isoInstant, localAt } from "./zoned.ts";

/** A decimal written as given, and its unit. */
export type Quantity = { value: string; unit: string };

/** An application record, as the API answers it: a snapshot of everything as it was when it was applied. */
export type ApplicationRecord = {
  id: string;
  corrects_id: string | null;
  corrected_by_id: string | null;
  jurisdiction: string;
  product: { item_id: string | null; name: string; registration_number: string; active_ingredient: string };
  amount: Quantity;
  rate: Quantity | null;
  area: Quantity | null;
  target: string;
  method: string;
  weather: {
    temperature: { value: string; unit: string } | null;
    wind_speed: { value: string; unit: string } | null;
    wind_direction: string;
    conditions: string;
  };
  applied_at: string;
  zone: string;
  applicator: { user_id: string | null; name: string; license_number: string };
  customer: { id: string | null; name: string };
  place: { id: string | null; address: Address | null; point: Point | null };
  location: string;
  visit_id: string | null;
  job_id: string | null;
  notes: string;
  recorded: Recorded;
  received_at: string;
  created_by: string | null;
  version: number;
};

/** A jurisdiction, as the API answers it: the fields a record made there must have, and how long it's kept. */
export type Jurisdiction = {
  id: string;
  code: string;
  name: string;
  required_fields: string[];
  retention_years: number;
};

/** A regulated product, from the catalog: what a technician picks, and what the record copies. */
export type RegulatedProduct = { id: string; name: string; registration_number: string; active_ingredient: string };

/** Where a product was applied: the visit or job, who for, and the place, as the stop shows them. */
export type AppliedAt = {
  visitId?: string;
  jobId?: string;
  customer: { id?: string; name: string };
  place: { id?: string; address: Address | null; point: Point | null };
  /** the IANA zone the stop is in: the form's time is its wall clock */
  zone: string;
};

/** Who applied it: the signed-in member, or, for a correction, whom the record names (by ID, if it has one). */
export type Applicator = { id?: string; name: string };

/** The units a temperature and a wind speed may be in, as the API takes them. */
export const TEMPERATURE_UNITS = ["F", "C"] as const;
export const WIND_SPEED_UNITS = ["mph", "km/h", "m/s", "kn"] as const;

/** Where the wind came from, as compass points. */
export const WIND_DIRECTIONS = ["N", "NE", "E", "SE", "S", "SW", "W", "NW"] as const;

/** Units an amount, a rate and an area are commonly written in: offered, never the only ones. */
export const AMOUNT_UNITS = ["fl oz", "gal", "oz", "lb", "ml", "l", "g", "kg"] as const;
export const RATE_UNITS = ["fl oz/gal", "oz/gal", "fl oz/1000 sq ft", "lb/1000 sq ft", "ml/l", "%"] as const;
export const AREA_UNITS = ["sq ft", "linear ft", "acre", "sq m"] as const;

/** What the form holds, as typed, by the API's own names, so the API's errors land on the field they're about. */
export type AppliedFields = {
  jurisdiction: string;
  "product.item_id": string;
  "amount.value": string;
  "amount.unit": string;
  "rate.value": string;
  "rate.unit": string;
  "area.value": string;
  "area.unit": string;
  target: string;
  method: string;
  location: string;
  "weather.temperature.value": string;
  "weather.temperature.unit": string;
  "weather.wind_speed.value": string;
  "weather.wind_speed.unit": string;
  "weather.wind_direction": string;
  "weather.conditions": string;
  "applicator.license_number": string;
  /** the wall clock in the stop's zone: "2027-01-12T09:30" */
  applied_at: string;
  notes: string;
};

/** Every field the form has, in its order. */
export const APPLIED_FIELDS = [
  "jurisdiction",
  "product.item_id",
  "amount.value",
  "amount.unit",
  "rate.value",
  "rate.unit",
  "area.value",
  "area.unit",
  "target",
  "method",
  "location",
  "weather.temperature.value",
  "weather.temperature.unit",
  "weather.wind_speed.value",
  "weather.wind_speed.unit",
  "weather.wind_direction",
  "weather.conditions",
  "applicator.license_number",
  "applied_at",
  "notes",
] as const satisfies readonly (keyof AppliedFields)[];

/**
 * The form's field that holds each field a jurisdiction can require, for those the technician types. The rest are
 * filled from what's chosen and where it's done: the product's from the catalog, the applicator from who's signed in,
 * the customer, the place, the visit and the job from the stop.
 */
const TYPED: Readonly<Record<string, keyof AppliedFields>> = {
  rate: "rate.value",
  area: "area.value",
  target: "target",
  method: "method",
  location: "location",
  "weather.temperature": "weather.temperature.value",
  "weather.wind_speed": "weather.wind_speed.value",
  "weather.wind_direction": "weather.wind_direction",
  "weather.conditions": "weather.conditions",
  "applicator.license_number": "applicator.license_number",
  notes: "notes",
};

/** A required field, as people read it. */
const LABELS: Readonly<Record<string, string>> = {
  "product.item_id": "the product, from the catalog",
  "product.registration_number": "the product's registration number",
  "product.active_ingredient": "the product's active ingredients",
  rate: "the rate",
  area: "the area treated",
  target: "the target",
  method: "the method",
  location: "where at the place",
  "weather.temperature": "the temperature",
  "weather.wind_speed": "the wind speed",
  "weather.wind_direction": "the wind direction",
  "weather.conditions": "the conditions",
  "applicator.user_id": "the applicator",
  "applicator.license_number": "the applicator's license number",
  "customer.id": "the customer",
  "customer.name": "the customer's name",
  "place.id": "the place",
  "place.address": "the place's address",
  "place.point": "the place's location on the map",
  visit_id: "the visit",
  job_id: "the job",
  notes: "notes",
};

/** A field a jurisdiction can require, as people read it. */
export function requiredFieldLabel(field: string): string {
  return LABELS[field] ?? field;
}

/** The form's fields a jurisdiction requires, beside the amount, the product and the time, which every record needs. */
export function requiredInputs(jurisdiction: Jurisdiction | undefined): Set<keyof AppliedFields> {
  const out = new Set<keyof AppliedFields>([
    "jurisdiction",
    "product.item_id",
    "amount.value",
    "amount.unit",
    "applied_at",
  ]);
  for (const f of jurisdiction?.required_fields ?? []) {
    const typed = TYPED[f];
    if (typed) {
      out.add(typed);
      if (typed.endsWith(".value")) {
        out.add(typed.replace(/\.value$/, ".unit") as keyof AppliedFields);
      }
    }
  }
  return out;
}

/** The jurisdiction a place falls in by its address (its country and region, "US-DE"), if the workspace has it. */
export function jurisdictionFor(
  address: Address | null,
  jurisdictions: readonly Jurisdiction[],
): Jurisdiction | undefined {
  if (!address?.region) {
    return undefined;
  }
  const code = `${address.country}-${address.region}`.toUpperCase();
  return jurisdictions.find((j) => j.code === code);
}

/** The local time it is now in zone, to the minute, as the form's time takes it: "2027-01-12T09:30". */
export function localNow(zone: string, now: number = Date.now()): string {
  return localAt(now, zone).slice(0, 16);
}

/** A new record's form: the jurisdiction the place falls in, now, and the license as it was last recorded. */
export function blankFields(input: {
  jurisdiction?: string;
  license?: string;
  zone: string;
  now?: number;
}): AppliedFields {
  return {
    jurisdiction: input.jurisdiction ?? "",
    "product.item_id": "",
    "amount.value": "",
    "amount.unit": "",
    "rate.value": "",
    "rate.unit": "",
    "area.value": "",
    "area.unit": "",
    target: "",
    method: "",
    location: "",
    "weather.temperature.value": "",
    "weather.temperature.unit": "F",
    "weather.wind_speed.value": "",
    "weather.wind_speed.unit": "mph",
    "weather.wind_direction": "",
    "weather.conditions": "",
    "applicator.license_number": input.license ?? "",
    applied_at: localNow(input.zone, input.now),
    notes: "",
  };
}

/** The next product's form at the same stop: what the place and the day had kept, the product and its amounts cleared. */
export function nextProduct(fields: AppliedFields): AppliedFields {
  return {
    ...fields,
    "product.item_id": "",
    "amount.value": "",
    "amount.unit": "",
    "rate.value": "",
    "rate.unit": "",
    target: "",
    notes: "",
  };
}

/** A correction's form: the record as it was made, its time in its own zone, to change what was wrong. */
export function fieldsFromRecord(r: ApplicationRecord): AppliedFields {
  return {
    jurisdiction: r.jurisdiction,
    "product.item_id": r.product.item_id ?? "",
    "amount.value": r.amount.value,
    "amount.unit": r.amount.unit,
    "rate.value": r.rate?.value ?? "",
    "rate.unit": r.rate?.unit ?? "",
    "area.value": r.area?.value ?? "",
    "area.unit": r.area?.unit ?? "",
    target: r.target,
    method: r.method,
    location: r.location,
    "weather.temperature.value": r.weather.temperature?.value ?? "",
    "weather.temperature.unit": r.weather.temperature?.unit ?? "F",
    "weather.wind_speed.value": r.weather.wind_speed?.value ?? "",
    "weather.wind_speed.unit": r.weather.wind_speed?.unit ?? "mph",
    "weather.wind_direction": r.weather.wind_direction,
    "weather.conditions": r.weather.conditions,
    "applicator.license_number": r.applicator.license_number,
    applied_at: localAt(Date.parse(r.applied_at), r.zone).slice(0, 16),
    notes: "",
  };
}

/** Who a correction says applied it: whom the record names, whoever corrects it. */
export function applicatorOf(r: ApplicationRecord): Applicator {
  return { ...(r.applicator.user_id ? { id: r.applicator.user_id } : {}), name: r.applicator.name };
}

/** Where a correction is applied: the record's own place, customer, visit and job, as it kept them. */
export function appliedAtOf(r: ApplicationRecord): AppliedAt {
  return {
    ...(r.visit_id ? { visitId: r.visit_id } : {}),
    ...(r.job_id ? { jobId: r.job_id } : {}),
    customer: { ...(r.customer.id ? { id: r.customer.id } : {}), name: r.customer.name },
    place: { ...(r.place.id ? { id: r.place.id } : {}), address: r.place.address, point: r.place.point },
    zone: r.zone,
  };
}

/** The fields a form sent, by name, each trimmed, "" for one it didn't. */
export function appliedFieldsOf(form: { get(name: string): unknown }): AppliedFields {
  const out = {} as AppliedFields;
  for (const name of APPLIED_FIELDS) {
    const value = form.get(name);
    out[name] = typeof value === "string" ? value.trim() : "";
  }
  return out;
}

/** The body of POST /application-records, as a phone's queue would replay it. */
export type AppliedBody = {
  id: string;
  corrects_id?: string;
  jurisdiction: string;
  product: { item_id: string; name: string; registration_number?: string; active_ingredient?: string };
  amount: Quantity;
  rate?: Quantity;
  area?: Quantity;
  target?: string;
  method?: string;
  location?: string;
  weather?: {
    temperature?: { value: string; unit: string };
    wind_speed?: { value: string; unit: string };
    wind_direction?: string;
    conditions?: string;
  };
  applied_at: string;
  zone: string;
  applicator: { user_id?: string; name: string; license_number?: string };
  customer?: { id?: string; name?: string };
  place?: { id?: string; address?: Address; point?: Point };
  visit_id?: string;
  job_id?: string;
  notes?: string;
  recorded: Recorded;
};

const DECIMAL = /^[0-9]{1,12}(\.[0-9]{1,6})?$/;
const TEMPERATURE = /^-?[0-9]{1,3}(\.[0-9]{1,2})?$/;
const SPEED = /^[0-9]{1,3}(\.[0-9]{1,2})?$/;
const LOCAL_MINUTE = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/;

/** How far ahead of the device's clock a time may be before it's refused: a clock a little off isn't a mistake. */
const AHEAD = 5 * 60_000;

/** A quantity as the API takes it, the error to show on its field, or none when it's left empty. */
function quantityOf(
  errors: Record<string, string>,
  field: "amount" | "rate" | "area",
  value: string,
  unit: string,
): Quantity | undefined {
  if (value === "" && unit === "") {
    return undefined;
  }
  const v = value.replace(/,/g, "");
  if (!DECIMAL.test(v)) {
    errors[`${field}.value`] = "Enter a number of zero or more, such as 1.5, with up to 6 places after the point.";
  } else if (unit === "") {
    errors[`${field}.unit`] = "Give its unit, as the label writes it.";
  }
  return { value: v, unit };
}

/**
 * The record's body, or what's wrong with the form first, by the API's field names: every record has its product, its
 * amount and when it was applied, and the stop's jurisdiction may require more. A correction says what it corrects,
 * and why, in its notes.
 */
export function appliedBody(input: {
  id: string;
  fields: AppliedFields;
  jurisdictions: readonly Jurisdiction[];
  products: readonly RegulatedProduct[];
  at: AppliedAt;
  applicator: Applicator;
  recorded: Recorded;
  correctsId?: string;
  now?: number;
}): { ok: true; body: AppliedBody } | { ok: false; message: string; errors: Record<string, string> } {
  const f = input.fields;
  const errors: Record<string, string> = {};
  const jurisdiction = input.jurisdictions.find((j) => j.code === f.jurisdiction);
  if (!jurisdiction) {
    errors.jurisdiction = "Choose the jurisdiction the place is in.";
  }
  const product = input.products.find((p) => p.id === f["product.item_id"]);
  if (!product) {
    errors["product.item_id"] = "Choose the product applied.";
  }
  const amount = quantityOf(errors, "amount", f["amount.value"], f["amount.unit"]);
  if (!amount && !errors["amount.value"]) {
    errors["amount.value"] = "Enter how much was applied.";
  }
  const rate = quantityOf(errors, "rate", f["rate.value"], f["rate.unit"]);
  const area = quantityOf(errors, "area", f["area.value"], f["area.unit"]);
  const temperature = f["weather.temperature.value"];
  if (temperature !== "" && !TEMPERATURE.test(temperature)) {
    errors["weather.temperature.value"] = "Enter degrees, such as 62 or -2.5.";
  }
  const wind = f["weather.wind_speed.value"];
  if (wind !== "" && !SPEED.test(wind)) {
    errors["weather.wind_speed.value"] = "Enter a speed of zero or more, such as 5.";
  }
  let appliedAt = "";
  if (!LOCAL_MINUTE.test(f.applied_at) || !isDate(f.applied_at.slice(0, 10))) {
    errors.applied_at = "Enter when it was applied.";
  } else {
    const ms = instantOf(f.applied_at, input.at.zone);
    if (ms > (input.now ?? Date.now()) + AHEAD) {
      errors.applied_at = "That's still to come: enter when it was applied.";
    }
    appliedAt = isoInstant(ms);
  }
  if (input.correctsId && f.notes === "") {
    errors.notes = "Say what's corrected, and why.";
  }
  const missing: string[] = [];
  for (const field of jurisdiction?.required_fields ?? []) {
    const typed = TYPED[field];
    if (typed) {
      if (f[typed] === "" && !errors[typed]) {
        errors[typed] = `${jurisdiction?.name ?? "The jurisdiction"} requires it.`;
      }
      continue;
    }
    const has: Record<string, boolean> = {
      "product.item_id": Boolean(product),
      "product.registration_number": Boolean(product?.registration_number),
      "product.active_ingredient": Boolean(product?.active_ingredient),
      "applicator.user_id": Boolean(input.applicator.id),
      "customer.id": Boolean(input.at.customer.id),
      "customer.name": input.at.customer.name !== "",
      "place.id": Boolean(input.at.place.id),
      "place.address": Boolean(input.at.place.address),
      "place.point": Boolean(input.at.place.point),
      visit_id: Boolean(input.at.visitId),
      job_id: Boolean(input.at.jobId),
    };
    if (product && (field === "product.registration_number" || field === "product.active_ingredient")) {
      if (!has[field]) {
        errors["product.item_id"] =
          `${jurisdiction?.name ?? "The jurisdiction"} requires ${requiredFieldLabel(field)}, which the catalog doesn't have for this product. Ask whoever keeps the catalog to add it.`;
      }
      continue;
    }
    if (has[field] === false) {
      missing.push(requiredFieldLabel(field));
    }
  }
  if (missing.length > 0) {
    errors.jurisdiction = `${jurisdiction?.name ?? "The jurisdiction"} requires ${missing.join(", ")}, which this stop doesn't have.`;
  }
  if (Object.keys(errors).length > 0 || !product || !amount || !jurisdiction) {
    return { ok: false, message: "Check what's marked, then record it again.", errors };
  }
  const weather = {
    ...(temperature !== "" ? { temperature: { value: temperature, unit: f["weather.temperature.unit"] || "F" } } : {}),
    ...(wind !== "" ? { wind_speed: { value: wind, unit: f["weather.wind_speed.unit"] || "mph" } } : {}),
    ...(f["weather.wind_direction"] ? { wind_direction: f["weather.wind_direction"] } : {}),
    ...(f["weather.conditions"] ? { conditions: f["weather.conditions"] } : {}),
  };
  const { customer, place } = input.at;
  const placeBody = {
    ...(place.id ? { id: place.id } : {}),
    ...(place.address ? { address: place.address } : {}),
    ...(place.point ? { point: place.point } : {}),
  };
  return {
    ok: true,
    body: {
      id: input.id,
      ...(input.correctsId ? { corrects_id: input.correctsId } : {}),
      jurisdiction: jurisdiction.code,
      product: {
        item_id: product.id,
        name: product.name,
        ...(product.registration_number ? { registration_number: product.registration_number } : {}),
        ...(product.active_ingredient ? { active_ingredient: product.active_ingredient } : {}),
      },
      amount,
      ...(rate ? { rate } : {}),
      ...(area ? { area } : {}),
      ...(f.target ? { target: f.target } : {}),
      ...(f.method ? { method: f.method } : {}),
      ...(f.location ? { location: f.location } : {}),
      ...(Object.keys(weather).length > 0 ? { weather } : {}),
      applied_at: appliedAt,
      zone: input.at.zone,
      applicator: {
        ...(input.applicator.id ? { user_id: input.applicator.id } : {}),
        name: input.applicator.name,
        ...(f["applicator.license_number"] ? { license_number: f["applicator.license_number"] } : {}),
      },
      ...(customer.id || customer.name
        ? {
            customer: {
              ...(customer.id ? { id: customer.id } : {}),
              ...(customer.name ? { name: customer.name } : {}),
            },
          }
        : {}),
      ...(Object.keys(placeBody).length > 0 ? { place: placeBody } : {}),
      ...(input.at.visitId ? { visit_id: input.at.visitId } : {}),
      ...(input.at.jobId ? { job_id: input.at.jobId } : {}),
      ...(f.notes ? { notes: f.notes } : {}),
      recorded: input.recorded,
    },
  };
}

/** A quantity in words: "1.5 fl oz". */
export function formatQuantity(q: Quantity | null): string {
  return q ? `${q.value} ${q.unit}` : "";
}

/** When it was applied, on its own wall clock, with its zone: "Jan 12, 2027, 9:30 AM (America/New York)". */
export function formatApplied(r: Pick<ApplicationRecord, "applied_at" | "zone">, locale = "en-US"): string {
  const when = new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "short", timeZone: r.zone }).format(
    new Date(r.applied_at),
  );
  return `${when} (${r.zone.replaceAll("_", " ")})`;
}

/**
 * A record's chain of corrections, the newest first: from the latest, each record it corrects in turn, back to the one
 * first made. get answers a record by its ID, or undefined; a chain is read at most max deep.
 */
export async function chainOf(
  latest: ApplicationRecord,
  get: (id: string) => Promise<ApplicationRecord | undefined>,
  max = 25,
): Promise<ApplicationRecord[]> {
  const out = [latest];
  let at = latest;
  while (at.corrects_id && out.length < max) {
    const prior = await get(at.corrects_id);
    if (!prior) {
      break;
    }
    out.push(prior);
    at = prior;
  }
  return out;
}

/** The office's filters on the list: applied from and until (dates, both included), by whom, and what. */
export type RecordsFilter = { from?: string; until?: string; applicator?: string; product?: string };

/** One value of a page's query, or undefined: a repeated one is none. */
function one(value: string | string[] | undefined): string | undefined {
  return typeof value === "string" && value !== "" ? value : undefined;
}

/** The filters a page was given (?from=&until=&applicator=&product=): anything it can't read is no filter. */
export function recordsFilter(params: Record<string, string | string[] | undefined>): RecordsFilter {
  const from = one(params.from);
  const until = one(params.until);
  const applicator = one(params.applicator);
  const product = one(params.product);
  return {
    ...(from && isDate(from) ? { from } : {}),
    ...(until && isDate(until) ? { until } : {}),
    ...(applicator && /^user_[0-9a-z]{26}$/.test(applicator) ? { applicator } : {}),
    ...(product && /^item_[0-9a-z]{26}$/.test(product) ? { product } : {}),
  };
}

/** Whether any filter is on. */
export function recordsFiltered(filter: RecordsFilter): boolean {
  return Object.keys(filter).length > 0;
}

/** The day after a date: "2027-01-12" is followed by "2027-01-13". */
function dayAfter(date: string): string {
  const d = new Date(`${date}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + 1);
  return d.toISOString().slice(0, 10);
}

/** A window of dates in zone, both included, as the instants the API takes, half-open. */
export function windowOf(
  from: string | undefined,
  until: string | undefined,
  zone: string,
): {
  from?: string;
  until?: string;
} {
  return {
    ...(from ? { from: isoInstant(instantOf(from, zone)) } : {}),
    ...(until ? { until: isoInstant(instantOf(dayAfter(until), zone)) } : {}),
  };
}

/** The API's query for the list (GET /application-records): the filters, dates in zone, then a page's cursor. */
export function recordsApiQuery(filter: RecordsFilter, zone: string, cursor?: string): string {
  const params = new URLSearchParams();
  const w = windowOf(filter.from, filter.until, zone);
  if (w.from) params.set("applied_from", w.from);
  if (w.until) params.set("applied_until", w.until);
  if (filter.applicator) params.set("applicator_id", filter.applicator);
  if (filter.product) params.set("product_item_id", filter.product);
  if (cursor) params.set("cursor", cursor);
  const q = params.toString();
  return q === "" ? "" : `?${q}`;
}

/** The page's own query, for links: the filters, the zone they're read in, then a page's cursor. */
export function recordsPageQuery(filter: RecordsFilter, zone?: string, cursor?: string): string {
  const params = new URLSearchParams();
  if (filter.from) params.set("from", filter.from);
  if (filter.until) params.set("until", filter.until);
  if (filter.applicator) params.set("applicator", filter.applicator);
  if (filter.product) params.set("product", filter.product);
  if (zone && recordsFiltered(filter)) params.set("tz", zone);
  if (cursor) params.set("cursor", cursor);
  const q = params.toString();
  return q === "" ? "" : `?${q}`;
}

/** The API's path for application records in the workspace, or one of them, or what's under them. */
export function recordsPath(workspaceId: string, ...segments: string[]): string {
  return [
    `/workspaces/${encodeURIComponent(workspaceId)}/application-records`,
    ...segments.map(encodeURIComponent),
  ].join("/");
}

/** The API's path for the workspace's jurisdictions. */
export function jurisdictionsPath(workspaceId: string): string {
  return `/workspaces/${encodeURIComponent(workspaceId)}/jurisdictions`;
}

/** The report's query (GET /application-records/report.csv): the jurisdiction, and a window of dates in zone. */
export function reportQuery(input: {
  jurisdiction: string;
  from: string;
  until: string;
  zone: string;
}): string | undefined {
  if (!/^[A-Z0-9]+(-[A-Z0-9]+)*$/.test(input.jurisdiction) || !isDate(input.from) || !isDate(input.until)) {
    return undefined;
  }
  if (input.until < input.from) {
    return undefined;
  }
  const w = windowOf(input.from, input.until, input.zone);
  return `?${new URLSearchParams({ jurisdiction: input.jurisdiction, from: w.from ?? "", until: w.until ?? "" })}`;
}
