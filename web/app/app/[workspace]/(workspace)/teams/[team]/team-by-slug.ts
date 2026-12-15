import { cache } from "react";

import { api, type Team, workspaceBySlug } from "@/lib/api";

/**
 * The team at /<slug>/teams/<team>, found by its slug in the workspace's teams (GET /workspaces/{id}/teams?slug=):
 * once for the title and once for the page, asked once.
 */
export const teamBySlug = cache(async (slug: string, team: string) => {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return { workspace, team: undefined };
  }
  const res = await api<Team[]>(
    "GET",
    `/workspaces/${workspace.data.id}/teams?slug=${encodeURIComponent(team)}&limit=1`,
  );
  return { workspace, res, team: res.ok ? res.data.find((t) => t.slug === team) : undefined };
});
