"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api, type SSOConnection } from "@/lib/api";
import { isSlug } from "@/lib/sso";
import { startSSO } from "@/lib/sso-start";

// A workspace's single sign-on's changes, for its owners: saving its provider's settings, testing them, requiring it
// or not, making new recovery codes, and removing it. The page is drawn again from the API once something changes.
// Requiring it and new codes need a recent sign-in (stepUp, to confirm it's you and try again); their codes are
// answered for the page to show once, and nothing here keeps or logs them.

const connection = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}/sso-connection`;

/**
 * Saves the provider's settings (PUT): the issuer, the client ID, how the client proves itself, and the secret, which
 * is sent only when one was typed for a client secret, so leaving it blank keeps the one saved. On a required connection they wait for a test (pending).
 */
export async function saveConnection(workspaceId: string, form: FormData): Promise<ActionResult> {
  const issuer = String(form.get("issuer") ?? "").trim();
  const clientId = String(form.get("client_id") ?? "").trim();
  const method = form.get("client_authentication") === "private_key_jwt" ? "private_key_jwt" : "client_secret";
  const secret = method === "client_secret" ? String(form.get("client_secret") ?? "") : "";
  const res = await api<SSOConnection>("PUT", connection(workspaceId), {
    issuer,
    client_id: clientId,
    client_authentication: method,
    ...(secret.trim() === "" ? {} : { client_secret: secret }),
  });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Where the browser goes to test single sign-on: the provider, or what went wrong. */
export type TestResult = { ok: true; redirectTo: string } | (ActionResult & { ok: false });

/**
 * Tests the settings saved, as the owner (POST /sso-sign-ins with test_workspace_id): the whole flow, in this browser,
 * coming back to this page (the binding's cookie names it) to say whether it worked. Answers the provider's address
 * for the page to go to itself: a form's redirect to another origin is blocked by form-action 'self'.
 */
export async function testConnection(workspaceId: string, slug: string): Promise<TestResult> {
  if (!isSlug(slug)) {
    return { ok: false, message: "There's no such workspace." };
  }
  const res = await startSSO({ test_workspace_id: workspaceId }, slug);
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, redirectTo: res.data };
}

/** Requiring single sign-on, done: with the caller's recovery codes when turning it on made them. */
export type RequireResult = { ok: true; recoveryCodes?: string[] } | (ActionResult & { ok: false });

/**
 * Requires single sign-on of every member, or stops (PATCH): only a tested connection can be required. The page isn't
 * drawn again here: required, the owner's own session may no longer reach the workspace (it didn't come through single
 * sign-on), and the page would give way to saying so before the codes had been shown. The page refreshes once
 * they've been stored.
 */
export async function setRequired(workspaceId: string, required: boolean): Promise<RequireResult> {
  const res = await api<SSOConnection & { recovery_codes?: string[] }>("PATCH", connection(workspaceId), { required });
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, recoveryCodes: res.data.recovery_codes };
}

/** New recovery codes, made: shown once. */
export type CodesResult = { ok: true; codes: string[] } | (ActionResult & { ok: false });

/** Makes the caller ten new recovery codes, replacing theirs, while single sign-on is required: shown, then refreshed. */
export async function makeRecoveryCodes(workspaceId: string): Promise<CodesResult> {
  const res = await api<{ codes: string[] }>("POST", `${connection(workspaceId)}/recovery-codes`);
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, codes: res.data.codes };
}

/** Removes single sign-on: no longer required, members sign in as they otherwise do, and every recovery code goes. */
export async function removeConnection(workspaceId: string): Promise<ActionResult> {
  const res = await api("DELETE", connection(workspaceId));
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
