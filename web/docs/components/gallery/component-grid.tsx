import type * as PageTree from "fumadocs-core/page-tree";
import Link from "next/link";

import { source } from "@/lib/source";

/** The components' folder: its pages are grouped by the separators in its meta.json, which lists its index first. */
export const componentsUrl = "/design-system/components";

function componentsFolder(nodes: PageTree.Node[]): PageTree.Folder | undefined {
  for (const node of nodes) {
    if (node.type !== "folder") continue;
    if (node.children.some((n) => n.type === "page" && n.url === componentsUrl)) return node;
    const inner = componentsFolder(node.children);
    if (inner) return inner;
  }
  return undefined;
}

/** The pages under each of the components' separators, in the sidebar's order. */
export function componentGroups(): Map<string, PageTree.Item[]> {
  const groups = new Map<string, PageTree.Item[]>();
  let current = "";
  for (const node of componentsFolder(source.getPageTree().children)?.children ?? []) {
    if (node.type === "separator") {
      current = String(node.name ?? "");
      groups.set(current, []);
    } else if (node.type === "page") {
      groups.get(current)?.push(node);
    }
  }
  return groups;
}

// One group of the components index: a card each, its name and what it's for, as the sidebar lists them, so the
// index can never disagree with it. The page gives the group's heading, so it's in the table of contents.
export function ComponentGrid({ group }: { group: string }) {
  const pages = componentGroups().get(group);
  if (!pages) throw new Error(`The components' meta.json has no group "${group}"`);
  return (
    <ul className="grid gap-3 not-prose sm:grid-cols-2">
      {pages.map((node) => {
        const page = source.getPage(node.url.slice(1).split("/"));
        return (
          <li key={node.url}>
            <Link
              href={node.url}
              className="flex h-full flex-col gap-1 rounded-xl border bg-card p-4 transition-colors hover:border-foreground/20 hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none"
            >
              <span className="text-sm font-medium text-foreground">{node.name}</span>
              <span className="text-sm text-muted-foreground">{page?.data.description}</span>
            </Link>
          </li>
        );
      })}
    </ul>
  );
}
