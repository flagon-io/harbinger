"use server";

import { api, availableApps, type Team } from "@/lib/api";
import { inUse } from "@/lib/apps";
import { MAX_QUERY, MAX_RECORDS, type PaletteRecord } from "@/lib/palette";
import { teamsQuery } from "@/lib/teams";

// The command palette's records (docs/engineering/assistant.md#the-command-palette), each from a list operation that
// already exists, asked with the session's own token: the API decides what this person may see, and another
// workspace's is a 404, as anywhere else. Nothing here is a search of its own: there isn't one yet
// (docs/engineering/search.md).

const base = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}`;

/**
 * The workspace's apps in use, installed or a foundation app one of them uses, each with its screen: read once as the
 * palette opens, and matched in the browser, since the list has no filter of its own. Empty when it can't be read.
 */
export async function paletteApps(workspaceId: string, slug: string): Promise<PaletteRecord[]> {
  const res = await availableApps(workspaceId);
  if (!res.ok) {
    return [];
  }
  return inUse(res.data).map((a) => ({
    id: a.id,
    label: a.name,
    kind: "app",
    href: `/${encodeURIComponent(slug)}/apps/${encodeURIComponent(a.slug)}`,
  }));
}

/**
 * The teams whose name or address holds the query, by the teams list's own filter (?q=), the first few: each to its
 * page. Empty for no query, or when they can't be read.
 */
export async function paletteTeams(workspaceId: string, slug: string, query: string): Promise<PaletteRecord[]> {
  const q = query.trim().slice(0, MAX_QUERY);
  if (q === "") {
    return [];
  }
  const res = await api<Team[]>("GET", `${base(workspaceId)}/teams${teamsQuery(q)}&limit=${MAX_RECORDS}`);
  if (!res.ok) {
    return [];
  }
  return res.data.slice(0, MAX_RECORDS).map((t) => ({
    id: t.id,
    label: t.name,
    kind: "team",
    href: `/${encodeURIComponent(slug)}/teams/${encodeURIComponent(t.slug)}`,
  }));
}
