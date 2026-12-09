import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { test } from "node:test";

import { metadataProblems, staleAfter, staleness } from "./freshness.ts";
import { frontmatter } from "./links.ts";
import { contentRoots } from "./repo-docs.ts";

const today = new Date("2026-12-08T12:00:00Z");
const owner = "@flagon-io/docs";

test("a how-to page goes stale six months after its review, the day after its window ends", () => {
  assert.deepEqual(staleness({ kind: "how-to", owner, reviewed: "2026-06-08" }, today), { stale: false });
  assert.deepEqual(staleness({ kind: "how-to", owner, reviewed: "2026-06-07" }, today), {
    stale: true,
    due: "2026-12-07",
    months: 6,
  });
});

test("an explanation goes stale a year after its review", () => {
  assert.deepEqual(staleness({ kind: "explanation", owner, reviewed: "2025-12-08" }, today), { stale: false });
  assert.deepEqual(staleness({ kind: "explanation", owner, reviewed: "2025-12-07" }, today), {
    stale: true,
    due: "2026-12-07",
    months: 12,
  });
});

test("reference and tutorials never go stale, nor does a page without a well-formed date", () => {
  assert.deepEqual(staleness({ kind: "reference", owner, reviewed: "2020-01-01" }, today), { stale: false });
  assert.deepEqual(staleness({ kind: "tutorial", owner, reviewed: "2020-01-01" }, today), { stale: false });
  assert.deepEqual(staleness({ kind: "how-to", owner }, today), { stale: false });
  assert.deepEqual(staleness({ kind: "how-to", owner, reviewed: "last year" }, today), { stale: false });
});

test("a window counts whole months, past a short month's end", () => {
  assert.deepEqual(staleAfter(new Date("2026-08-31T00:00:00Z"), 6), new Date("2027-03-03T00:00:00Z"));
});

test("a stale page's metadata is still in order: going stale never fails a change", () => {
  assert.deepEqual(metadataProblems({ kind: "how-to", owner, reviewed: "2020-01-01" }, today), []);
});

test("a how-to or explanation page needs an owner and a review date; reference and tutorials only an owner", () => {
  assert.deepEqual(metadataProblems({ kind: "how-to" }, today), [
    "it has no owner",
    "as how-to, it needs the date it was last reviewed",
  ]);
  assert.deepEqual(metadataProblems({ kind: "explanation", owner }, today), [
    "as explanation, it needs the date it was last reviewed",
  ]);
  assert.deepEqual(metadataProblems({ kind: "reference", owner }, today), []);
  assert.deepEqual(metadataProblems({ kind: "tutorial", owner }, today), []);
  assert.deepEqual(metadataProblems({ kind: "reference" }, today), ["it has no owner"]);
});

test("a page's kind, owner and date must each be well formed", () => {
  assert.deepEqual(metadataProblems({ kind: "guide", owner: "docs team" }, today), [
    "its kind must be one of tutorial, how-to, reference, explanation",
    "its owner, docs team, isn't a GitHub user or team",
  ]);
  assert.deepEqual(metadataProblems({ kind: "reference", owner: "@someone", reviewed: "last week" }, today), [
    "its reviewed date, last week, isn't a date (YYYY-MM-DD)",
  ]);
  assert.deepEqual(metadataProblems({ kind: "reference", owner: "@someone", reviewed: "2026-02-30" }, today), [
    "its reviewed date, 2026-02-30, isn't a date (YYYY-MM-DD)",
  ]);
  assert.deepEqual(metadataProblems({ kind: "how-to", owner, reviewed: "2026-12-10" }, today), [
    "its reviewed date, 2026-12-10, is in the future",
  ]);
  // Tomorrow is today somewhere.
  assert.deepEqual(metadataProblems({ kind: "how-to", owner, reviewed: "2026-12-09" }, today), []);
});

// The site as it is: every page has a kind and an owner, and a date where its kind needs one. Whether any has gone
// stale is the weekly workflow's to report, never a reason to fail here.
test("every docs page has its kind, owner and review date, well formed", () => {
  const repo = join(import.meta.dirname, "..", "..", "..");
  const walk = (dir: string): string[] =>
    readdirSync(dir).flatMap((n) => (statSync(join(dir, n)).isDirectory() ? walk(join(dir, n)) : [join(dir, n)]));
  const problems = contentRoots
    .flatMap((root) => walk(join(repo, root)))
    .filter((file) => /\.mdx?$/.test(file))
    .flatMap((file) => {
      const name = relative(repo, file).replaceAll("\\", "/");
      return metadataProblems(frontmatter(readFileSync(file, "utf8")).data, new Date()).map((p) => `${name}: ${p}`);
    });
  assert.deepEqual(problems, []);
});
