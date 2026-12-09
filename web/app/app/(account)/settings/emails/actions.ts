"use server";

import { refresh } from "next/cache";

import { api, type Email } from "@/lib/api";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";

import { type ActionResult, failure } from "../_settings/action-result";

// Your addresses' changes. Adding one, making one primary and removing one need a recent sign-in (stepUp, to confirm
// it's you and try again); verifying one and sending it a new code don't. Only a session can make any of them, never
// a token: the app calls with the session's own. Once something is changed, the list is drawn again from the API.

const id = (emailId: string) => `/users/me/emails/${encodeURIComponent(emailId)}`;

export type AddEmailResult = { ok: true; email: Email } | (ActionResult & { ok: false });

/**
 * Adds an address, waiting for the code the API emails it, with the browser's Idempotency-Key, so a retry is the same
 * address. An address someone else has verified answers the same as any other (no code is sent), so nobody learns
 * whose it is.
 */
export async function addEmail(form: FormData): Promise<AddEmailResult> {
  const res = await api<Email>(
    "POST",
    "/users/me/emails",
    { email: String(form.get("email") ?? "").trim() },
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true, email: res.data };
}

/** Verifies an address with the six digits emailed to it: from then on it signs you in, and can be your primary. */
export async function verifyEmail(emailId: string, code: string): Promise<ActionResult> {
  const res = await api("POST", `${id(emailId)}/verifications`, { code });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Emails a new code to an address waiting for one; the one before stops working. One a minute at most. */
export async function sendVerificationCode(emailId: string, key: string): Promise<ActionResult> {
  const res = await api("POST", `${id(emailId)}/verification-codes`, undefined, idempotencyHeader(key));
  return res.ok ? { ok: true } : failure(res);
}

/** Makes a verified address your primary, where your account's mail goes. It revokes every token of yours. */
export async function makePrimary(emailId: string): Promise<ActionResult> {
  const res = await api("PATCH", id(emailId), { is_primary: true });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Removes an address: it no longer signs you in. Never the primary. */
export async function removeEmail(emailId: string): Promise<ActionResult> {
  const res = await api("DELETE", id(emailId));
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
