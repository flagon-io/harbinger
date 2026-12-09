"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api, currentUser, toSignIn } from "@/lib/api";

// A workspace's members' changes: a role, removing someone, and handing ownership over. The API decides who may (the
// last owner is never left without a successor); the list is drawn again from it once something changes.

const member = (workspaceId: string, memberId: string) =>
  `/workspaces/${encodeURIComponent(workspaceId)}/members/${encodeURIComponent(memberId)}`;

/** Gives a member another role. */
export async function changeRole(workspaceId: string, memberId: string, role: string): Promise<ActionResult> {
  const res = await api("PATCH", member(workspaceId, memberId), { role });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Removes someone: they lose the workspace at once, and every app acting for them in it does too. */
export async function removeMember(workspaceId: string, memberId: string): Promise<ActionResult> {
  const res = await api("DELETE", member(workspaceId, memberId));
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/**
 * Hands ownership over, in the API's two steps: the member becomes an owner, then the caller an admin. If the second
 * step fails, the first stands (the workspace has two owners) and the message says so.
 */
export async function transferOwnership(workspaceId: string, memberId: string): Promise<ActionResult> {
  const user = await currentUser();
  if (!user) {
    return toSignIn();
  }
  const promoted = await api("PATCH", member(workspaceId, memberId), { role: "owner" });
  if (!promoted.ok) {
    return failure(promoted);
  }
  refresh();
  const stepped = await api("PATCH", member(workspaceId, user.id), { role: "admin" });
  if (!stepped.ok) {
    const res = failure(stepped);
    return { ...res, message: `They're an owner now, but you still are too: ${res.message}` };
  }
  return { ok: true };
}
