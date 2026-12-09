// How www finds the workspace a page is about. Kept free of Next.js so node --test runs it as it is.

import type { Result } from "./result";

const notFound = { message: "There's nothing here." };

/**
 * The workspace at /<slug>, from the signed-in person's own list (GET /workspaces), which a workspace's pages ask
 * for anyway, for its sidebar: no second call to find one that's in it. The list's failure is the answer as it is
 * (401, an outage); a slug that isn't in it is 404, as the API answers for someone else's workspace and for one that
 * doesn't exist alike. Only when the list goes on past its first page is a missing slug not yet known to be missing:
 * then null, to ask the API for it by its slug.
 */
export function workspaceFromList<W extends { slug: string }>(list: Result<W[]>, slug: string): Result<W> | null {
  if (!list.ok) {
    return list;
  }
  const workspace = list.data.find((w) => w.slug === slug);
  if (workspace !== undefined) {
    return { ok: true, status: list.status, data: workspace };
  }
  return list.next === undefined ? { ok: false, status: 404, error: notFound } : null;
}

/** A role in a workspace. */
export type Role = "owner" | "admin" | "member";

const ROLE_LABEL: Record<Role, string> = { owner: "Owner", admin: "Admin", member: "Member" };

/** A role as people read it ("Owner"); one www doesn't know yet as the API wrote it, rather than nothing. */
export function roleLabel(role: string): string {
  return Object.hasOwn(ROLE_LABEL, role) ? ROLE_LABEL[role as Role] : role;
}
