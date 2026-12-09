import history from "../.page-history.json";
import type { Change } from "./git-history.ts";

// Who wrote a page and who last changed it, from git (scripts/page-history.mjs), by its file from the repository's root
// (repoPath in lib/source.ts). Empty where the history couldn't be read: the page shows no credits rather than wrong
// ones. lib/credits.ts says how they're shown.

export interface PageHistory {
  created: Change;
  updated: Change;
}

export function historyOf(path: string): PageHistory | undefined {
  return (history as Record<string, PageHistory>)[path];
}
