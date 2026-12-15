"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { idempotencyHeader } from "@/lib/forms";
import type { Grant, Role } from "@/lib/roles";

// A workspace's own roles' changes: making one, changing its name, description and draft, publishing the draft, and
// deleting it. Who may is the API's to decide (roles:manage, and nobody grants what they don't hold); making and
// publishing a role ask for a recent sign-in, which the page asks for and tries again (useStepUp). Every change is made
// against the version it was seen at (If-Match), so someone else's since is never written over unseen.

const roles = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}/roles`;
const role = (workspaceId: string, roleId: string) => `${roles(workspaceId)}/${encodeURIComponent(roleId)}`;

/** A change is a merge patch: what's left out stays as it is, and null clears. */
const MERGE_PATCH = { "Content-Type": "application/merge-patch+json" };

/** The header making a change against the version it was seen at. */
const ifMatch = (version: number) => ({ "If-Match": `"${version}"` });

/** What a change to a role someone else changed first answers (412): theirs isn't lost unseen. */
const STALE = "This role changed since you opened it: reload to see the latest, then make your change again.";

function refused(res: Parameters<typeof failure>[0]): ActionResult & { ok: false } {
  return res.status === 412 ? { ok: false, message: STALE, requestId: res.requestId } : failure(res);
}

/** A change's answer, with the role's version after it, for a publish that follows. */
export type RoleResult = (ActionResult & { ok: false }) | { ok: true; version: number };

/**
 * Makes one of the workspace's own roles, its draft starting as what `from` grants (a role's key), or nothing; with
 * the browser's Idempotency-Key, so a retry is the same role. Then to its page, to choose what it grants.
 */
export async function createRole(
  slug: string,
  workspaceId: string,
  input: { key: string; name: string; description: string; from: string },
  idempotencyKey: string,
): Promise<ActionResult> {
  const description = input.description.trim();
  const res = await api<Role>(
    "POST",
    roles(workspaceId),
    {
      key: input.key.trim(),
      name: input.name.trim(),
      ...(description ? { description } : {}),
      ...(input.from ? { from: input.from } : {}),
    },
    idempotencyHeader(idempotencyKey),
  );
  if (!res.ok) {
    return refused(res);
  }
  redirect(`/${slug}/settings/roles/${res.data.id ?? res.data.key}`);
}

/** Changes a role's name and description. */
export async function updateRoleDetails(
  workspaceId: string,
  roleId: string,
  version: number,
  input: { name: string; description: string },
): Promise<RoleResult> {
  const description = input.description.trim();
  const res = await api<Role>(
    "PATCH",
    role(workspaceId, roleId),
    { name: input.name.trim(), description: description === "" ? null : description },
    { ...MERGE_PATCH, ...ifMatch(version) },
  );
  if (!res.ok) {
    return refused(res);
  }
  refresh();
  return { ok: true, version: res.data.version };
}

/** Saves what a role's draft grants, whole: what its members hold changes only once it's published. */
export async function saveRoleDraft(
  workspaceId: string,
  roleId: string,
  version: number,
  grants: Grant[],
): Promise<RoleResult> {
  const res = await api<Role>("PATCH", role(workspaceId, roleId), { grants }, { ...MERGE_PATCH, ...ifMatch(version) });
  if (!res.ok) {
    return refused(res);
  }
  refresh();
  return { ok: true, version: res.data.version };
}

/** Publishes a role's draft, as it was at this version: everyone with the role holds it from their next request. */
export async function publishRole(
  workspaceId: string,
  roleId: string,
  version: number,
  idempotencyKey: string,
): Promise<RoleResult> {
  const res = await api<Role>("POST", `${role(workspaceId, roleId)}/publications`, undefined, {
    ...ifMatch(version),
    ...idempotencyHeader(idempotencyKey),
  });
  if (!res.ok) {
    return refused(res);
  }
  refresh();
  return { ok: true, version: res.data.version };
}

/** Deletes a role nobody holds. Back to the roles. */
export async function deleteRole(
  slug: string,
  workspaceId: string,
  roleId: string,
  version: number,
): Promise<ActionResult> {
  const res = await api("DELETE", role(workspaceId, roleId), undefined, ifMatch(version));
  if (!res.ok) {
    return refused(res);
  }
  redirect(`/${slug}/settings/roles`);
}
