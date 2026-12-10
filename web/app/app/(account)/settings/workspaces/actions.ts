"use server";

import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api, type Workspace } from "@/lib/api";
import { idempotencyHeader } from "@/lib/forms";

/**
 * Joins a workspace at the caller's verified domain (POST /workspace-joins), as a member, and goes there: one GET
 * /joinable-workspaces listed. The browser's key makes a retry the same join.
 */
export async function joinWorkspace(workspaceId: string, key: string): Promise<ActionResult> {
  const res = await api<Workspace>("POST", "/workspace-joins", { workspace_id: workspaceId }, idempotencyHeader(key));
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${res.data.slug}`);
}
