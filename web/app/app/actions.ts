"use server";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";

import { isSignUp } from "@/lib/account";
import { api, apiAs, paymentMethodSetup, type Session, type Workspace } from "@/lib/api";
import { IDEMPOTENCY_FIELD, formValues, idempotencyHeader } from "@/lib/forms";
import { RETURN_TO, safeReturnTo, withReturnTo } from "@/lib/return-to";
import {
  SESSION_COOKIE,
  SESSION_REFUSED_PATH,
  endedSessionCookie,
  fieldErrors,
  landing,
  sessionCookie,
} from "@/lib/session";
import { track } from "@/lib/track";
import { singleWorkspace } from "@/lib/workspace-mode";

// The forms' server side: each calls the API and answers the form, or redirects once it's done. A failed submit
// answers with what was typed (values), so nobody types it twice; a password is never sent back.

export type FormState = {
  message?: string;
  errors?: Record<string, string>;
  values?: Record<string, string>;
  email?: string;
  step?: "email" | "code";
};

/** Sends a sign-in code. The API answers the same whether or not the address has an account. */
export async function sendCode(_: FormState, form: FormData): Promise<FormState> {
  const values = formValues(form, "email");
  const { email } = values;
  const res = await api("POST", "/sign-in-codes", { email });
  if (!res.ok) {
    return { step: "email", email, values, message: res.error.message, errors: fieldErrors(res.error) };
  }
  return { step: "code", email };
}

/** Signs up: the API emails a code, and the account exists once it's traded (signInWithCode). */
export async function signUp(_: FormState, form: FormData): Promise<FormState> {
  const values = formValues(form, "email", "name");
  const { email, name } = values;
  const password = String(form.get("password") ?? "");
  const res = await api("POST", "/sign-ups", { email, password, name }, idempotencyHeader(form.get(IDEMPOTENCY_FIELD)));
  if (!res.ok) {
    return { step: "email", email, values, message: res.error.message, errors: fieldErrors(res.error) };
  }
  return { step: "code", email };
}

/** Signs in with a password. */
export async function signInWithPassword(_: FormState, form: FormData): Promise<FormState> {
  const { email } = formValues(form, "email");
  const password = String(form.get("password") ?? "");
  return startSession({ email, password }, form.get(RETURN_TO));
}

/**
 * Trades an emailed code for a session; a sign-up's code makes the account. The code step says whether it's the sign-up
 * form's (intent), for analytics alone: signed_up rather than signed_in.
 */
export async function signInWithCode(_: FormState, form: FormData): Promise<FormState> {
  const { email, code } = formValues(form, "email", "code");
  return startSession({ email, code }, form.get(RETURN_TO), form.get("intent") === "signup");
}

/**
 * Starts a session, kept in the cookie, and goes back to the page that sent them to sign in (returnTo, a path on the
 * app, checked again here: the form's field is the browser's to change), or else where they land (landing): making
 * their first workspace, their only one, or choosing among several. fromSignUp says it's the sign-up form's code, for
 * analytics.
 */
async function startSession(
  body: { email: string; password?: string; code?: string },
  returnTo: unknown,
  fromSignUp = false,
): Promise<FormState> {
  const res = await api<Session>("POST", "/sessions", body);
  if (!res.ok) {
    // The code isn't handed back: a wrong one is no use, and one that worked has been spent.
    return {
      email: body.email,
      values: { email: body.email },
      message: res.error.message,
      errors: fieldErrors(res.error),
    };
  }
  (await cookies()).set(SESSION_COOKIE, res.data.token, sessionCookie());
  const { user } = res.data;
  await track(
    isSignUp(fromSignUp, user.created_at) ? "signed_up" : "signed_in",
    { method: body.password === undefined ? "code" : "password" },
    user.id,
  );
  const back = safeReturnTo(returnTo);
  if (back) {
    redirect(back);
  }
  // Straight to where they land, asked with the new session: a redirect to / would be followed on the server, and
  // leave / in the address bar over their workspace. Should the list fail, home decides instead.
  const workspaces = await apiAs<Workspace[]>(res.data.token, "GET", "/workspaces?limit=100");
  redirect(workspaces.ok ? landing(workspaces.data, singleWorkspace()) : "/");
}

/**
 * Ends the session, at the API and in the browser, and goes to sign in: to come back to returnTo afterwards, when it's
 * a path on the app (the authorization page's "not you?").
 */
export async function signOut(returnTo?: string): Promise<void> {
  await api("DELETE", "/sessions/current");
  (await cookies()).set(SESSION_COOKIE, "", endedSessionCookie());
  redirect(withReturnTo("/login", returnTo));
}

/**
 * Makes a workspace, its maker its owner, on the plan chosen where the install bills (none sent where it doesn't), and
 * goes on to its one optional step, what it'll be used for (/new/<slug>). On a plan that needs a payment method, it goes on to the provider's hosted page to add one, coming back
 * to the workspace, which waits for the provider's word (its plan pending) until the card is on file. Should the page
 * fail to open, the workspace is made all the same: it lands there, pending, and says how to add a card.
 */
export async function createWorkspace(_: FormState, form: FormData): Promise<FormState> {
  const values = formValues(form, "name", "slug", "plan");
  const { plan, ...body } = values;
  const res = await api<Workspace>(
    "POST",
    "/workspaces",
    plan ? { ...body, plan } : body,
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (res.status === 401) {
    redirect(SESSION_REFUSED_PATH);
  }
  if (!res.ok) {
    return { values, message: res.error.message, errors: fieldErrors(res.error) };
  }
  await track("workspace_created", { workspace_id: res.data.id });
  const workspace = `/${res.data.slug}`;
  if (res.data.plan?.status === "pending") {
    const setup = await paymentMethodSetup(res.data.id, `${workspace}?billing=returned`);
    redirect(setup.ok ? setup.data.url : workspace);
  }
  // The one optional step, what the workspace will be used for (/new/<slug>): skipped by leaving it.
  redirect(`/new/${res.data.slug}`);
}
