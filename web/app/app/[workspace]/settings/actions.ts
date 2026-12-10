"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api, currentUser, toSignIn, type Workspace } from "@/lib/api";

// A workspace's own changes, from its General page: its name and slug, leaving it, and deleting it. The API decides
// who may (the app only hides what it would refuse); deleting needs a recent sign-in, which the page asks for (stepUp).

const path = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}`;

/**
 * Renames the workspace or moves its address, sending only what changed (a disabled field isn't in the form). A new
 * slug is a new address for the page too: it goes on to the settings there, where the old one would now redirect.
 */
export async function updateWorkspace(workspaceId: string, slug: string, form: FormData): Promise<ActionResult> {
  const body: { name?: string; slug?: string } = {};
  const name = form.get("name");
  if (typeof name === "string") {
    body.name = name.trim();
  }
  const next = form.get("slug");
  if (typeof next === "string" && next.trim() !== slug) {
    body.slug = next.trim();
  }
  const res = await api<Workspace>("PATCH", path(workspaceId), body);
  if (!res.ok) {
    return failure(res);
  }
  if (res.data.slug !== slug) {
    redirect(`/${res.data.slug}/settings/profile`);
  }
  refresh();
  return { ok: true };
}

/** Leaves the workspace: the caller's own membership removed. The last owner can't: the API says why. */
export async function leaveWorkspace(workspaceId: string): Promise<ActionResult> {
  const user = await currentUser();
  if (!user) {
    return toSignIn();
  }
  const res = await api("DELETE", `${path(workspaceId)}/members/${encodeURIComponent(user.id)}`);
  if (!res.ok) {
    return failure(res);
  }
  redirect("/");
}

/** Deletes the workspace, for good, with its slug typed out as the API asks. */
export async function deleteWorkspace(workspaceId: string, confirm: string): Promise<ActionResult> {
  const res = await api("DELETE", `${path(workspaceId)}?confirm=${encodeURIComponent(confirm.trim())}`);
  if (!res.ok) {
    return failure(res);
  }
  redirect("/");
}
