import type * as PageTree from "fumadocs-core/page-tree";
import type { ReactNode } from "react";

import { Frame } from "@/components/site/columns";
import { DocsRail } from "@/components/site/sidebar";
import { sectionNodes } from "@/components/site/tree";
import { loadReference, withReference } from "@/lib/reference/load";
import { visibleTree } from "@/lib/team";

// How long the API's pages in the sidebar wait on the reference before going without it: while the API can't be read,
// every page's response would otherwise stay open as long as the reference keeps trying.
const referenceWaitMs = 2000;

// Every page in a section, the reference's among them: the frame, with the section's pages at the left. A layout keeps
// what it draws as you navigate beneath it, so the sidebar is drawn once and stays, scrolled where it was, from page to
// page (components/site/sidebar.tsx); each page draws the middle and the right (Content). The API's pages, which list
// the reference's, are handed over as a promise: the sidebar waits on it only on the API's own pages, and no page
// waits on it to show.
export default function DocsLayout({ children }: { children: ReactNode }) {
  const tree = visibleTree();
  const base = sectionNodes(tree, "/api");
  const api = Promise.race([
    loadReference().then((reference) => withReference(base, reference)),
    new Promise<PageTree.Node[]>((resolve) => setTimeout(resolve, referenceWaitMs, base)),
  ]);
  return <Frame rail={<DocsRail tree={tree} api={api} />}>{children}</Frame>;
}
