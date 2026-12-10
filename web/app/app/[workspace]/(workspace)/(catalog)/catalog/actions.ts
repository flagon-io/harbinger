"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { catalogPath, fieldsOf, type Item, newItemBody } from "@/lib/catalog";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";

// A workspace's catalog's changes: adding an item, changing it, offering it or not, and deleting it. Every member may,
// for now; the API decides. The page is drawn again from it once something changes.

/** What a change to an item someone else changed first answers (412): theirs isn't lost unseen. */
const STALE = "This item changed since you opened it: reload to see the latest, then make your change again.";

/** A change is a merge patch: what's left out stays as it is, and null clears. */
const MERGE_PATCH = { "Content-Type": "application/merge-patch+json" };

/**
 * Adds an item, with the browser's Idempotency-Key, so a retry is the same item, then goes to its page. Its price is
 * typed in major units and sent in minor units; one that isn't a price is answered on its field before asking.
 */
export async function createItem(slug: string, workspaceId: string, form: FormData): Promise<ActionResult> {
  const made = newItemBody(fieldsOf(form));
  if ("errors" in made) {
    return { ok: false, message: "Check the fields marked.", errors: made.errors };
  }
  const res = await api<Item>(
    "POST",
    catalogPath(workspaceId),
    made.body,
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/catalog/${res.data.id}`);
}

/**
 * Changes an item: only what changed, as a merge patch, made against the version the form was opened on (If-Match),
 * so a change someone made since is never written over unseen.
 */
export async function updateItem(
  workspaceId: string,
  itemId: string,
  version: number,
  patch: Record<string, unknown>,
): Promise<ActionResult> {
  const res = await api<Item>("PATCH", catalogPath(workspaceId, itemId), patch, {
    ...MERGE_PATCH,
    "If-Match": `"${version}"`,
  });
  if (!res.ok) {
    return res.status === 412 ? { ok: false, message: STALE, requestId: res.requestId } : failure(res);
  }
  refresh();
  return { ok: true };
}

/** Offers an item for new work, or stops offering it: what used it keeps it. */
export async function setItemActive(workspaceId: string, itemId: string, active: boolean): Promise<ActionResult> {
  const res = await api<Item>("PATCH", catalogPath(workspaceId, itemId), { active }, MERGE_PATCH);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Deletes an item from the catalog. Back to the list. */
export async function deleteItem(slug: string, workspaceId: string, itemId: string): Promise<ActionResult> {
  const res = await api("DELETE", catalogPath(workspaceId, itemId));
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/catalog`);
}
