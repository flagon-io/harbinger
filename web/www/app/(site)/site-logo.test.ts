// The site header's logo: the full lockup from sm up, the mark alone below it, each named, and never both shown.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "@harbinger/ui/testing/tsx";

const { SiteLogo } = await import("./site-logo.tsx");

const html = renderToStaticMarkup(createElement(SiteLogo));
const [lockup, mark] = html.split(/(?=<svg\b[^>]*role="img")/);

test("the full lockup shows from sm up, and is hidden below it", () => {
  assert.match(lockup, /^<span\b[^>]*class="[^"]*\bmax-sm:hidden\b/, html);
  assert.doesNotMatch(lockup, /(?<![:\w-])sm:hidden\b/);
  assert.match(lockup, />Harbinger<\/span>$/, "the lockup's name is its text");
});

test("the mark alone shows below sm, and is hidden from it up", () => {
  assert.ok(mark, html);
  assert.match(mark, /^<svg\b[^>]*class="[^"]*(?<![:\w-])sm:hidden\b/);
  assert.doesNotMatch(mark, /max-sm:hidden/);
});

test("the mark alone is named as the way home, and the lockup by its word", () => {
  assert.match(mark, /\baria-label="Harbinger home"/);
  assert.match(mark, /<title>Harbinger home<\/title>/);
  // The lockup's own mark is hidden, so from sm up the link is named by the word alone.
  assert.match(lockup, /<svg\b[^>]*aria-hidden="true"/);
});
