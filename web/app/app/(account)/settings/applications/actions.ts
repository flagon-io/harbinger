"use server";

import { refresh } from "next/cache";

import { api } from "@/lib/api";

import { type ActionResult, failure } from "../_settings/action-result";

// Your authorized apps' changes: narrowing what one may do or where, and revoking one or all of them. Each calls the
// API as whoever's signed in, and the page is drawn again from the API once something changes.

const authorized = (id: string) => `/authorized-apps/${encodeURIComponent(id)}`;

/** Revokes an app's access: every token it holds stops working at once. */
export async function revokeAuthorizedApp(id: string): Promise<ActionResult> {
  const res = await api("DELETE", authorized(id));
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Revokes every app listed, one after another, stopping at the first the API refuses. */
export async function revokeAuthorizedApps(ids: string[]): Promise<ActionResult> {
  for (const id of ids) {
    const res = await api("DELETE", authorized(id));
    if (!res.ok) {
      refresh();
      return failure(res);
    }
  }
  refresh();
  return { ok: true };
}

/**
 * Takes scopes or workspaces from an app: `scopes` are those it keeps, `workspaces` the workspaces it keeps reaching.
 * The API never widens one.
 */
export async function narrowAuthorizedApp(
  id: string,
  keep: { scopes?: string[]; workspaces?: string[] },
): Promise<ActionResult> {
  const res = await api("PATCH", authorized(id), keep);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
