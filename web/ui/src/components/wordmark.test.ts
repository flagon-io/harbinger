// Wordmark, rendered on the server as a page is: the lockup leaves the name one word, "Harbinger", written out in
// full, to read, copy, find and index, and the mark is only ever drawn. The card draws the same lockup
// (lib/og-image.test.ts).
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

const { Wordmark } = await import("./wordmark.tsx");

// What a screen reader reads, or a selection copies: the text, the mark's drawing left out.
const textOf = (html: string) => html.replace(/<svg[\s\S]*?<\/svg>/g, "").replace(/<[^>]+>/g, "");

test("the lockup reads and copies as the one word Harbinger, written out in full", () => {
  const html = renderToStaticMarkup(createElement(Wordmark));
  assert.equal(textOf(html), "Harbinger");
  // One text node: a screen reader never reads a letter apart from the rest.
  assert.equal(html.match(/>[^<]+</g)?.length, 1, html);
  // Every letter drawn: none of them hidden behind the mark.
  assert.doesNotMatch(html, /first-letter|text-transparent/);
});

test("the lockup's mark is hidden from assistive technology, so the name is said once", () => {
  const html = renderToStaticMarkup(createElement(Wordmark));
  assert.match(html, /<svg[^>]*aria-hidden="true"/);
  assert.doesNotMatch(html, /role="img"|aria-label=/);
});

test("decorative hides the lockup, where a label beside it says the name", () => {
  const html = renderToStaticMarkup(createElement(Wordmark, { decorative: true }));
  assert.match(html, /^<span[^>]*aria-hidden="true"/);
});
