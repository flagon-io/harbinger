import { cache } from "react";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

import { api, type Member, type Result } from "@/lib/api";
import type { Agreement } from "@/lib/agreements";
import { noSuch } from "@/lib/result";

// What the Agreements app's pages and the technician's day ask the API for: an agreement's paths and a visit's, the
// agreement a page's address names, and the workspace's people, who do the visits, each asked once a request.

const workspacePath = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}`;

/** The API's path for agreements in the workspace: their list, or one of them and what's under it. */
export function agreementsPath(workspaceId: string, ...segments: string[]): string {
  return [`${workspacePath(workspaceId)}/agreements`, ...segments.map(encodeURIComponent)].join("/");
}

/** The API's path for visits in the workspace: their list, or one of them and what's under it. */
export function visitsPath(workspaceId: string, ...segments: string[]): string {
  return [`${workspacePath(workspaceId)}/visits`, ...segments.map(encodeURIComponent)].join("/");
}

/** A query string from the values given, those left empty left out: "" when none is. */
export function query(values: Record<string, string | number | boolean | undefined>): string {
  const kept = Object.entries(values).filter((e): e is [string, string | number | boolean] => e[1] !== undefined && e[1] !== "");
  return kept.length === 0 ? "" : `?${new URLSearchParams(kept.map(([k, v]) => [k, String(v)]))}`;
}

/**
 * The agreement a page's address names (GET /workspaces/{id}/agreements/{agreementId}), once a request. An ID that
 * isn't an agreement's is a 404 without asking, as one that doesn't exist, where the API would refuse it with 422.
 */
export const agreementAt = cache(
  (workspaceId: string, agreementId: string): Promise<Result<Agreement>> =>
    isTypeId(idPrefixes.agreement, agreementId)
      ? api<Agreement>("GET", agreementsPath(workspaceId, agreementId))
      : Promise.resolve(noSuch<Agreement>()),
);

/** The workspace's first 100 members: who can be given a visit, and whose names the pages show. */
export const membersOf = cache((workspaceId: string) =>
  api<Member[]>("GET", `${workspacePath(workspaceId)}/members?limit=100`),
);

/** The workspace's members by ID: none when they can't be loaded, so a name reads as unknown, never fails. */
export async function memberMap(workspaceId: string): Promise<Map<string, Member>> {
  const res = await membersOf(workspaceId);
  return new Map(res.ok ? res.data.map((m) => [m.id, m]) : []);
}

/** A member's name as a page shows it: their name, or their address, or that they've left. */
export function memberName(members: Map<string, Member>, id: string | null): string {
  if (!id) return "Nobody yet";
  const m = members.get(id);
  return m ? (m.name ?? m.email) : "A former member";
}
