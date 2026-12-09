export const appName = "Harbinger";

// Where each page's source lives, for its Edit button.
export const gitConfig = {
  user: "flagon-io",
  repo: "harbinger",
  branch: "main",
};

/** A page's source in GitHub's editor, from its file's path from the repository's root (repoPath in lib/source.ts). */
export function editUrl(repoPath: string): string {
  return `https://github.com/${gitConfig.user}/${gitConfig.repo}/edit/${gitConfig.branch}/${encodeURI(repoPath)}`;
}

/**
 * A page's source opened in the editor on this machine, from the repository's root on disk and its file's path from
 * there. Only for a site running locally, from a checkout: anywhere else there's no file to open.
 */
export function editorUrl(repoRoot: string, repoPath: string): string {
  const file = `${repoRoot.replaceAll("\\", "/").replace(/\/$/, "")}/${repoPath}`;
  return `vscode://file/${encodeURI(file)}`;
}
