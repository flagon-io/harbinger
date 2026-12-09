import { statSync } from "node:fs";
import { relative, resolve } from "node:path";

import { type Lookup, resolveRepoLink } from "./repo-docs.ts";

// The remark plugin that rewrites a repository doc's relative links as it's compiled (lib/repo-docs.ts says where each
// goes), so the same file works on GitHub and on the site. repo is the repository's root.
interface Node {
  type: string;
  url?: string;
  children?: Node[];
}

export function remarkRepoLinks({ repo }: { repo: string }) {
  const lookup: Lookup = (path) => {
    try {
      return statSync(resolve(repo, path)).isDirectory() ? "dir" : "file";
    } catch {
      return undefined;
    }
  };
  return (tree: Node, file: { path?: string }) => {
    if (!file.path) return;
    const from = relative(repo, file.path).replaceAll("\\", "/");
    const visit = (node: Node) => {
      if ((node.type === "link" || node.type === "definition") && node.url) {
        node.url = resolveRepoLink(from, node.url, lookup) ?? node.url;
      }
      node.children?.forEach(visit);
    };
    visit(tree);
  };
}
