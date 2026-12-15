"use server";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import type { FilterNode } from "@/lib/filters";
import { idempotencyHeader } from "@/lib/forms";
import { type ObjectDef, displayValue } from "@/lib/objects";
import {
  type ListParams,
  type OwnerKind,
  type View,
  type ViewDefinition,
  FIRST_PAGE,
  createBody,
  etagOf,
  listPathOf,
  pageOf,
  paramsOf,
  valueOf,
  viewChangeMessage,
  viewRecordsPath,
} from "@/lib/views";

import type { ListPage, ListRecord } from "./list-page";

// An object's list and its saved views, for the list's controls: running the filter they build through the list's
// QUERY (by POST with the override, which every client can send), following its pages as the API names them, and
// keeping views (services/search). Each is the API's to allow or refuse, as the person asking.

const views = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}/views`;

function settled(res: Awaited<ReturnType<typeof api<ListRecord[]>>>): ListPage {
  if (!res.ok) {
    const f = failure(res);
    return { ok: false, status: res.status, message: f.message, requestId: f.requestId, errors: f.errors };
  }
  return { ok: true, records: res.data ?? [], next: res.next, total: res.total };
}

/**
 * The first page of an object's records matching a filter, sorted, and narrowed by the list's own parameters when
 * it's given any: its list's QUERY, as the person asking. The answer names the stored query's next page, so the filter
 * never lands in a URL.
 */
export async function queryList(
  workspaceId: string,
  object: string,
  query: { filter: FilterNode; sort?: string; time_zone?: string },
  params: ListParams = {},
): Promise<ListPage> {
  const path = listPathOf(workspaceId, object);
  if (!path) {
    return { ok: false, status: 404, message: "This object's list can't be filtered here yet." };
  }
  return settled(
    await api<ListRecord[]>("POST", `${path}${FIRST_PAGE}${paramsOf(params)}`, query, {
      "X-HTTP-Method-Override": "QUERY",
    }),
  );
}

/** A view's first page: the view run as the person opening it (GET .../views/{viewId}/records). */
export async function runView(workspaceId: string, viewId: string): Promise<ListPage> {
  return settled(await api<ListRecord[]>("GET", `${viewRecordsPath(workspaceId, viewId)}${FIRST_PAGE}`));
}

/** The next page, at the URL the last one's Link named: the list's own, or a view's records', and nowhere else. */
export async function nextListPage(
  workspaceId: string,
  object: string,
  next: string,
  viewId?: string,
): Promise<ListPage> {
  const list = listPathOf(workspaceId, object);
  const path =
    (list && pageOf(next, list)) ?? (viewId ? pageOf(next, viewRecordsPath(workspaceId, viewId)) : undefined);
  if (!path) {
    return { ok: false, status: 400, message: "That page isn't this list's." };
  }
  return settled(await api<ListRecord[]>("GET", path));
}

/** What a change to a view came to: the view as it is now, or what went wrong. */
export type ViewResult = { ok: true; view: View } | (ActionResult & { ok: false; status?: number });

function viewFailure(res: Awaited<ReturnType<typeof api<View>>> & { ok: false }): ViewResult {
  const f = failure(res);
  return { ...f, status: res.status, message: viewChangeMessage(res.status, f.message) };
}

/** Saves a new view, with an Idempotency-Key from the browser so a retry never makes two. */
export async function createView(
  workspaceId: string,
  object: string,
  name: string,
  owner: { kind: OwnerKind; teamId?: string },
  definition: ViewDefinition,
  key: string,
): Promise<ViewResult> {
  const res = await api<View>(
    "POST",
    views(workspaceId),
    createBody(object, name, owner, definition),
    idempotencyHeader(key),
  );
  return res.ok ? { ok: true, view: res.data } : viewFailure(res);
}

/**
 * Changes a view, its name or definition, only if it's still the version the page has (If-Match): someone else's
 * change since is 412, said as such.
 */
export async function updateView(
  workspaceId: string,
  viewId: string,
  version: number,
  patch: { name?: string; definition?: ViewDefinition },
): Promise<ViewResult> {
  const res = await api<View>("PATCH", `${views(workspaceId)}/${encodeURIComponent(viewId)}`, patch, {
    "Content-Type": "application/merge-patch+json",
    "If-Match": etagOf(version),
  });
  return res.ok ? { ok: true, view: res.data } : viewFailure(res);
}

/** Copies a view the person sees into one of their own, named as they say. */
export async function copyView(workspaceId: string, viewId: string, name: string, key: string): Promise<ViewResult> {
  const res = await api<View>(
    "POST",
    `${views(workspaceId)}/${encodeURIComponent(viewId)}/copies`,
    { name: name.trim() },
    idempotencyHeader(key),
  );
  return res.ok ? { ok: true, view: res.data } : viewFailure(res);
}

/** Deletes a view: kept as a tombstone in its changes feed; one already gone is done too. */
export async function deleteView(workspaceId: string, viewId: string): Promise<ActionResult> {
  const res = await api("DELETE", `${views(workspaceId)}/${encodeURIComponent(viewId)}`);
  return res.ok ? { ok: true } : failure(res);
}

/**
 * The records a reference field can point at, for its condition's choices: the first hundred in its list's own order
 * (a workspace's own object's newest, customers by name), each by its name, wherever its list puts it. An object
 * whose list isn't here takes an ID.
 */
export async function referenceChoices(
  workspaceId: string,
  object: string,
): Promise<{ id: string; label: string }[] | undefined> {
  const path = listPathOf(workspaceId, object);
  if (!path) {
    return undefined;
  }
  const [def, records] = await Promise.all([
    api<ObjectDef>("GET", `/workspaces/${encodeURIComponent(workspaceId)}/objects/${encodeURIComponent(object)}`),
    api<ListRecord[]>("GET", `${path}?limit=100`),
  ]);
  if (!def.ok || !records.ok) {
    return undefined;
  }
  const named = def.data.fields.find((f) => f.key === def.data.display_field);
  return records.data.map((r) => ({
    id: r.id,
    label:
      displayValue(named, valueOf(r, def.data.display_field)) || (typeof r.number === "string" && r.number) || r.id,
  }));
}
