"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { catalogPath, type Item } from "@/lib/catalog";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";
import {
  ALREADY_BOOKED,
  type Customer,
  customersPath,
  type Job,
  jobPath,
  jobsPath,
  type JobStatus,
  newJobBody,
  type Place,
  quantityOf,
} from "@/lib/jobs";

// The Field service app's changes to a workspace's jobs: making one, changing its details and lines, booking, moving and
// unscheduling its visit, moving it along by status, and deleting it. Every member may, for now; the API decides.
// Every change to a job is made against the version it was seen at (If-Match), so someone else's change since is never
// written over unseen. The page is drawn again from the API once something changes.

/** What a change to a job someone else changed first answers (412): theirs isn't lost unseen. */
const STALE = "This job changed since you opened it: reload to see the latest, then make your change again.";

/** A change is a merge patch: what's left out stays as it is, and null clears. */
const MERGE_PATCH = { "Content-Type": "application/merge-patch+json" };

/** The header making a change against the version it was seen at. */
const ifMatch = (version: number) => ({ "If-Match": `"${version}"` });

/** A failed change to a job, with the words for a stale version, and for a technician booked then (409). */
function refused(res: Parameters<typeof failure>[0]): ActionResult & { ok: false } {
  if (res.status === 412) {
    return { ok: false, message: STALE, requestId: res.requestId };
  }
  if (res.status === 409 && /already booked/i.test(res.error.message)) {
    return { ...failure(res), message: `${ALREADY_BOOKED}. ${res.error.message}` };
  }
  return failure(res);
}

/** A change's answer: the page drawn again when it's done, or what went wrong. */
function settled(res: Parameters<typeof failure>[0] | { ok: true }): ActionResult {
  if (!res.ok) {
    return refused(res);
  }
  refresh();
  return { ok: true };
}

/** What a new job's form offers: the workspace's customers and its catalog's active items, the first 100 of each. */
export async function jobChoices(
  workspaceId: string,
): Promise<{ ok: true; customers: Customer[]; items: Item[] } | (ActionResult & { ok: false })> {
  const [customers, items] = await Promise.all([
    api<Customer[]>("GET", `${customersPath(workspaceId)}?limit=100`),
    api<Item[]>("GET", `${catalogPath(workspaceId)}?active=true&limit=100`),
  ]);
  if (!customers.ok) {
    return failure(customers);
  }
  if (!items.ok) {
    return failure(items);
  }
  return { ok: true, customers: customers.data, items: items.data };
}

/** A customer's places, the first 100, for a new job's form to offer once the customer's chosen. */
export async function customerPlaces(
  workspaceId: string,
  customerId: string,
): Promise<{ ok: true; places: Place[] } | (ActionResult & { ok: false })> {
  const res = await api<Place[]>("GET", `${customersPath(workspaceId, customerId)}?limit=100`);
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, places: res.data };
}

/**
 * Makes a job, with the browser's Idempotency-Key, so a retry is the same job, then goes to its page: for a customer,
 * at one of its places, with a line for each item chosen. What's missing is answered on its field before asking.
 */
export async function createJob(slug: string, workspaceId: string, form: FormData): Promise<ActionResult> {
  const made = newJobBody(form);
  if ("errors" in made) {
    return { ok: false, message: "Check the fields marked.", errors: made.errors };
  }
  const res = await api<Job>("POST", jobsPath(workspaceId), made.body, idempotencyHeader(form.get(IDEMPOTENCY_FIELD)));
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/jobs/${res.data.id}`);
}

/** Changes a job's summary or notes: only what changed, as a merge patch. */
export async function updateJob(
  workspaceId: string,
  jobId: string,
  version: number,
  patch: Record<string, unknown>,
): Promise<ActionResult> {
  return settled(await api<Job>("PATCH", jobsPath(workspaceId, jobId), patch, { ...MERGE_PATCH, ...ifMatch(version) }));
}

/** Adds a catalog item to a job, at its price now, as many as typed (1 when it's left empty). */
export async function addLine(
  workspaceId: string,
  jobId: string,
  version: number,
  form: FormData,
): Promise<ActionResult> {
  const item = form.get("item_id");
  const typed = form.get("quantity");
  const raw = typeof typed === "string" ? typed.trim() : "";
  const quantity = raw === "" ? undefined : quantityOf(raw);
  const errors: Record<string, string> = {};
  if (typeof item !== "string" || item === "") {
    errors.item_id = "Choose an item.";
  }
  if (raw !== "" && quantity === undefined) {
    errors.quantity = "Enter how many, more than zero, such as 1 or 2.5.";
  }
  if (Object.keys(errors).length > 0) {
    return { ok: false, message: "Check the fields marked.", errors };
  }
  return settled(
    await api<Job>(
      "POST",
      jobPath(workspaceId, jobId, "lines"),
      { item_id: item, ...(quantity ? { quantity } : {}) },
      { ...ifMatch(version), ...idempotencyHeader(form.get(IDEMPOTENCY_FIELD)) },
    ),
  );
}

/** Sets how many of a line's item the job sells; its price stays the one it was added at. */
export async function setLineQuantity(
  workspaceId: string,
  jobId: string,
  version: number,
  lineId: string,
  typed: string,
): Promise<ActionResult> {
  const quantity = quantityOf(typed);
  if (quantity === undefined) {
    return {
      ok: false,
      message: "Check the fields marked.",
      errors: { quantity: "Enter how many, more than zero, such as 1 or 2.5." },
    };
  }
  return settled(
    await api<Job>(
      "PATCH",
      jobPath(workspaceId, jobId, "lines", lineId),
      { quantity },
      {
        ...MERGE_PATCH,
        ...ifMatch(version),
      },
    ),
  );
}

/** Takes a line off a job. */
export async function removeLine(
  workspaceId: string,
  jobId: string,
  version: number,
  lineId: string,
): Promise<ActionResult> {
  return settled(await api("DELETE", jobPath(workspaceId, jobId, "lines", lineId), undefined, ifMatch(version)));
}

/**
 * Books a job's visit with a technician, or moves the one it has: the body lib/jobs.ts's visitBody makes. A time the
 * technician is already booked for is refused, and says so; nothing changes.
 */
export async function scheduleVisit(
  workspaceId: string,
  jobId: string,
  version: number,
  body: Record<string, unknown>,
): Promise<ActionResult> {
  return settled(await api<Job>("PUT", jobPath(workspaceId, jobId, "visit"), body, ifMatch(version)));
}

/** Cancels a job's visit and unassigns its technician: a scheduled job is new again. */
export async function unscheduleVisit(workspaceId: string, jobId: string, version: number): Promise<ActionResult> {
  return settled(await api("DELETE", jobPath(workspaceId, jobId, "visit"), undefined, ifMatch(version)));
}

/** Moves a job along: started, done, cancelled (freeing its technician's time), or reopened. */
export async function changeStatus(
  workspaceId: string,
  jobId: string,
  version: number,
  status: JobStatus,
): Promise<ActionResult> {
  return settled(await api<Job>("POST", jobPath(workspaceId, jobId, "status-changes"), { status }, ifMatch(version)));
}

/** Deletes a job, cancelling its visit. Back to the list. */
export async function deleteJob(
  slug: string,
  workspaceId: string,
  jobId: string,
  version: number,
): Promise<ActionResult> {
  const res = await api("DELETE", jobsPath(workspaceId, jobId), undefined, ifMatch(version));
  if (!res.ok) {
    return refused(res);
  }
  redirect(`/${slug}/jobs`);
}
