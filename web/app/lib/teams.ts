// A workspace's teams, as the app shows them and decides what to offer. Kept free of Next.js so node --test runs it as
// it is. The API decides who may do what (services/tenants/teams.go); the app only hides what it would refuse.

import { can } from "./workspaces.ts";

const TEAM_ROLE_LABEL: Record<string, string> = { maintainer: "Maintainer", member: "Member" };

/** The roles in a team, in the order a menu lists them. */
export const TEAM_ROLES = ["maintainer", "member"] as const;

/** A role in a team as people read it ("Maintainer"); one the app doesn't know yet as the API wrote it. */
export function teamRoleLabel(role: string): string {
  return Object.hasOwn(TEAM_ROLE_LABEL, role) ? TEAM_ROLE_LABEL[role] : role;
}

/** Whether someone with this workspace role may create and delete teams: owners and admins. */
export function managesTeams(workspaceRole: string): boolean {
  return can(workspaceRole, "manageTeams");
}

/**
 * Whether someone with this workspace role, and this role in a team (null: not in it), may change the team's name,
 * address and description, and choose who's in it: owners, admins, and the team's maintainers.
 */
export function maintains(workspaceRole: string, teamRole: string | null): boolean {
  return managesTeams(workspaceRole) || teamRole === "maintainer";
}

/** How many are in a team, in words: "No members", "1 member", "4 members". */
export function memberCount(n: number): string {
  if (n === 0) {
    return "No members";
  }
  return n === 1 ? "1 member" : `${n.toLocaleString("en-US")} members`;
}

/**
 * A page's query for the teams list: the filter, then a page's cursor, each only when it's there. With the API's path,
 * it's what to ask for; with the app's, where a page links to.
 */
export function teamsQuery(q: string | undefined, cursor?: string): string {
  const params = new URLSearchParams();
  if (q) {
    params.set("q", q);
  }
  if (cursor) {
    params.set("cursor", cursor);
  }
  const query = params.toString();
  return query === "" ? "" : `?${query}`;
}

/** The filter a page was given (?q=), trimmed, or undefined for none: one value, at most 100 characters. */
export function teamFilter(q: string | string[] | undefined): string | undefined {
  const value = typeof q === "string" ? q.trim().slice(0, 100) : "";
  return value === "" ? undefined : value;
}

/** How many teams may be above a team: the API refuses a move that puts one deeper (422 on parent_id). */
export const MAX_TEAM_DEPTH = 8;

/** A team as the tree knows it: its ID, its name and the team it's in (null: at the top). */
export type TreeTeam = { id: string; name: string; parent_id: string | null };

/** A team in the tree, with how many teams are above it. */
export type TreeRow<T extends TreeTeam> = { team: T; depth: number };

/**
 * The workspace's teams as a tree, read top down: each team, then the teams in it, by name at each level, with how
 * deep each is. A team whose parent isn't in the list (on a page not loaded) is shown at the top.
 */
export function teamTree<T extends TreeTeam>(teams: readonly T[]): TreeRow<T>[] {
  const ids = new Set(teams.map((t) => t.id));
  const children = new Map<string | null, T[]>();
  for (const t of teams) {
    const parent = t.parent_id !== null && ids.has(t.parent_id) ? t.parent_id : null;
    children.set(parent, [...(children.get(parent) ?? []), t]);
  }
  const out: TreeRow<T>[] = [];
  const seen = new Set<string>();
  const walk = (parent: string | null, depth: number) => {
    for (const t of (children.get(parent) ?? []).toSorted((a, b) => a.name.localeCompare(b.name))) {
      if (seen.has(t.id)) {
        continue; // never twice, should the API ever answer a cycle
      }
      seen.add(t.id);
      out.push({ team: t, depth });
      walk(t.id, depth + 1);
    }
  };
  walk(null, 0);
  return out;
}

/** The teams above a team, from the top down to its parent. */
export function teamsAbove<T extends TreeTeam>(teams: readonly T[], id: string): T[] {
  const byId = new Map(teams.map((t) => [t.id, t]));
  const out: T[] = [];
  let parent = byId.get(id)?.parent_id ?? null;
  while (parent !== null && !out.some((t) => t.id === parent)) {
    const t = byId.get(parent);
    if (!t) {
      break;
    }
    out.unshift(t);
    parent = t.parent_id;
  }
  return out;
}

/** The teams in a team, and theirs, to any depth. */
export function teamsBelow<T extends TreeTeam>(teams: readonly T[], id: string): T[] {
  const out: T[] = [];
  const queue = [id];
  while (queue.length > 0) {
    const parent = queue.shift();
    for (const t of teams) {
      if (t.parent_id === parent && t.id !== id && !out.includes(t)) {
        out.push(t);
        queue.push(t.id);
      }
    }
  }
  return out;
}

/**
 * The tree, each team marked with whether the team with this ID may be put in it: never itself or a team in it (a
 * cycle), nor one that would put the deepest team under it more than MAX_TEAM_DEPTH teams deep. The API decides; this
 * is what it would refuse, so a menu doesn't offer it.
 */
export function parentChoices<T extends TreeTeam>(
  teams: readonly T[],
  id: string,
): (TreeRow<T> & { allowed: boolean })[] {
  const below = teamsBelow(teams, id);
  const inside = new Set([id, ...below.map((t) => t.id)]);
  // How many levels the team brings with it: itself, and its deepest team's.
  const depthOf = (teamId: string) => teamsAbove(teams, teamId).length;
  const own = depthOf(id);
  const height = below.reduce((h, t) => Math.max(h, depthOf(t.id) - own), 0);
  return teamTree(teams).map((row) => ({
    ...row,
    allowed: !inside.has(row.team.id) && row.depth + 1 + height <= MAX_TEAM_DEPTH,
  }));
}
