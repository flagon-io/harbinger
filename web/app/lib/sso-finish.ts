import { cookies } from "next/headers";

import { api, apiAs, type SSOCallback } from "./api";
import { SESSION_COOKIE, sessionCookie } from "./session";
import {
  type BindingCookie,
  SSO_BINDING_COOKIE,
  SSO_EXPIRED,
  afterCallback,
  afterFailure,
  bindingCookie,
  readBinding,
} from "./sso";
import { keepNotice } from "./sso-start";
import { track } from "./track";

// Finishing single sign-on, for each way back from the provider: OpenID Connect's redirect (/sso/callback, with a
// code) and SAML's post (/sso/saml/finish, with its response). The binding the sign-in started with comes from its
// cookie, spent either way. The API finishes it (POST /sso-callbacks, with the session's Authorization when there is
// one, which a test needs): a sign-in answers a new session, kept in the cookie as any sign-in's is (the one it
// replaces is ended, so they don't pile up), and goes to its workspace; an owner's test goes back to the workspace's
// settings, saying it worked. Whatever failed is said where it started (lib/sso.ts, afterFailure). Each answers where
// the browser goes next, for the route to send it there. Not kept free of Next.js, unlike lib/sso.ts.

/** The sign-in this browser started, from its binding's cookie, which is cleared: a binding finishes once. */
export async function spendBinding(): Promise<BindingCookie | null> {
  const jar = await cookies();
  const started = readBinding(jar.get(SSO_BINDING_COOKIE)?.value);
  jar.set(SSO_BINDING_COOKIE, "", bindingCookie(0));
  return started;
}

/** Keeps why it failed for the page that says so, and answers that page. */
export async function failSignIn(started: BindingCookie | null, message: string): Promise<string> {
  await keepNotice(message);
  return afterFailure(started);
}

/** What the provider sent back besides the state: OpenID Connect's code, or SAML's response. */
export type ProviderAnswer = { code: string } | { saml_response: string };

/** Finishes the sign-in this browser started with what the provider sent back, and answers where to go next. */
export async function finishSignIn(
  started: BindingCookie | null,
  state: string,
  answer: ProviderAnswer,
): Promise<string> {
  if (!started) {
    return failSignIn(started, SSO_EXPIRED);
  }
  const res = await api<SSOCallback>("POST", "/sso-callbacks", { state, ...answer, binding: started.binding });
  if (!res.ok) {
    return failSignIn(started, res.error.message);
  }
  const { token, user } = res.data;
  if (!res.data.test && token) {
    const jar = await cookies();
    const old = jar.get(SESSION_COOKIE)?.value;
    jar.set(SESSION_COOKIE, token, sessionCookie());
    if (old && old !== token) {
      // Ended with its own token: the cookie holds the new one now. Should it fail, the old session ends by itself.
      await apiAs(old, "DELETE", "/sessions/current");
    }
    await track("signed_in", { method: "sso" }, user?.id);
  }
  return afterCallback(res.data);
}
