import history from "../.page-history.json";

// Who wrote a page and who last changed it, from git (scripts/page-history.mjs), by its file from the repository's root
// (repoPath in lib/source.ts). Empty where the history couldn't be read: the page shows no credits rather than wrong
// ones.
export interface Change {
  /** when, ISO 8601 */
  date: string;
  /** the author's name, as git has it */
  author: string;
}

export interface PageHistory {
  created: Change;
  updated: Change;
}

export function historyOf(path: string): PageHistory | undefined {
  return (history as Record<string, PageHistory>)[path];
}
