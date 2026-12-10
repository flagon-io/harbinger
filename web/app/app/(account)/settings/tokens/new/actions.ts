"use server";

import { api } from "@/lib/api";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";
import { expiresAt, type NewPersonalAccessToken } from "@/lib/tokens";

import { type ActionResult, failure } from "../../_settings/action-result";

/** A token made, the token itself in it this once; or what went wrong. */
export type CreateTokenResult = { ok: true; token: NewPersonalAccessToken } | (ActionResult & { ok: false });

/**
 * Makes a personal access token: its name, its scopes, and its expiration, chosen as a number of days (or none, sent
 * as null, explicitly, as the API asks) and reckoned here, by the server's clock, so a browser's wrong one can't put it in the past. It needs a recent sign-in
 * (stepUp, to confirm it's you and try again). The answer carries the token, for the page to show once; nothing here
 * keeps or logs it.
 */
export async function createToken(form: FormData): Promise<CreateTokenResult> {
  const name = String(form.get("name") ?? "").trim();
  const scopes = form.getAll("scopes").filter((s): s is string => typeof s === "string");
  const expires = expiresAt(String(form.get("expiration") ?? ""), Date.now());
  if (expires === undefined) {
    const message = "Choose when the token expires.";
    return { ok: false, message, errors: { expires_at: message } };
  }
  const res = await api<NewPersonalAccessToken>(
    "POST",
    "/personal-access-tokens",
    { name, scopes, expires_at: expires },
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, token: res.data };
}
