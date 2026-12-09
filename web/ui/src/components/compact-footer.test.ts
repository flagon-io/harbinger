// CompactFooter, rendered on the server: the mark is the way home and is named once, the fine print is a labelled
// nav of the links it's given, and the copyright is this year's. Where it all sits is the a11y suite's to see.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

const { CompactFooter } = await import("./compact-footer.tsx");
const { mark } = await import("../lib/brand.ts");

const links = [
  { label: "Terms", href: "https://example.test/terms" },
  { label: "Privacy", href: "https://example.test/privacy" },
];
const html = renderToStaticMarkup(createElement(CompactFooter, { home: "https://example.test", links }));

test("the mark links home and is named Harbinger once", () => {
  const home = /<a href="https:\/\/example\.test"([^>]*)>([\s\S]*?)<\/a>/.exec(html);
  assert.ok(home, html);
  assert.match(home[1], /aria-label="Harbinger"/);
  // The drawing says nothing of its own, so the link's name isn't read twice.
  assert.match(home[2], /^<svg[^>]*aria-hidden="true"/);
  assert.doesNotMatch(home[2], /<title>|role="img"|aria-label=/);
  assert.equal(html.match(/Harbinger/g)?.length, 1, html);
});

test("the mark is the full drawing, muted, in the brand's color on hover and focus, with a ring", () => {
  // A CSS length, never a number under 24, which would draw the 16-pixel hinted version.
  assert.ok(html.includes(`<svg viewBox="0 0 ${mark.width} ${mark.height}"`), html);
  assert.match(html, /<svg viewBox="[^"]*"[^>]*style="width:calc\(1\.25rem/);
  assert.match(html, /<a href="https:\/\/example\.test"[^>]*class="[^"]*\bhover:text-brand\b[^"]*"/);
  assert.match(html, /<a href="https:\/\/example\.test"[^>]*class="[^"]*\bfocus-visible:text-brand\b[^"]*"/);
  assert.match(html, /<a href="https:\/\/example\.test"[^>]*class="[^"]*\bfocus-visible:ring-3\b[^"]*"/);
});

test("the fine print is a nav labelled as such, of the links given, in order", () => {
  const nav = /<nav aria-label="Fine print"[^>]*>([\s\S]*?)<\/nav>/.exec(html);
  assert.ok(nav, html);
  const found = [...nav[1].matchAll(/<a href="([^"]+)"[^>]*>([^<]+)<\/a>/g)].map((m) => [m[2], m[1]]);
  assert.deepEqual(
    found,
    links.map((l) => [l.label, l.href]),
  );
});

test("the copyright is this year's, and the mark is centered between it and the fine print", () => {
  assert.match(
    html,
    new RegExp(`<p[^>]*>© <span class="tabular-nums">${new Date().getFullYear()}</span> Flagon, Inc\\.</p>`),
  );
  // Three columns, the outer two equal, so the middle one is the true center.
  assert.match(html, /\bmd:grid-cols-\[1fr_auto_1fr\]/);
  // In reading order copyright, mark, fine print; on a phone the mark comes first.
  assert.ok(html.indexOf("<p") < html.indexOf("<svg") && html.indexOf("<svg") < html.indexOf("<nav"), html);
  assert.match(html, /<a href="https:\/\/example\.test"[^>]*class="[^"]*\border-first\b[^"]*\bmd:order-0\b/);
});

test("it's the page's footer, unless it's the last row of a larger one", () => {
  assert.match(html, /^<footer class="border-t">[\s\S]*<\/footer>$/);
  const row = renderToStaticMarkup(createElement(CompactFooter, { home: "/", links, as: "div" }));
  assert.match(row, /^<div class="border-t">[\s\S]*<\/div>$/);
  assert.doesNotMatch(row, /<footer/);
});

test("the year can be given, or held by invisible digits of the same width until it's known", () => {
  const given = renderToStaticMarkup(createElement(CompactFooter, { home: "/", links, year: 2031 }));
  assert.match(given, /© <span class="tabular-nums">2031<\/span> Flagon, Inc\./);
  const pending = renderToStaticMarkup(createElement(CompactFooter, { home: "/", links, year: null }));
  assert.match(pending, /© <span class="tabular-nums"><span class="invisible">0000<\/span><\/span> Flagon, Inc\./);
});
