export const appName = "Harbinger";

// Where each page's source lives, for its "Edit on GitHub" link.
export const gitConfig = {
  user: "flagon-io",
  repo: "harbinger",
  branch: "main",
};

/** A page's source on GitHub, from its file's path from the repository's root (repoPath in lib/source.ts). */
export function editUrl(repoPath: string): string {
  return `https://github.com/${gitConfig.user}/${gitConfig.repo}/blob/${gitConfig.branch}/${encodeURI(repoPath)}`;
}
