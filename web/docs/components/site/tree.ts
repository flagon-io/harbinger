import type * as PageTree from "fumadocs-core/page-tree";

// The pages of the section at sectionUrl: its root folder's index, then its children.
export function sectionNodes(tree: PageTree.Root, sectionUrl: string): PageTree.Node[] {
  for (const node of tree.children) {
    if (node.type !== "folder") continue;
    const index = node.index?.url;
    const inside = (n: PageTree.Node): boolean =>
      n.type === "page"
        ? n.url === sectionUrl || n.url.startsWith(`${sectionUrl}/`)
        : n.type === "folder" && n.children.some(inside);
    if (index === sectionUrl || node.children.some(inside)) {
      return node.index ? [node.index, ...node.children] : node.children;
    }
  }
  return [];
}
