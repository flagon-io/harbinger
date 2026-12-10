import { cookies } from "next/headers";

import { api, type Result, type SSOSignIn } from "./api";
import { navigable } from "./authorize";
import { SSO_BINDING_COOKIE, SSO_NOTICE_COOKIE, bindingCookie, bindingValue, noticeCookie } from "./sso";

// Starting single sign-on, for each way in (the /sso form, a workspace's own link, an owner's test): the API starts
// it (POST /sso-sign-ins) and answers where the browser goes, the provider's authorization endpoint; its binding is
// kept in a cookie only the app reads, for the callback to send back. Server-side only, never an action of its own:
// each caller decides who may start what. Not kept free of Next.js, unlike lib/sso.ts.

/** What starts it: an address (its domain's workspace), a workspace's slug, or an owner's test of a workspace. */
export type SSOStart = { email: string } | { workspace_slug: string } | { test_workspace_id: string };

/**
 * Starts a sign-in through single sign-on, keeps its binding, and answers where to send the browser. For an owner's
 * test, `testSlug` is the workspace's slug, for the callback to go back to its settings. The API's failure is answered
 * as it is (404 for no single sign-on, 422 when the provider's discovery failed), for the caller to say.
 */
export async function startSSO(body: SSOStart, testSlug?: string): Promise<Result<string>> {
  const res = await api<SSOSignIn>("POST", "/sso-sign-ins", body);
  if (!res.ok) {
    return res;
  }
  if (!navigable(res.data.authorization_url)) {
    return { ok: false, status: 502, error: { message: "Something went wrong on our side. Try again in a moment." } };
  }
  (await cookies()).set(
    SSO_BINDING_COOKIE,
    bindingValue({ binding: res.data.binding, test: testSlug }),
    bindingCookie(),
  );
  return { ok: true, status: res.status, data: res.data.authorization_url };
}

/** Keeps why single sign-on failed for the page that says so, a minute at most (lib/sso.ts, SSO_NOTICE_COOKIE). */
export async function keepNotice(message: string): Promise<void> {
  (await cookies()).set(SSO_NOTICE_COOKIE, message, noticeCookie());
}

/** The notice kept for a page, when its address says something failed. */
export async function notice(): Promise<string | undefined> {
  return (await cookies()).get(SSO_NOTICE_COOKIE)?.value;
}
