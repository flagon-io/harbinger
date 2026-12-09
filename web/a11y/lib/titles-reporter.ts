import type { Reporter, TestCase, TestResult } from "@playwright/test/reporter";

import { loadAllowlist } from "./allowlist.ts";

// Every page's <title> is its own: two pages with one title can't be told apart in a tab, a history or a screen
// reader's list of windows. Each page's scan (scan.spec.ts) notes its title; once every page is in, this fails the run
// on a title two pages share, as the rule unique-title, which the allowlist can excuse for a page. The states of one
// page (pages.ts) may share theirs.
//
// CI scans in shards, each seeing some of the pages, then merges their reports (playwright merge-reports), where this
// sees every page. It fails by throwing: merge-reports ignores the status a reporter returns, and exits 0.
export default class TitlesReporter implements Reporter {
  private titles = new Map<string, Set<string>>();

  onTestEnd(test: TestCase, result: TestResult) {
    for (const note of result.annotations) {
      if (note.type !== "title" || !note.description) continue;
      const [page, title] = JSON.parse(note.description) as [string, string];
      const pages = this.titles.get(title) ?? new Set();
      pages.add(page);
      this.titles.set(title, pages);
    }
  }

  async onEnd(): Promise<void> {
    const excused = new Set(
      loadAllowlist()
        .filter((e) => e.rule === "unique-title")
        .map((e) => e.page),
    );
    const shared = [...this.titles].filter(([, pages]) => [...pages].filter((p) => !excused.has(p)).length > 1);
    if (shared.length === 0) return;
    const lines = shared.map(([title, pages]) => `  "${title}": ${[...pages].join(", ")}`);
    throw new Error(`unique-title: pages that share a <title>:\n${lines.join("\n")}`);
  }
}
