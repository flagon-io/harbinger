// The sidebar is the docs' layout's, never a page's. A layout keeps what it draws as you navigate beneath it, and a
// page is drawn afresh at every address, so a sidebar a page draws starts at the top of its list on every page: the
// long design system's list most of all. These hold it where it stays.
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join, relative } from "node:path";
import { test } from "node:test";

const docs = join(import.meta.dirname, "..", "app", "(docs)");

function pagesUnder(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((e) =>
    e.isDirectory() ? pagesUnder(join(dir, e.name)) : e.name === "page.tsx" ? [join(dir, e.name)] : [],
  );
}

test("the docs' layout draws the sidebar, in the frame", () => {
  const layout = readFileSync(join(docs, "layout.tsx"), "utf8");
  assert.match(layout, /<Frame rail=\{<DocsRail /);
});

test("no page under it draws a sidebar or a frame of its own", () => {
  const pages = pagesUnder(docs);
  assert.ok(pages.length >= 3, "the docs' pages aren't where this test looks: have they moved?");
  const drawing = pages.filter((p) => /\b(DocsRail|SidebarNav|Frame|Columns)\b/.test(readFileSync(p, "utf8")));
  assert.deepEqual(
    drawing.map((p) => relative(docs, p)),
    [],
  );
});

test("nor does the reference's shell, which its pages are drawn in", () => {
  const shell = readFileSync(join(import.meta.dirname, "..", "components", "reference", "shell.tsx"), "utf8");
  assert.doesNotMatch(shell, /\b(DocsRail|SidebarNav|Frame|Columns)\b/);
});
