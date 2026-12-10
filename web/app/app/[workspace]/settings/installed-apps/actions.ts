"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";

// A workspace's installed apps' changes, for its owners and admins: suspending or resuming one, uninstalling it, and
// answering what's asked. The API decides who may; the page is drawn again from it once something changes.

const under = (workspaceId: string, path: string, id: string) =>
  `/workspaces/${encodeURIComponent(workspaceId)}/${path}/${encodeURIComponent(id)}`;

async function change(method: string, path: string, body?: unknown): Promise<ActionResult> {
  const res = await api(method, path, body);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Suspends an installed app (it stops acting in the workspace, keeping what it was granted), or resumes it. */
export async function setInstallationStatus(
  workspaceId: string,
  installationId: string,
  status: "active" | "suspended",
): Promise<ActionResult> {
  return change("PATCH", under(workspaceId, "installations", installationId), { status });
}

/** Uninstalls an app: it can no longer act in the workspace. */
export async function uninstall(workspaceId: string, installationId: string): Promise<ActionResult> {
  return change("DELETE", under(workspaceId, "installations", installationId));
}

/** Approves a request (installing the app, or upgrading it to the version asked for), or declines it. */
export async function answerRequest(
  workspaceId: string,
  requestId: string,
  status: "approved" | "declined",
): Promise<ActionResult> {
  return change("PATCH", under(workspaceId, "installation-requests", requestId), { status });
}
