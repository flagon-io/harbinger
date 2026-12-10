"use server";

import { refresh } from "next/cache";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";

import { failure, type ActionResult } from "@/lib/action-result";
import {
  actionBody,
  actionRequest,
  confirmationHeader,
  confirmationHeaderName,
  confirmationRequest,
  type ActionArgs,
  type ActionKind,
} from "@/lib/actions";
import { api, apiAs } from "@/lib/api";
import { endedSessionCookie, SIGN_IN_PATH, sessionCookie, sessionCookieName } from "@/lib/session";
import type { Challenge, NewOperatorSession } from "@/lib/types";

// The console's steps that change something. Signing in takes the operator's key alone; every action takes it again,
// bound to that action: the browser names the action by its kind and its arguments, and the request is built here
// (lib/actions.ts), so the browser never chooses a path or a body of its own.

type Started = (ActionResult & { ok: false }) | { ok: true; id: string; options: Record<string, unknown> };

/** Starts signing in: a challenge for any key of this install's, for navigator.credentials.get(). */
export async function startSignIn(): Promise<Started> {
  const res = await apiAs<Challenge>(undefined, "POST", "/operator-sessions/challenges");
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, id: res.data.id, options: res.data.options };
}

/**
 * Signs in with the key's answer to the challenge: the operator session's token goes into the console's own cookie,
 * ending when the session does, and nowhere else.
 */
export async function finishSignIn(challengeId: string, credential: Record<string, unknown>): Promise<ActionResult> {
  const res = await apiAs<NewOperatorSession>(undefined, "POST", "/operator-sessions", {
    challenge_id: challengeId,
    credential,
  });
  if (!res.ok) {
    return failure(res);
  }
  const name = sessionCookieName(process.env);
  (await cookies()).set(name, res.data.token, sessionCookie(name, res.data.expires_at));
  return { ok: true };
}

/** Signs out: the API ends the operator session, and its cookie goes. The operator's product session is untouched. */
export async function signOut(): Promise<void> {
  await api("DELETE", "/operator-sessions/current");
  const name = sessionCookieName(process.env);
  (await cookies()).delete({ name, ...endedSessionCookie(name) });
  redirect(SIGN_IN_PATH);
}

/** Asks the API for the operator's key over one action: what navigator.credentials.get() takes, for two minutes. */
export async function startConfirmation(kind: ActionKind, args: ActionArgs): Promise<Started> {
  const request = actionRequest(kind, args);
  if ("error" in request) {
    return { ok: false, message: request.error, errors: { reason: request.error } };
  }
  const res = await api<Challenge>("POST", "/operator/confirmations", confirmationRequest(request));
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, id: res.data.id, options: res.data.options };
}

/**
 * Takes the action, with the key's answer to its confirmation in Harbinger-Confirmation, its body exactly what the
 * confirmation named. A 401 asking for the key again comes back as confirm, for the page to ask again.
 */
export async function performAction(
  kind: ActionKind,
  args: ActionArgs,
  confirmationId: string,
  credential: Record<string, unknown>,
): Promise<ActionResult> {
  const request = actionRequest(kind, args);
  if ("error" in request) {
    return { ok: false, message: request.error, errors: { reason: request.error } };
  }
  const res = await api(request.method, request.path, actionBody(request), {
    [confirmationHeaderName]: confirmationHeader(confirmationId, credential),
  });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
