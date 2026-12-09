import assert from "node:assert/strict";
import { test } from "node:test";

import type * as PageTree from "fumadocs-core/page-tree";

import { menuGroups, menuPages } from "./menu.ts";
import { sections } from "./sections.ts";

const page = (name: string, url: string): PageTree.Item => ({ type: "page", name, url });

const tree: PageTree.Root = {
  name: "Docs",
  children: [
    { type: "folder", name: "Get started", index: page("Get started", "/get-started"), children: [] },
    {
      type: "folder",
      name: "API",
      index: page("The API", "/api"),
      children: [page("Reference", "/api/reference")],
    },
  ],
};

test("the menu groups the public sections, then the team's", () => {
  const groups = menuGroups(sections);
  assert.deepEqual(
    groups.map((g) => [g.label, g.sections.map((s) => s.title)]),
    [
      ["Docs", ["Get started", "Platform", "API", "Brand"]],
      ["Team", ["Product", "Engineering", "Design", "Design system"]],
    ],
  );
});

test("without the team's sections, as in production, the menu has no Team group", () => {
  const groups = menuGroups(sections.filter((s) => !s.team));
  assert.deepEqual(
    groups.map((g) => g.label),
    ["Docs"],
  );
});

test("the menu lists the section's pages from the tree when the page handed none over", () => {
  assert.deepEqual(
    menuPages(tree, "/api", null).map((n) => n.name),
    ["The API", "Reference"],
  );
});

test("the menu lists the page's own sidebar when it's the same section's, and the tree's when it's another's", () => {
  const shared = { section: "/api", nodes: [page("The API", "/api"), page("Overview", "/api/reference")] };
  assert.deepEqual(
    menuPages(tree, "/api", shared).map((n) => n.name),
    ["The API", "Overview"],
  );
  assert.deepEqual(
    menuPages(tree, "/get-started", shared).map((n) => n.name),
    ["Get started"],
  );
});
