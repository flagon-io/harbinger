"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";

// A workspace's apps' changes, for its owners and admins: taking the workspace from a member's authorization of an
// app. The list is drawn again from the API once something changes.

/** Takes the workspace from a member's authorization of an app: it can't act as them there from now on. */
export async function removeAppAccess(workspaceId: string, authorizedAppId: string): Promise<ActionResult> {
  const res = await api(
    "DELETE",
    `/workspaces/${encodeURIComponent(workspaceId)}/authorized-apps/${encodeURIComponent(authorizedAppId)}`,
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
