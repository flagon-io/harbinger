"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api, listingRevisionsPath } from "@/lib/api";
import { type App, appBody, appErrors, type NewClientSecret } from "@/lib/apps";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";
import { type ListingRevision, listingRevisionBody } from "@/lib/marketplace";

// A workspace's app's changes, for its owners and admins (/<slug>/settings/apps). Once it's made, the API knows an app
// by its ID alone. The API decides who may; each page is drawn again from it once something changes.

const app = (id: string) => `/apps/${encodeURIComponent(id)}`;

/** An app registered, to go to; or what went wrong, on the fields it's about. */
export type CreateAppResult = { ok: true; app: App } | (ActionResult & { ok: false });

/** Registers an app the workspace owns. Its slug is chosen here and never changes; the rest is its first draft. */
export async function createApp(workspaceId: string, form: FormData): Promise<CreateAppResult> {
  const body = appBody(form);
  const slug = String(form.get("slug") ?? "").trim();
  const res = await api<App>(
    "POST",
    `/workspaces/${encodeURIComponent(workspaceId)}/apps`,
    { slug, ...body },
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    const failed = failure(res);
    return { ...failed, errors: appErrors(failed.errors, body) };
  }
  return { ok: true, app: res.data };
}

/** Changes what an app asks for, in its draft (a new one, the next version, once the last is published). */
export async function updateApp(appId: string, form: FormData): Promise<ActionResult> {
  const body = appBody(form);
  const res = await api<App>("PATCH", app(appId), body);
  if (!res.ok) {
    const failed = failure(res);
    return { ...failed, errors: appErrors(failed.errors, body) };
  }
  refresh();
  return { ok: true };
}

/** Publishes an app's draft: from then on it never changes, and it's what new grants and installations accept. */
export async function publishApp(appId: string, versionId: string): Promise<ActionResult> {
  const res = await api("PATCH", `${app(appId)}/versions/${encodeURIComponent(versionId)}`, { state: "published" });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** A client secret made, the secret itself in it this once; or what went wrong. */
export type CreateSecretResult = { ok: true; secret: NewClientSecret } | (ActionResult & { ok: false });

/**
 * Makes one of an app's client secrets. It needs a recent sign-in (stepUp, to confirm it's you and try again). The
 * answer carries the secret, for the page to show once; nothing here keeps or logs it.
 */
export async function createClientSecret(appId: string, form: FormData): Promise<CreateSecretResult> {
  const res = await api<NewClientSecret>(
    "POST",
    `${app(appId)}/client-secrets`,
    undefined,
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, secret: res.data };
}

/** Revokes one of an app's client secrets: the token endpoint refuses it from then on. */
export async function revokeClientSecret(appId: string, secretId: string): Promise<ActionResult> {
  const res = await api("DELETE", `${app(appId)}/client-secrets/${encodeURIComponent(secretId)}`);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Submits an app's listing for review, in the workspace that owns it: the operator publishes it, or asks for changes. */
export async function submitListing(workspaceId: string, appId: string, form: FormData): Promise<ActionResult> {
  const res = await api<ListingRevision>(
    "POST",
    listingRevisionsPath(workspaceId, appId),
    listingRevisionBody(form),
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Deletes an app for good. It needs a recent sign-in. The page goes back to the list itself. */
export async function deleteApp(appId: string): Promise<ActionResult> {
  const res = await api("DELETE", app(appId));
  return res.ok ? { ok: true } : failure(res);
}
