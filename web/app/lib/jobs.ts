// The Field service app's jobs: work done for a customer at one of its places, priced from the catalog, and the visit
// booked for it on a technician's schedule, as the app shows them, filters them, lays them on the dispatch board and
// writes changes to them. Kept free of Next.js so node --test runs it as it is. The API checks everything
// (services/fieldservice); the app only says what it would refuse before asking. Local times are strings in their
// zone, and their math is lib/zoned.ts's.

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

import { formatAmount, type Amount, type Rate, unitLabel } from "./money.ts";
import type { Booking, LocalTime } from "./schedule.ts";
import { formatTime, isDate, localParts, minutesBetween } from "./zoned.ts";

/** Where a job is: new (no visit booked), scheduled (one booked), in progress, done, or cancelled. */
export type JobStatus = "new" | "scheduled" | "in_progress" | "done" | "cancelled";

/** The statuses, in the order work goes through them. */
export const JOB_STATUSES = [
  "new",
  "scheduled",
  "in_progress",
  "done",
  "cancelled",
] as const satisfies readonly JobStatus[];

/** A place's address, as entered. */
export type Address = {
  country: string;
  lines: string[];
  dependent_locality?: string | null;
  locality?: string | null;
  region?: string | null;
  postal_code?: string | null;
  sorting_code?: string | null;
};

/** One line of a job: a catalog item, how many, and the price it had when it was added. */
export type JobLine = {
  id: string;
  item_id: string;
  name: string;
  kind: string;
  quantity: { value: string; unit: string };
  unit_price: Rate;
  tax_behavior: string;
  tax_code: string;
  /** a service's usual time per unit, in seconds; null for a product */
  duration: number | null;
  amount: Amount;
};

/**
 * Where a visit stands: held or scheduled (planned, assigned or not), dispatched, on the way (en_route), on site, then
 * completed, not completed (nothing could be done there) or cancelled (called off before anyone went).
 */
export type VisitStatus =
  "held" | "scheduled" | "dispatched" | "en_route" | "on_site" | "completed" | "not_completed" | "cancelled";

/**
 * A trip to do a job: when, local where it happens and as the instants it runs between (UTC), each null until it has a
 * time; the window promised; who does it, once assigned; its place in their day; and where it stands.
 */
export type Visit = {
  id: string;
  job_id: string;
  status: VisitStatus;
  /** why it was not completed or cancelled; null otherwise */
  status_reason: string | null;
  start_at: LocalTime | null;
  end_at: LocalTime | null;
  start: string | null;
  end: string | null;
  /** the arrival window promised, local in the visit's zone, or null */
  window: { start: LocalTime; end: LocalTime } | null;
  technician: { resource_id: string; name: string } | null;
  /** the booking holding the technician's time, in Scheduling, or null */
  booking_id: string | null;
  /** its place in its technician's day, from 1, or null */
  route_position: number | null;
  /** pinned where it is: route planning leaves it */
  is_locked: boolean;
  arrived_at: string | null;
  completed_at: string | null;
  version: number;
  created_at: string;
  updated_at: string;
};

/** Whether a visit has ended: completed, not completed or cancelled. Anything else is still to come or under way. */
export function visitEnded(status: string): boolean {
  return status === "completed" || status === "not_completed" || status === "cancelled";
}

/** A job, as every member sees it. */
export type Job = {
  id: string;
  summary: string;
  notes: string;
  status: JobStatus;
  /** where it came from: an agreement's occurrence, or a request made here */
  source: "occurrence" | "request";
  /** the agreement whose occurrence made it, and that occurrence; null for a request */
  agreement_id: string | null;
  occurrence_id: string | null;
  customer: { id: string; name: string };
  place: { id: string; label: string; address: Address };
  /** who does it, a resource in Scheduling, once assigned */
  technician: { resource_id: string; name: string } | null;
  /** its latest visit: the one under way, if there is one */
  visit: Visit | null;
  /** every visit it has had, oldest first */
  visits: Visit[];
  lines: JobLine[];
  /** the lines' amounts added up, one per currency, before tax */
  totals: Amount[];
  /** how many times it's been written: sent back in If-Match, so a change made since isn't lost unseen */
  version: number;
  created_at: string;
  updated_at: string;
};

/** A customer, as the Customers app lists them: only what a job needs. */
export type Customer = { id: string; name: string };

/** One of a customer's places, as the Customers app lists them. */
export type Place = { id: string; customer_id: string; label: string; address: Address };

/** What a booking's subject is when it's a job's visit. */
export const JOB_SUBJECT = "fieldservice.job";

/** What a visit is answered when the technician is booked then (409); the API's why follows. */
export const ALREADY_BOOKED = "That technician is already booked then";

/** The longest a visit may be, in minutes: 14 days, the API's limit. */
export const MAX_VISIT_MINUTES = 14 * 24 * 60;

/** A status as people read it; one the app doesn't know yet as the API wrote it. */
export function statusLabel(status: string): string {
  switch (status) {
    case "new":
      return "New";
    case "scheduled":
      return "Scheduled";
    case "in_progress":
      return "In progress";
    case "done":
      return "Done";
    case "cancelled":
      return "Cancelled";
    default:
      return status;
  }
}

/** A status's tone, for the workspace's one StatusBadge: work under way is live, work done is settled, work not
 * started is pending, and work called off is failed. */
export function statusTone(status: string): "live" | "settled" | "pending" | "failed" {
  switch (status) {
    case "in_progress":
      return "live";
    case "done":
      return "settled";
    case "cancelled":
      return "failed";
    default:
      return "pending";
  }
}

/** Where a job may go by a status change, as the API allows: scheduled, and new again, come from its visit. */
export function nextStatuses(status: string): JobStatus[] {
  switch (status) {
    case "new":
    case "scheduled":
      return ["in_progress", "cancelled"];
    case "in_progress":
      return ["done", "cancelled"];
    case "cancelled":
      return ["new"];
    default:
      return [];
  }
}

/** The button moving a job to a status: "Start work", "Mark done", "Cancel job", "Reopen". */
export function statusAction(to: JobStatus): string {
  switch (to) {
    case "in_progress":
      return "Start work";
    case "done":
      return "Mark done";
    case "cancelled":
      return "Cancel job";
    case "new":
      return "Reopen";
    default:
      return statusLabel(to);
  }
}

/** Whether a job's lines and visit can still change: not once it's done or cancelled. */
export function isOpen(status: string): boolean {
  return status === "new" || status === "scheduled" || status === "in_progress";
}

/** Whether a job's visit can be unscheduled: only before the work starts. */
export function canUnschedule(job: Pick<Job, "status" | "visit">): boolean {
  return job.status === "scheduled";
}

/** The list's filters: which statuses, whose (a technician's resource), and words in the summary or customer's name. */
export type JobFilter = { status?: JobStatus[]; technician?: string; q?: string };

/** One value of a page's query, or undefined: a repeated one is none. */
function one(value: string | string[] | undefined): string | undefined {
  return typeof value === "string" ? value : undefined;
}

/**
 * The filters a page was given (?status=new,scheduled&technician=&q=): statuses it knows, in their order, a technician
 * that's a resource's ID, q at most 200 characters; anything else is no filter.
 */
export function jobsFilter(params: {
  status?: string | string[];
  technician?: string | string[];
  q?: string | string[];
}): JobFilter {
  const raw = one(params.status)?.split(",") ?? [];
  const status = JOB_STATUSES.filter((s) => raw.includes(s));
  const technician = one(params.technician);
  const q = one(params.q)?.trim().slice(0, 200);
  return {
    ...(status.length > 0 ? { status } : {}),
    ...(technician && isTypeId(idPrefixes.resource, technician) ? { technician } : {}),
    ...(q ? { q } : {}),
  };
}

/** Whether any filter is on. */
export function filtered(filter: JobFilter): boolean {
  return filter.status !== undefined || filter.technician !== undefined || filter.q !== undefined;
}

/**
 * A page's query for the jobs: its filters, then a page's cursor, each only when it's there. With the API's path, it's
 * what to ask for; with the app's, where a page links to.
 */
export function jobsQuery(filter: JobFilter & { ids?: string[]; limit?: number }, cursor?: string): string {
  const params = new URLSearchParams();
  if (filter.status && filter.status.length > 0) {
    params.set("status", filter.status.join(","));
  }
  if (filter.technician) {
    params.set("technician", filter.technician);
  }
  if (filter.ids && filter.ids.length > 0) {
    params.set("id", filter.ids.join(","));
  }
  if (filter.q) {
    params.set("q", filter.q);
  }
  if (filter.limit !== undefined) {
    params.set("limit", String(filter.limit));
  }
  if (cursor) {
    params.set("cursor", cursor);
  }
  const query = params.toString();
  return query === "" ? "" : `?${query}`;
}

/** The API's path for a workspace's jobs, or one of them. */
export function jobsPath(workspaceId: string, jobId?: string): string {
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/jobs`;
  return jobId === undefined ? base : `${base}/${encodeURIComponent(jobId)}`;
}

/** The API's path for something of a job's: its lines, one of them, its visit, its status changes. */
export function jobPath(workspaceId: string, jobId: string, ...rest: string[]): string {
  return [jobsPath(workspaceId, jobId), ...rest.map(encodeURIComponent)].join("/");
}

/** The API's path for a workspace's customers, or one customer's places. */
export function customersPath(workspaceId: string, customerId?: string): string {
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/customers`;
  return customerId === undefined ? base : `${base}/${encodeURIComponent(customerId)}/places`;
}

/** A place's address on one line: "1 Example Way, Wilmington, DE 19801". */
export function addressLine(address: Address): string {
  const area = [address.locality, [address.region, address.postal_code].filter(Boolean).join(" ")]
    .filter(Boolean)
    .join(", ");
  return [...address.lines, address.dependent_locality, area].filter(Boolean).join(", ");
}

/** A line's quantity as people read it: "2", "1.5 hour", "3 sq ft"; each is the price's own word, left out. */
export function formatQuantity(quantity: { value: string; unit: string }): string {
  return quantity.unit === "each" ? quantity.value : `${quantity.value} ${unitLabel(quantity.unit)}`;
}

/** A job's totals as people read them, "$125.00", one per currency joined with a plus; "None" with no lines. */
export function formatTotals(totals: readonly Amount[], locale = "en-US"): string {
  return totals.length === 0 ? "None" : totals.map((t) => formatAmount(t, locale)).join(" + ");
}

/** A quantity as typed, as the API takes it: an exact decimal greater than zero, or undefined for one that isn't. */
export function quantityOf(value: string): string | undefined {
  const v = value.trim();
  return /^[0-9]{1,18}(\.[0-9]{1,12})?$/.test(v) && /[1-9]/.test(v) ? v : undefined;
}

/** What's wrong with a form's fields before asking the API, by the API's field names. */
export type FieldErrors = Record<string, string>;

/** The fields a form sent, by name, each trimmed, "" for one it didn't. */
function getter(form: { get(name: string): unknown }) {
  return (name: string) => {
    const value = form.get(name);
    return typeof value === "string" ? value.trim() : "";
  };
}

/** The body making a job (POST /jobs), or what's wrong with the form first: a line for each item chosen. */
export function newJobBody(form: {
  get(name: string): unknown;
  getAll(name: string): unknown[];
}): { body: Record<string, unknown> } | { errors: FieldErrors } {
  const get = getter(form);
  const errors: FieldErrors = {};
  const summary = get("summary");
  if (summary === "") {
    errors.summary = "Say what the job is.";
  }
  if (get("customer_id") === "") {
    errors.customer_id = "Choose who it's for.";
  }
  if (get("place_id") === "") {
    errors.place_id = "Choose where it's done.";
  }
  const items = form.getAll("item_id").filter((v): v is string => typeof v === "string" && v !== "");
  if (Object.keys(errors).length > 0) {
    return { errors };
  }
  const notes = get("notes");
  return {
    body: {
      summary,
      ...(notes ? { notes } : {}),
      customer_id: get("customer_id"),
      place_id: get("place_id"),
      ...(items.length > 0 ? { lines: items.map((item_id) => ({ item_id })) } : {}),
    },
  };
}

/** The merge patch changing a job's summary and notes to what its form holds: only what differs, cleared notes null. */
export function jobPatch(
  job: Pick<Job, "summary" | "notes">,
  fields: { summary: string; notes: string },
): { patch: Record<string, unknown> } | { errors: FieldErrors } {
  const summary = fields.summary.trim();
  const notes = fields.notes.trim();
  if (summary === "") {
    return { errors: { summary: "Say what the job is." } };
  }
  const patch: Record<string, unknown> = {};
  if (summary !== job.summary) {
    patch.summary = summary;
  }
  if (notes !== job.notes) {
    patch.notes = notes === "" ? null : notes;
  }
  return { patch };
}

/** A datetime-local value ("2027-01-05T09:00") as the API's local time, or undefined for one that isn't. */
export function localOf(value: string): string | undefined {
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(?::\d{2})?$/.test(value) || !isDate(value.slice(0, 10))) {
    return undefined;
  }
  const p = localParts(value);
  return p.hour < 24 && p.minute < 60 ? `${value.slice(0, 16)}:00` : undefined;
}

/**
 * The body booking or moving a job's visit (PUT /jobs/{id}/visit): the technician, the start local in their zone, and
 * the minutes typed, left out for the job's services' usual times. Or what's wrong with the form first.
 */
export function visitBody(
  fields: { resource_id: string; start: string; duration: string },
  zone: string,
): { body: Record<string, unknown> } | { errors: FieldErrors } {
  const errors: FieldErrors = {};
  if (fields.resource_id === "") {
    errors.resource_id = "Choose a technician.";
  }
  const start = localOf(fields.start);
  if (start === undefined) {
    errors.start_at = "Enter when it starts.";
  }
  const minutes = Number(fields.duration);
  if (fields.duration !== "" && (!Number.isInteger(minutes) || minutes < 5 || minutes > MAX_VISIT_MINUTES)) {
    errors.duration = `Enter whole minutes, from 5 to ${MAX_VISIT_MINUTES.toLocaleString("en-US")}, or leave it empty.`;
  }
  if (start === undefined || Object.keys(errors).length > 0) {
    return { errors };
  }
  return {
    body: {
      resource_id: fields.resource_id,
      start_at: { local: start, zone },
      ...(fields.duration !== "" ? { duration: minutes * 60 } : {}),
    },
  };
}

/** A visit's length, in whole minutes; null while it has no time. */
export function visitMinutes(visit: Pick<Visit, "start" | "end">): number | null {
  if (visit.start === null || visit.end === null) {
    return null;
  }
  return Math.round((Date.parse(visit.end) - Date.parse(visit.start)) / 60_000);
}

/** What a visit with no time yet reads as. */
export const NO_TIME = "No time yet";

/** A visit's times, for people, in locale: "9:00 AM – 10:30 AM", its end's day too when it's another. */
export function visitTimes(visit: Pick<Visit, "start_at" | "end_at">, locale?: string): string {
  if (visit.start_at === null) {
    return NO_TIME;
  }
  const start = formatTime(visit.start_at.local, locale);
  if (visit.end_at === null) {
    return start;
  }
  const end = formatTime(visit.end_at.local, locale);
  const days = minutesBetween(visit.start_at.local.slice(0, 10), visit.end_at.local.slice(0, 10)) / 1440;
  return days === 0 ? `${start} – ${end}` : `${start} – ${end} (+${days} d)`;
}

/** A visit on its day and its times, for people, in locale: "Tue, Jan 5, 2027, 9:00 AM – 10:30 AM". */
export function visitWhen(visit: Pick<Visit, "start_at" | "end_at">, locale?: string): string {
  if (visit.start_at === null) {
    return NO_TIME;
  }
  const p = localParts(visit.start_at.local);
  const day = new Intl.DateTimeFormat(locale, {
    weekday: "short",
    month: "short",
    day: "numeric",
    year: "numeric",
    timeZone: "UTC",
  }).format(Date.UTC(p.year, p.month - 1, p.day));
  return `${day}, ${visitTimes(visit, locale)}`;
}

/** The jobs a day's bookings are visits of, by ID, each once, in the order they're booked. */
export function visitJobIds(bookings: readonly Pick<Booking, "subject">[]): string[] {
  const ids: string[] = [];
  for (const b of bookings) {
    if (b.subject?.object === JOB_SUBJECT && !ids.includes(b.subject.id)) {
      ids.push(b.subject.id);
    }
  }
  return ids;
}

/** A list split into runs of at most size: the IDs a query can name at once. */
export function chunks<T>(list: readonly T[], size = 100): T[][] {
  const out: T[][] = [];
  for (let i = 0; i < list.length; i += size) {
    out.push(list.slice(i, i + size));
  }
  return out;
}
