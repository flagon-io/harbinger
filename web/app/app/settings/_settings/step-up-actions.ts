"use server";

import { cookies } from "next/headers";
import { redirect } from "next/navigation";

import { api, apiAs, currentUser, type Session } from "@/lib/api";
import { SESSION_COOKIE, SESSION_REFUSED_PATH, fieldErrors, sessionCookie } from "@/lib/session";

import type { ActionResult } from "./action-result";

// Confirming it's you (step-up), for what needs a recent sign-in: the API asks for a session started within the last
// 10 minutes, so this signs in again, as whoever's signed in now, by their password or a code emailed to them, and
// the new session takes the old one's place, in the cookie and at the API (the old one ends, so your sessions don't
// pile up with each confirmation). Signed in as whom is the server's to say (currentUser), never the browser's. A
// wrong password or code is an answer to show, never a sign-out: the session it came from is still good.

/** Confirms it's you with your password. */
export async function confirmWithPassword(password: string): Promise<ActionResult> {
  return signInAgain({ password });
}

/** Emails a code to your primary address, to confirm it's you without your password. */
export async function sendConfirmationCode(): Promise<ActionResult> {
  const user = await signedIn();
  const res = await api("POST", "/sign-in-codes", { email: user.email });
  return res.ok ? { ok: true } : refused(res);
}

/** Confirms it's you with the code emailed to you. */
export async function confirmWithCode(code: string): Promise<ActionResult> {
  return signInAgain({ code: code.trim() });
}

async function signedIn() {
  const user = await currentUser();
  if (!user) {
    redirect(SESSION_REFUSED_PATH);
  }
  return user;
}

async function signInAgain(proof: { password: string } | { code: string }): Promise<ActionResult> {
  const user = await signedIn();
  const jar = await cookies();
  const old = jar.get(SESSION_COOKIE)?.value;
  const res = await api<Session>("POST", "/sessions", { email: user.email, ...proof });
  if (!res.ok) {
    return refused(res);
  }
  jar.set(SESSION_COOKIE, res.data.token, sessionCookie());
  if (old) {
    // Ended with its own token: the cookie holds the new one now. Should it fail, the old session ends by itself.
    await apiAs(old, "DELETE", "/sessions/current");
  }
  return { ok: true };
}

function refused(res: {
  error: { message: string; errors?: Record<string, string[]> };
  requestId?: string;
}): ActionResult {
  return { ok: false, message: res.error.message, requestId: res.requestId, errors: fieldErrors(res.error) };
}
