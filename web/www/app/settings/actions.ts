"use server";

import { refresh } from "next/cache";

import { api } from "@/lib/api";

import { type ActionResult, failure } from "./_settings/action-result";

// Settings' changes: each calls the API as whoever's signed in and answers what happened, for the page to say (a
// toast, an error in its dialog). A session the API refused goes to sign in; a change that needs a recent sign-in
// answers stepUp, for the page to have them confirm it's them and try again. Once a change is made, the page is
// drawn again from the API (refresh), so what it lists is what's there.

async function change(method: string, path: string): Promise<ActionResult> {
  const res = await api(method, path);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Ends one of your sessions, wherever it is: that browser is signed out at once. */
export async function revokeSession(id: string): Promise<ActionResult> {
  return change("DELETE", `/sessions/${encodeURIComponent(id)}`);
}

/** Ends every session of yours but this one. */
export async function signOutOtherSessions(): Promise<ActionResult> {
  return change("DELETE", "/sessions");
}

/** Revokes one of your personal access tokens: from the next request on, it's refused wherever it's sent. */
export async function revokeToken(id: string): Promise<ActionResult> {
  return change("DELETE", `/personal-access-tokens/${encodeURIComponent(id)}`);
}
