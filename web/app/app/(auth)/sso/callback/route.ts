import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import type { NextRequest } from "next/server";

import { api, apiAs, type SSOCallback } from "@/lib/api";
import { SESSION_COOKIE, sessionCookie } from "@/lib/session";
import {
  SSO_BINDING_COOKIE,
  afterCallback,
  afterFailure,
  bindingCookie,
  providerRefusal,
  readBinding,
} from "@/lib/sso";
import { keepNotice } from "@/lib/sso-start";
import { track } from "@/lib/track";

const expired =
  "Single sign-on didn't work: this sign-in expired, or was started in another browser. Start it again from here.";

// Where the identity provider sends the browser back (the redirect URI every workspace registers): with a code and
// the state, or its refusal (error). The binding the sign-in started with comes from its cookie, which is spent here
// either way. The API finishes it (POST /sso-callbacks, with the session's Authorization when there is one, which a
// test needs): a sign-in answers a new session, kept in the cookie as any sign-in's is (the one it replaces is ended,
// so they don't pile up), and goes to its workspace; an owner's test goes back to the workspace's settings, saying it
// worked. Whatever failed is said where it started (lib/sso.ts, afterFailure): the provider's refusal in our words,
// the API's in its own, which say the step.
export async function GET(request: NextRequest) {
  const query = request.nextUrl.searchParams;
  const jar = await cookies();
  const started = readBinding(jar.get(SSO_BINDING_COOKIE)?.value);
  jar.set(SSO_BINDING_COOKIE, "", bindingCookie(0));
  const error = query.get("error");
  if (error !== null) {
    await keepNotice(providerRefusal(error));
    redirect(afterFailure(started));
  }
  const code = query.get("code");
  const state = query.get("state");
  if (!started || !code || !state) {
    await keepNotice(expired);
    redirect(afterFailure(started));
  }
  const res = await api<SSOCallback>("POST", "/sso-callbacks", { state, code, binding: started.binding });
  if (!res.ok) {
    await keepNotice(res.error.message);
    redirect(afterFailure(started));
  }
  const { token, user } = res.data;
  if (!res.data.test && token) {
    const old = jar.get(SESSION_COOKIE)?.value;
    jar.set(SESSION_COOKIE, token, sessionCookie());
    if (old && old !== token) {
      // Ended with its own token: the cookie holds the new one now. Should it fail, the old session ends by itself.
      await apiAs(old, "DELETE", "/sessions/current");
    }
    await track("signed_in", { method: "sso" }, user?.id);
  }
  redirect(afterCallback(res.data));
}
