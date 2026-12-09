"use server";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api, type Workspace } from "@/lib/api";
import { idempotencyHeader } from "@/lib/forms";
import { isInvitationId } from "@/lib/invitations";
import { withReturnTo } from "@/lib/return-to";
import { track } from "@/lib/track";
import { SESSION_COOKIE, endedSessionCookie } from "@/lib/session";

// An invitation's page's actions: answering it, for the person it's for, and, for anyone else, signing in as them.

const path = (invitationId: string) => `/invitations/${encodeURIComponent(invitationId)}`;

/**
 * Goes to sign in (or sign up) and comes back here once signed in (?return_to=, which sign-in carries through every
 * way of signing in). Signed in as someone else, that session ends first: switching accounts.
 */
export async function signInFor(invitationId: string, mode: "login" | "signup"): Promise<void> {
  if (!isInvitationId(invitationId)) {
    redirect("/login");
  }
  const jar = await cookies();
  if (jar.has(SESSION_COOKIE)) {
    await api("DELETE", "/sessions/current");
    jar.set(SESSION_COOKIE, "", endedSessionCookie());
  }
  redirect(withReturnTo(mode === "signup" ? "/signup" : "/login", path(invitationId)));
}

/** Accepts: the caller joins the workspace, with the invitation's role, and goes there. */
export async function accept(invitationId: string, key: string): Promise<ActionResult> {
  const res = await api<Workspace>("POST", `${path(invitationId)}/acceptances`, undefined, idempotencyHeader(key));
  if (!res.ok) {
    return failure(res);
  }
  await track("invitation_accepted", { workspace_id: res.data.id });
  redirect(`/${res.data.slug}`);
}

/** Declines: the invitation is gone, and the workspace's owners and admins see it's no longer waiting. */
export async function decline(invitationId: string): Promise<ActionResult> {
  const res = await api("DELETE", path(invitationId));
  if (!res.ok) {
    return failure(res);
  }
  redirect("/");
}
