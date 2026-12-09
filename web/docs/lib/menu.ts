import type * as PageTree from "fumadocs-core/page-tree";

import { sectionNodes } from "../components/site/tree.ts";
import type { Section } from "./sections.ts";

// What the phone's menu lists (components/site/mobile-nav.tsx): the sections in two groups, the public ones then the
// team's, an empty group left out; and the current section's pages.

export type MenuGroup = { label: string; sections: Section[] };

/** The sections, grouped as the menu shows them: Docs, then Team where the team's sections show. */
export function menuGroups(sections: readonly Section[]): MenuGroup[] {
  return [
    { label: "Docs", sections: sections.filter((s) => !s.team) },
    { label: "Team", sections: sections.filter((s) => s.team) },
  ].filter((g) => g.sections.length > 0);
}

/**
 * The pages of the section at sectionUrl: the sidebar the page showing handed over when it's that section's (the API's
 * lists the reference's pages too), or else the section's pages from the tree.
 */
export function menuPages(
  tree: PageTree.Root,
  sectionUrl: string,
  shared: { section: string; nodes: PageTree.Node[] } | null,
): PageTree.Node[] {
  return shared?.section === sectionUrl ? shared.nodes : sectionNodes(tree, sectionUrl);
}
