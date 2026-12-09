// The file behind a page, for the actions only the team uses (components/site/page-actions.tsx): Edit, Copy file path
// and, running locally, opening it in the editor. Decided here, by whether the page is in one of the team's sections,
// and nowhere else: a public page has no file, so its actions are only what any reader would use.
import { isTeamUrl } from "./sections.ts";
import { editorUrl, editUrl } from "./shared.ts";

/** A team page's file in the repository. */
export interface PageFile {
  /** its path from the repository's root: docs/engineering/web.md */
  path: string;
  /** GitHub's editor, opened at it */
  editUrl: string;
  /** the editor on this machine, opened at it: running locally only */
  editorUrl?: string;
}

/**
 * The file behind the page at url, or undefined for a public page. repoPath is its file from the repository's root
 * (repoPath in lib/source.ts); repoRoot, the repository on disk, given only where the site runs locally from a checkout.
 */
export function pageFile(url: string, repoPath: string, repoRoot?: string): PageFile | undefined {
  if (!isTeamUrl(url)) return undefined;
  return {
    path: repoPath,
    editUrl: editUrl(repoPath),
    ...(repoRoot && { editorUrl: editorUrl(repoRoot, repoPath) }),
  };
}
