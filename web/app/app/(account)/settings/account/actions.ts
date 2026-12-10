"use server";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";

import { api } from "@/lib/api";
import { SESSION_COOKIE, endedSessionCookie } from "@/lib/session";

import { type ActionResult, failure } from "../_settings/action-result";

// Your account as a whole: exporting it, and deleting it. Both need a recent sign-in (stepUp, to confirm it's you and
// try again), and only a session can ask, never a token: the app calls with the session's own.

/** What an export came to: the file's contents, for the browser to save, or what went wrong. */
export type ExportResult = { ok: true; json: string } | (ActionResult & { ok: false });

/**
 * Everything the API keeps about you, as one JSON document (POST /users/me/exports): made as it's asked for, never
 * kept, and handed to the browser to save.
 */
export async function exportAccount(): Promise<ExportResult> {
  const res = await api<unknown>("POST", "/users/me/exports");
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, json: JSON.stringify(res.data, null, 2) };
}

/**
 * Deletes your account, confirmed by your primary address typed out: refused while a workspace needs you (its only
 * owner, with others in it). Done, the session is gone with it: its cookie is cleared, and it's on to sign in.
 */
export async function deleteAccount(confirm: string): Promise<ActionResult> {
  const res = await api("DELETE", `/users/me?confirm=${encodeURIComponent(confirm.trim())}`);
  if (!res.ok) {
    return failure(res);
  }
  (await cookies()).set(SESSION_COOKIE, "", endedSessionCookie());
  redirect("/login");
}
