"use server";

import { redirect } from "next/navigation";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

import { api } from "@/lib/api";
import { navigable } from "@/lib/authorize";
import type { DecisionBody } from "@/lib/consent";
import { signedOut } from "@/lib/result";
import { withReturnTo } from "@/lib/return-to";
import { SESSION_REFUSED_PATH, fieldErrors } from "@/lib/session";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";

/** Where to send the browser with the person's answer, or what went wrong: stepUp when it needs a recent sign-in. */
export type DecideResult = { ok: true; redirectTo: string } | (ActionResult & { ok: false });

/**
 * Approves or denies one of the person's authorization requests (POST /authorization-requests/{id}/decisions), and
 * answers where the browser goes: the client's redirect URI, with a code or the refusal. The page navigates there
 * itself, since a form's redirect to another origin is blocked by form-action 'self'. Approving something powerful
 * from a session that isn't recent answers stepUp, for the page to confirm it's them and decide again; the request is
 * kept meanwhile. A session the API refused goes to sign in, and comes back to the authorization page (returnTo),
 * which asks afresh.
 */
export async function decide(id: string, body: DecisionBody, returnTo: string): Promise<DecideResult> {
  if (!isTypeId(idPrefixes.authorizationRequest, id)) {
    return { ok: false, message: "There's no such authorization request. Start again from the app." };
  }
  const sent: DecisionBody =
    body.decision === "approve"
      ? {
          decision: "approve",
          workspace_mode: body.workspace_mode === "all" ? "all" : "selected",
          ...(body.workspace_mode === "all" ? {} : { workspaces: (body.workspaces ?? []).map(String) }),
        }
      : { decision: "deny" };
  const res = await api<{ redirect_to: string }>("POST", `/authorization-requests/${id}/decisions`, sent);
  if (signedOut(res)) {
    redirect(withReturnTo(SESSION_REFUSED_PATH, returnTo));
  }
  if (!res.ok) {
    return {
      ok: false,
      message: res.error.message,
      requestId: res.requestId,
      errors: fieldErrors(res.error),
      ...(res.stepUp ? { stepUp: true as const } : {}),
    };
  }
  if (!navigable(res.data.redirect_to)) {
    return { ok: false, message: "Something went wrong on our side. Try again in a moment." };
  }
  return { ok: true, redirectTo: res.data.redirect_to };
}
