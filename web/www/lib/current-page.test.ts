import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { isCurrentPage } from "./current-page.ts";
import { mainLinks, publicPaths } from "./marketing.ts";

test("a link is current on its own page", () => {
  assert.equal(isCurrentPage("/pricing", "/pricing"), true);
  assert.equal(isCurrentPage("/pricing/", "/pricing"), true);
  assert.equal(isCurrentPage("/platform", "/pricing"), false);
});

test("a link is current anywhere in the section it heads, and only there", () => {
  assert.equal(isCurrentPage("/platform/modules", "/platform"), true);
  assert.equal(isCurrentPage("/platform/modules/records", "/platform"), true);
  assert.equal(isCurrentPage("/platforms", "/platform"), false, "a longer word is another page");
  assert.equal(isCurrentPage("/", "/platform"), false);
});

test("home is current only on itself", () => {
  assert.equal(isCurrentPage("/", "/"), true);
  assert.equal(isCurrentPage("/pricing", "/"), false);
});

test("a link off the site, the docs', is never current", () => {
  for (const docs of ["https://docs.useharbinger.com", "http://localhost:3001", "//docs.useharbinger.com"]) {
    for (const path of ["/", "/pricing", "/platform"]) {
      assert.equal(isCurrentPage(path, docs), false, `${docs} on ${path}`);
    }
  }
});

test("without a path yet, nothing is current", () => {
  assert.equal(isCurrentPage(null, "/pricing"), false);
});

test("on each of the site's pages, at most one of the header's links is current", () => {
  for (const path of publicPaths) {
    const current = mainLinks.filter((link) => isCurrentPage(path, link.href));
    assert.ok(current.length <= 1, `${path}: ${current.map((link) => link.label).join(", ")}`);
  }
  assert.deepEqual(
    mainLinks.filter((link) => isCurrentPage("/pricing", link.href)).map((link) => link.label),
    ["Pricing"],
  );
});

// The header and its menu mark the page with the rule; the docs are a plain link beside them, never marked.
test("the header and its menu mark the current page, and never the docs", () => {
  const layout = readFileSync(new URL("../app/(site)/layout.tsx", import.meta.url), "utf8");
  const menu = readFileSync(new URL("../app/(site)/site-menu.tsx", import.meta.url), "utf8");
  assert.match(layout, /<NavLink\b/);
  assert.match(menu, /isCurrentPage\(/);
  for (const source of [layout, menu]) {
    const docs = source.match(/<a href=\{docs(?:Url)?\}[^>]*>/);
    assert.ok(docs, "the docs are a plain link");
    assert.doesNotMatch(docs[0], /aria-current/);
  }
});
