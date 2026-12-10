"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api, currentUser, type Team, type TeamMember, toSignIn } from "@/lib/api";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";

// A workspace's teams' changes: making one, changing and deleting it, and choosing who's in it. The API decides who
// may (owners and admins, and a team's maintainers for its details and its people); the page is drawn again from it
// once something changes.

const teams = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}/teams`;
const team = (workspaceId: string, teamId: string) => `${teams(workspaceId)}/${encodeURIComponent(teamId)}`;
const teamMember = (workspaceId: string, teamId: string, memberId: string) =>
  `${team(workspaceId, teamId)}/members/${encodeURIComponent(memberId)}`;

/**
 * Makes a team, with the browser's Idempotency-Key, so a retry is the same team, then goes to its page: the address
 * the API made from its name.
 */
export async function createTeam(slug: string, workspaceId: string, form: FormData): Promise<ActionResult> {
  const description = String(form.get("description") ?? "").trim();
  const res = await api<Team>(
    "POST",
    teams(workspaceId),
    { name: String(form.get("name") ?? "").trim(), ...(description ? { description } : {}) },
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/teams/${res.data.slug}`);
}

/** Changes a team's name, address and description; a new address moves the page with it. */
export async function updateTeam(
  slug: string,
  workspaceId: string,
  current: Pick<Team, "id" | "slug">,
  form: FormData,
): Promise<ActionResult> {
  const next = String(form.get("slug") ?? "").trim();
  const description = String(form.get("description") ?? "").trim();
  const res = await api<Team>("PATCH", team(workspaceId, current.id), {
    name: String(form.get("name") ?? "").trim(),
    ...(next !== current.slug ? { slug: next } : {}),
    description: description === "" ? null : description,
  });
  if (!res.ok) {
    return failure(res);
  }
  if (res.data.slug !== current.slug) {
    redirect(`/${slug}/teams/${res.data.slug}`);
  }
  refresh();
  return { ok: true };
}

/** Deletes a team: everyone in it stays in the workspace. Back to the list. */
export async function deleteTeam(slug: string, workspaceId: string, teamId: string): Promise<ActionResult> {
  const res = await api("DELETE", team(workspaceId, teamId));
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/teams`);
}

/** Adds a workspace member to a team, as a role, with the browser's Idempotency-Key. */
export async function addTeamMember(workspaceId: string, teamId: string, form: FormData): Promise<ActionResult> {
  const res = await api<TeamMember>(
    "POST",
    `${team(workspaceId, teamId)}/members`,
    { user_id: String(form.get("user_id") ?? ""), role: String(form.get("role") ?? "member") },
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Gives someone another role in a team. */
export async function changeTeamRole(
  workspaceId: string,
  teamId: string,
  memberId: string,
  role: string,
): Promise<ActionResult> {
  const res = await api("PATCH", teamMember(workspaceId, teamId, memberId), { role });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Takes someone out of a team, or the caller, leaving it. They stay in the workspace. */
export async function removeTeamMember(workspaceId: string, teamId: string, memberId: string): Promise<ActionResult> {
  const res = await api("DELETE", teamMember(workspaceId, teamId, memberId));
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Leaves a team: the caller's own place in it, removed. */
export async function leaveTeam(workspaceId: string, teamId: string): Promise<ActionResult> {
  const user = await currentUser();
  if (!user) {
    return toSignIn();
  }
  return removeTeamMember(workspaceId, teamId, user.id);
}
