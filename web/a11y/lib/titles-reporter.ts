import type { FullResult, Reporter, TestCase, TestResult } from "@playwright/test/reporter";

import { loadAllowlist } from "./allowlist.ts";

// Every page's <title> is its own: two pages with one title can't be told apart in a tab, a history or a screen
// reader's list of windows. Each page's scan (scan.spec.ts) notes its title; once every page is in, this fails the run
// on a title two pages share, as the rule unique-title, which the allowlist can excuse for a page. The states of one
// page (pages.ts) may share theirs.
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

  async onEnd(result: FullResult): Promise<{ status?: FullResult["status"] } | undefined> {
    const excused = new Set(
      loadAllowlist()
        .filter((e) => e.rule === "unique-title")
        .map((e) => e.page),
    );
    const shared = [...this.titles].filter(([, pages]) => [...pages].filter((p) => !excused.has(p)).length > 1);
    if (shared.length === 0) return;
    console.error("\nunique-title: pages that share a <title>:");
    for (const [title, pages] of shared) {
      console.error(`  "${title}": ${[...pages].join(", ")}`);
    }
    return { status: result.status === "passed" ? "failed" : result.status };
  }
}
