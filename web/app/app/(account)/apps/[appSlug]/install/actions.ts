"use server";

import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";

// Installing an app on a workspace, or asking its owners and admins to. The API decides who may: an owner or admin
// installs, a member asks. What went wrong comes back for the page to say; installed, it's the workspace's installed
// apps.

const field = (form: FormData, name: string) => String(form.get(name) ?? "");

/** What installing came to: a conflict (409) says so, for the page to offer what's next. */
export type InstallResult = ActionResult & { conflict?: true };

/**
 * Installs the app on the workspace, accepting the version reviewed (app_version_id): 409 when it's installed there
 * already, or when the app has published another version since the page was drawn.
 */
export async function installApp(form: FormData): Promise<InstallResult> {
  const workspaceId = field(form, "workspace_id");
  const res = await api(
    "POST",
    `/workspaces/${encodeURIComponent(workspaceId)}/installations`,
    { app_id: field(form, "app_id"), app_version_id: field(form, "app_version_id") },
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return { ...failure(res), ...(res.status === 409 ? { conflict: true as const } : {}) };
  }
  redirect(`/${encodeURIComponent(field(form, "workspace_slug"))}/settings/installed-apps`);
}

/** Asks the workspace's owners and admins to install the app. Asking again answers with the request already waiting. */
export async function askForApp(form: FormData): Promise<InstallResult> {
  const res = await api(
    "POST",
    `/workspaces/${encodeURIComponent(field(form, "workspace_id"))}/installation-requests`,
    { app_id: field(form, "app_id") },
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return { ...failure(res), ...(res.status === 409 ? { conflict: true as const } : {}) };
  }
  return { ok: true };
}
