"use server";

import { refresh } from "next/cache";

import { api } from "@/lib/api";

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
