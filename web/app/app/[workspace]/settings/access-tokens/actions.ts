"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";
import { expiresAt } from "@/lib/tokens";
import { accessTokensPath, type NewWorkspaceAccessToken } from "@/lib/workspace-tokens";

/** A token made, the token itself in it this once; or what went wrong. */
export type CreateAccessTokenResult = { ok: true; token: NewWorkspaceAccessToken } | (ActionResult & { ok: false });

/**
 * Makes one of the workspace's access tokens: its name, its scopes, and its expiration, chosen as a number of days (or none)
 * and reckoned here, by the server's clock, so a browser's wrong one can't put it in the past. None is sent as null,
 * explicitly, as the API asks. It needs a recent sign-in (stepUp, to confirm it's you and try again). The answer carries the token, for the
 * page to show once; nothing here keeps or logs it.
 */
export async function createAccessToken(workspaceId: string, form: FormData): Promise<CreateAccessTokenResult> {
  const name = String(form.get("name") ?? "").trim();
  const scopes = form.getAll("scopes").filter((s): s is string => typeof s === "string");
  const expires = expiresAt(String(form.get("expiration") ?? ""), Date.now());
  if (expires === undefined) {
    const message = "Choose when the token expires.";
    return { ok: false, message, errors: { expires_at: message } };
  }
  const res = await api<NewWorkspaceAccessToken>(
    "POST",
    accessTokensPath(workspaceId),
    { name, scopes, expires_at: expires },
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, token: res.data };
}

/** Revokes one of the workspace's tokens: from the next request on, it's refused wherever it's sent. */
export async function revokeAccessToken(workspaceId: string, id: string): Promise<ActionResult> {
  const res = await api("DELETE", accessTokensPath(workspaceId, id));
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
