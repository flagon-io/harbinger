"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import type { SCIMTest } from "@/lib/connection-checks";
import { isSCIMTokenId, type NewSCIMToken, scimTestsPath, scimTokensPath } from "@/lib/directory-sync";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";

// Directory sync's changes: its tokens, made and revoked by owners, and its test, by owners and admins. The page is
// drawn again from the API once something changes. A token is answered for the page to show once, and nothing here
// keeps or logs it.

/** A directory sync token made, the token itself in it this once; or what went wrong. */
export type CreateSCIMTokenResult = { ok: true; token: NewSCIMToken } | (ActionResult & { ok: false });

/**
 * Makes a directory sync token (POST /workspaces/{id}/scim-tokens), with an Idempotency-Key, so a retry never makes
 * two. It needs a recent sign-in (stepUp, to confirm it's you and try again).
 */
export async function createSCIMToken(workspaceId: string, form: FormData): Promise<CreateSCIMTokenResult> {
  const name = String(form.get("name") ?? "").trim();
  const res = await api<NewSCIMToken>(
    "POST",
    scimTokensPath(workspaceId),
    { name },
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, token: res.data };
}

/** Revokes a directory sync token: from the next request on, the provider sending it is refused. */
export async function revokeSCIMToken(workspaceId: string, id: string): Promise<ActionResult> {
  if (!isSCIMTokenId(id)) {
    return { ok: false, message: "There's no such token." };
  }
  const res = await api("DELETE", scimTokensPath(workspaceId, id));
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

export type SCIMTestResult = { ok: true; test: SCIMTest } | (ActionResult & { ok: false });

/**
 * Tests directory sync: the API calls the workspace's own SCIM endpoint as its provider would, and answers each step.
 * The test's requests join the recent activity, so the page is drawn again.
 */
export async function testDirectorySync(workspaceId: string): Promise<SCIMTestResult> {
  const res = await api<SCIMTest>("POST", scimTestsPath(workspaceId));
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true, test: res.data };
}
