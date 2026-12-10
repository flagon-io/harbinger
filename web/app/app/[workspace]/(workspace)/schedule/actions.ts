"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";
import {
  BOOKED,
  type Booking,
  bookingFieldsOf,
  bookingsPath,
  type Calendar,
  newBookingBody,
  newResourceBody,
  type Resource,
  resourceFieldsOf,
  resourcesPath,
} from "@/lib/schedule";

// A workspace's schedule's changes: booking time, moving and cancelling bookings, and adding, changing and deleting the
// resources booked. Every member may, for now; the API decides. The page is drawn again from it once something
// changes.

/** What a change to something someone else changed first answers (412): theirs isn't lost unseen. */
const STALE = "It changed since you opened it: reload to see the latest, then make your change again.";

/** A change is a merge patch: what's left out stays as it is, and null clears. */
const MERGE_PATCH = { "Content-Type": "application/merge-patch+json" };

/** A failed call to change something, with the words for a conflict and a stale version. */
function refused(res: Parameters<typeof failure>[0]): ActionResult & { ok: false } {
  if (res.status === 409) {
    return { ...failure(res), message: `${BOOKED}. ${res.error.message}` };
  }
  return res.status === 412 ? { ok: false, message: STALE, requestId: res.requestId } : failure(res);
}

/**
 * Books time on a resource, with the browser's Idempotency-Key, so a retry is the same booking: from its start, local
 * in the zone the form sent, for its minutes. One that isn't a time, or a length, is answered on its field first.
 */
export async function createBooking(workspaceId: string, form: FormData): Promise<ActionResult> {
  const zone = form.get("zone");
  const made = newBookingBody(bookingFieldsOf(form), typeof zone === "string" ? zone : "");
  if ("errors" in made) {
    return { ok: false, message: "Check the fields marked.", errors: made.errors };
  }
  const res = await api<Booking>(
    "POST",
    bookingsPath(workspaceId),
    made.body,
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return refused(res);
  }
  refresh();
  return { ok: true };
}

/**
 * Moves a booking to another time or resource, keeping its length, made against the version it was seen at
 * (If-Match). Time someone else has booked since is refused, and nothing moves.
 */
export async function moveBooking(
  workspaceId: string,
  bookingId: string,
  version: number,
  patch: Record<string, unknown>,
): Promise<ActionResult> {
  const res = await api<Booking>("PATCH", bookingsPath(workspaceId, bookingId), patch, {
    ...MERGE_PATCH,
    "If-Match": `"${version}"`,
  });
  if (!res.ok) {
    return refused(res);
  }
  refresh();
  return { ok: true };
}

/** Cancels a booking: the time is free again. */
export async function cancelBooking(workspaceId: string, bookingId: string, version: number): Promise<ActionResult> {
  const res = await api("DELETE", bookingsPath(workspaceId, bookingId), undefined, { "If-Match": `"${version}"` });
  if (!res.ok) {
    return refused(res);
  }
  refresh();
  return { ok: true };
}

/**
 * Adds a resource, with the browser's Idempotency-Key, so a retry is the same one, then goes to its page. A member's,
 * with no name typed, takes the member's (memberName, which the form knows).
 */
export async function createResource(slug: string, workspaceId: string, form: FormData): Promise<ActionResult> {
  const memberName = form.get("member_name");
  const made = newResourceBody(resourceFieldsOf(form), typeof memberName === "string" ? memberName : undefined);
  if ("errors" in made) {
    return { ok: false, message: "Check the fields marked.", errors: made.errors };
  }
  const res = await api<Resource>(
    "POST",
    resourcesPath(workspaceId),
    made.body,
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/schedule/resources/${res.data.id}`);
}

/**
 * Changes a resource: only what changed, as a merge patch, made against the version the form was opened on
 * (If-Match), so a change someone made since is never written over unseen.
 */
export async function updateResource(
  workspaceId: string,
  resourceId: string,
  version: number,
  patch: Record<string, unknown>,
): Promise<ActionResult> {
  const res = await api<Resource>("PATCH", resourcesPath(workspaceId, resourceId), patch, {
    ...MERGE_PATCH,
    "If-Match": `"${version}"`,
  });
  if (!res.ok) {
    return res.status === 412 ? { ok: false, message: STALE, requestId: res.requestId } : failure(res);
  }
  refresh();
  return { ok: true };
}

/** Changes a resource's whole calendar (a date closed, or opened again), against the version it was seen at. */
export async function setResourceCalendar(
  workspaceId: string,
  resourceId: string,
  version: number,
  calendar: Calendar,
): Promise<ActionResult> {
  return updateResource(workspaceId, resourceId, version, { calendar });
}

/** Offers a resource for booking, or stops: its bookings stay. */
export async function setResourceActive(
  workspaceId: string,
  resourceId: string,
  active: boolean,
): Promise<ActionResult> {
  const res = await api<Resource>("PATCH", resourcesPath(workspaceId, resourceId), { active }, MERGE_PATCH);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Deletes a resource with no bookings to come: one with some is refused, and says so. Back to the list. */
export async function deleteResource(slug: string, workspaceId: string, resourceId: string): Promise<ActionResult> {
  const res = await api("DELETE", resourcesPath(workspaceId, resourceId));
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/schedule/resources`);
}
