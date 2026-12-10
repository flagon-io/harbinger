"use server";

import { refresh } from "next/cache";

import { api, type PasskeyRegistration } from "@/lib/api";

import { type ActionResult, failure } from "../_settings/action-result";

// Your password's changes. Both need a recent sign-in (stepUp, to confirm it's you and try again), and only a
// session can make them, never a token: the app calls with the session's own.

/**
 * Sets your password: replacing the one you have (current_password needed, and a wrong one is an error on it), or
 * giving you one if you sign in only by codes. It signs out every other session of yours and revokes every token.
 */
export async function setPassword(form: FormData): Promise<ActionResult> {
  const current = String(form.get("current_password") ?? "");
  const password = String(form.get("password") ?? "");
  const res = await api("PUT", "/users/me/password", {
    ...(current ? { current_password: current } : {}),
    password,
  });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Removes your password: from then on you sign in by a code emailed to you. Sessions and tokens stay. */
export async function removePassword(): Promise<ActionResult> {
  const res = await api("DELETE", "/users/me/password");
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

// Your passkeys. Starting to add one and removing one need a recent sign-in (stepUp); finishing it follows right after
// the start, and renaming changes only what you call it.

/** Starts adding a passkey: what the browser's navigator.credentials.create() takes, good for five minutes. */
export async function startPasskey(): Promise<
  (ActionResult & { ok: false }) | { ok: true; registration: PasskeyRegistration }
> {
  const res = await api<PasskeyRegistration>("POST", "/users/me/passkey-registrations");
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, registration: res.data };
}

/** Adds the key the browser just made, as its answer to the registration it started with, named as you named it. */
export async function addPasskey(
  registrationId: string,
  name: string,
  credential: Record<string, unknown>,
): Promise<ActionResult> {
  const res = await api("POST", "/users/me/passkeys", { registration_id: registrationId, name, credential });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Renames one of your passkeys. */
export async function renamePasskey(id: string, form: FormData): Promise<ActionResult> {
  const res = await api("PATCH", `/users/me/passkeys/${encodeURIComponent(id)}`, {
    name: String(form.get("name") ?? ""),
  });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Removes one of your passkeys: it never signs you in again. */
export async function removePasskey(id: string): Promise<ActionResult> {
  const res = await api("DELETE", `/users/me/passkeys/${encodeURIComponent(id)}`);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
