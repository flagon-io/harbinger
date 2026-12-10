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
