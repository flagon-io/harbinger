"use server";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api, apiAs, type Session } from "@/lib/api";
import { SESSION_COOKIE, sessionCookie } from "@/lib/session";
import { isSlug, securityPath } from "@/lib/sso";

/**
 * Recovers an owner's way into a workspace that requires single sign-on, should its provider fail: one of their
 * recovery codes, from a session signed in by password or emailed code, trades for a session that reaches the
 * workspace for an hour (POST /sso-recovery-sessions), enough to fix single sign-on or stop requiring it. The new
 * session takes the old one's place, in the cookie and at the API, and the browser goes to the workspace's
 * Authentication security page. A code that doesn't work, or a session that can't use one, is the API's to say.
 */
export async function recoverWithCode(workspaceId: string, slug: string, code: string): Promise<ActionResult> {
  const res = await api<Session>("POST", "/sso-recovery-sessions", { workspace_id: workspaceId, code: code.trim() });
  if (!res.ok) {
    return failure(res);
  }
  const jar = await cookies();
  const old = jar.get(SESSION_COOKIE)?.value;
  jar.set(SESSION_COOKIE, res.data.token, sessionCookie());
  if (old && old !== res.data.token) {
    // Ended with its own token: the cookie holds the new one now. Should it fail, the old session ends by itself.
    await apiAs(old, "DELETE", "/sessions/current");
  }
  redirect(isSlug(slug) ? securityPath(slug) : "/");
}
