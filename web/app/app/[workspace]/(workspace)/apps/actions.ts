"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";

// Installing an app from the marketplace, asking for it, and removing it. The API decides who may (owners and admins install
// and remove; members ask) and what's refused: an app every workspace has, or one others still require. The screen is
// drawn again from it once something changes.

const under = (workspaceId: string, path: string) => `/workspaces/${encodeURIComponent(workspaceId)}/${path}`;

async function change(method: string, path: string, body?: unknown): Promise<ActionResult> {
  const res = await api(method, path, body);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Installs the app, accepting the version shown, with the apps it brings. */
export async function installApp(workspaceId: string, appId: string, versionId: string): Promise<ActionResult> {
  return change("POST", under(workspaceId, "installations"), {
    app_id: appId,
    app_version_id: versionId,
    via: "marketplace",
  });
}

/** Asks the workspace's owners and admins to install the app. */
export async function askForApp(workspaceId: string, appId: string): Promise<ActionResult> {
  return change("POST", under(workspaceId, "installation-requests"), { app_id: appId, via: "marketplace" });
}

/** Removes the app: refused while an installed app requires it, saying which. */
export async function removeApp(workspaceId: string, installationId: string): Promise<ActionResult> {
  return change("DELETE", under(workspaceId, `installations/${encodeURIComponent(installationId)}`));
}
