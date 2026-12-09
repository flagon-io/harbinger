"use server";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";

import { api, apiAs, type Session, type Workspace } from "@/lib/api";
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

/** Trades an emailed code for a session; a sign-up's code makes the account. */
export async function signInWithCode(_: FormState, form: FormData): Promise<FormState> {
  const { email, code } = formValues(form, "email", "code");
  return startSession({ email, code }, form.get(RETURN_TO));
}

/**
 * Starts a session, kept in the cookie, and goes back to the page that sent them to sign in (returnTo, a path on www,
 * checked again here: the form's field is the browser's to change), or else home: the person's workspace, or making
 * their first.
 */
async function startSession(
  body: { email: string; password?: string; code?: string },
  returnTo: unknown,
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
  const back = safeReturnTo(returnTo);
  if (back) {
    redirect(back);
  }
  // Straight to where they land, asked with the new session: a redirect to / would be followed on the server, and
  // leave / in the address bar over their workspace. Should the list fail, home decides instead.
  const workspaces = await apiAs<Workspace[]>(res.data.token, "GET", "/workspaces?limit=100");
  redirect(workspaces.ok ? landing(workspaces.data) : "/");
}

/**
 * Ends the session, at the API and in the browser, and goes to sign in: to come back to returnTo afterwards, when it's
 * a path on www (the authorization page's "not you?").
 */
export async function signOut(returnTo?: string): Promise<void> {
  await api("DELETE", "/sessions/current");
  (await cookies()).set(SESSION_COOKIE, "", endedSessionCookie());
  redirect(withReturnTo("/login", returnTo));
}

/** Makes a workspace, its maker its owner, and goes there. */
export async function createWorkspace(_: FormState, form: FormData): Promise<FormState> {
  const values = formValues(form, "name", "slug");
  const res = await api<Workspace>("POST", "/workspaces", values, idempotencyHeader(form.get(IDEMPOTENCY_FIELD)));
  if (res.status === 401) {
    redirect(SESSION_REFUSED_PATH);
  }
  if (!res.ok) {
    return { values, message: res.error.message, errors: fieldErrors(res.error) };
  }
  redirect(`/${res.data.slug}`);
}
