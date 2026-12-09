// The site's pages come from two places: its own content (content/docs, the public sections and anything written for
// the site alone), and the repository's docs/ folder, where each folder is one of the team's sections, written as plain
// markdown that reads the same on GitHub. Its links are relative, as GitHub follows them; the site rewrites each as it
// compiles a page (lib/remark-repo-links.ts): a link to another page, in docs/ or content/docs, becomes that page's
// address here, and a link to anything else in the repository goes to it on GitHub. links.test.ts checks the result.
import { posix } from "node:path";

import { pageUrl } from "./links.ts";
import { gitConfig } from "./shared.ts";

/** Where the pages are, each folder from the repository's root. */
export const contentRoots = ["web/docs/content/docs", "docs"] as const;

/** Whether a path in the repository is a file, a folder, or nothing. */
export type Lookup = (repoPath: string) => "file" | "dir" | undefined;

/** A file or folder in the repository, on GitHub. */
export function githubUrl(repoPath: string, kind: "file" | "dir" = "file"): string {
  const { user, repo, branch } = gitConfig;
  return `https://github.com/${user}/${repo}/${kind === "dir" ? "tree" : "blob"}/${branch}/${encodeURI(repoPath)}`;
}

/**
 * Where a relative link in a doc under docs/ goes on the site, or undefined for a link that needs nothing done (an
 * address, a path from the site's root, an anchor on the same page, or one leaving the repository). from is the doc's
 * path from the repository's root. A page, or a folder of them, is its page here; anything else is on GitHub.
 */
export function resolveRepoLink(from: string, href: string, lookup: Lookup): string | undefined {
  if (href === "" || href.startsWith("/") || href.startsWith("#") || /^[a-z][a-z0-9+.-]*:/i.test(href)) return;
  const at = href.search(/[?#]/);
  const [path, rest] = at === -1 ? [href, ""] : [href.slice(0, at), href.slice(at)];
  const hash = rest.includes("#") ? rest.slice(rest.indexOf("#")) : "";
  let target: string;
  try {
    target = posix.normalize(posix.join(posix.dirname(from), decodeURI(path))).replace(/\/$/, "");
  } catch {
    return;
  }
  if (target === ".." || target.startsWith("../")) return;
  const kind = lookup(target);
  for (const root of contentRoots) {
    if (!target.startsWith(`${root}/`)) continue;
    const page = target.slice(root.length + 1);
    if (/\.mdx?$/.test(page)) return `${pageUrl(page)}${hash}`;
    if (kind === "dir") return `${pageUrl(`${page}/index.md`)}${hash}`;
  }
  return `${githubUrl(target, kind ?? "file")}${hash}`;
}
