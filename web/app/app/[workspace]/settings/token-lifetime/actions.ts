"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api, type Workspace } from "@/lib/api";

/**
 * Sets the workspace's maximum token lifetime, in days, or lifts it (null): its owners alone, which the API decides.
 * Tokens past it are refused in the workspace from the next request on, and work again once it's lifted.
 */
export async function setMaxTokenLifetime(workspaceId: string, days: number | null): Promise<ActionResult> {
  const res = await api<Workspace>("PATCH", `/workspaces/${encodeURIComponent(workspaceId)}`, {
    max_token_lifetime_days: days,
  });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
