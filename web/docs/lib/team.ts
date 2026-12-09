import { loadEnvironment, teamDocsEnabled } from "@harbinger/config";

import type * as PageTree from "fumadocs-core/page-tree";

import { isTeamUrl, sections } from "./sections";
import { source } from "./source";

// Whether this server shows the team's sections, read from APP_ENV as each request is served: one image runs in every
// environment, so it's never decided at build time. Pages that call this render per request.
export function teamEnabled(): boolean {
  return teamDocsEnabled(loadEnvironment(process.env));
}

/** The sections this server shows. */
export function visibleSections() {
  const team = teamEnabled();
  return sections.filter((s) => team || !s.team);
}

/** Whether this server shows the page at url. */
export function isVisible(url: string): boolean {
  return teamEnabled() || !isTeamUrl(url);
}

/** The page tree without the sections this server doesn't show, so nothing of them reaches a page. */
export function visibleTree(): PageTree.Root {
  const tree = source.getPageTree();
  if (teamEnabled()) return tree;
  // A folder is a team section's when any page in it is: its index may be its own or among its children.
  const team = (node: PageTree.Node): boolean =>
    node.type === "page"
      ? isTeamUrl(node.url)
      : node.type === "folder" && ((node.index !== undefined && team(node.index)) || node.children.some(team));
  const shows = (node: PageTree.Node) => !team(node);
  return { ...tree, children: tree.children.filter(shows) };
}
