"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api, currentUser, type Team, type TeamMember, toSignIn } from "@/lib/api";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";
import type { Grant } from "@/lib/roles";

// A workspace's teams' changes: making one, changing and deleting it, choosing who's in it, the team it's in, and what
// it grants. The API decides who may (owners and admins, or anyone with teams:manage, and a team's maintainers for its
// details and its people); the page is drawn again from it once something changes.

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

/** What a team change answers: the team's version after it, or what went wrong. */
export type TeamResult = (ActionResult & { ok: false }) | { ok: true; version: number };

/** What a change to a team someone else changed first answers (412): theirs isn't lost unseen. */
const STALE = "This team changed since you opened it: reload to see the latest, then make your change again.";

function teamRefused(res: Parameters<typeof failure>[0]): ActionResult & { ok: false } {
  return res.status === 412 ? { ok: false, message: STALE, requestId: res.requestId } : failure(res);
}

/**
 * Puts a team in another (parentId), or at the top (null), as it was at this version. The API refuses a cycle, or a
 * tree more than 8 teams deep, on parent_id (422), and a parent granting more than the caller holds (403).
 */
export async function moveTeam(
  workspaceId: string,
  teamId: string,
  version: number,
  parentId: string | null,
): Promise<TeamResult> {
  const res = await api<Team>(
    "PATCH",
    team(workspaceId, teamId),
    { parent_id: parentId },
    { "Content-Type": "application/merge-patch+json", "If-Match": `"${version}"` },
  );
  if (!res.ok) {
    return teamRefused(res);
  }
  refresh();
  return { ok: true, version: res.data.version };
}

/**
 * Sets what a team grants, whole, as it was at this version: its members, and those of the teams in it, hold it from
 * their next request. Asks for a recent sign-in, which the page asks for and tries again (useStepUp).
 */
export async function setTeamGrants(
  workspaceId: string,
  teamId: string,
  version: number,
  grants: Grant[],
): Promise<TeamResult> {
  const res = await api<Team>("PUT", `${team(workspaceId, teamId)}/grants`, { grants }, { "If-Match": `"${version}"` });
  if (!res.ok) {
    return teamRefused(res);
  }
  refresh();
  return { ok: true, version: res.data.version };
}
