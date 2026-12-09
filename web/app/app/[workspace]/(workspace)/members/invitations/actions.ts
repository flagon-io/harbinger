"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api, type Invitation } from "@/lib/api";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";

// A workspace's invitations' changes, for its owners and admins: inviting someone by their address, sending one
// again, and revoking one. The list is drawn again from the API once something changes.

const invitations = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}/invitations`;

/**
 * Invites an address, as a role, with the browser's Idempotency-Key, so a retry is the same invitation. The API
 * answers the same whether or not the address has an account.
 */
export async function invite(workspaceId: string, form: FormData): Promise<ActionResult> {
  const res = await api<Invitation>(
    "POST",
    invitations(workspaceId),
    { email: String(form.get("email") ?? "").trim(), role: String(form.get("role") ?? "member") },
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Sends an invitation again: a new email, and 7 more days to answer it. */
export async function resend(workspaceId: string, invitationId: string, key: string): Promise<ActionResult> {
  const res = await api(
    "POST",
    `${invitations(workspaceId)}/${encodeURIComponent(invitationId)}/sends`,
    undefined,
    idempotencyHeader(key),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Revokes an invitation: its link stops working. */
export async function revoke(workspaceId: string, invitationId: string): Promise<ActionResult> {
  const res = await api("DELETE", `${invitations(workspaceId)}/${encodeURIComponent(invitationId)}`);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
