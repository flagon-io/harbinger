// Wordmark, rendered on the server as a page is: the lockup and the lead lockup both leave the name one word,
// "Harbinger", to read, copy, find and index, and the mark is only ever drawn. Where the lead lockup's letters land is
// checked in a browser (web/a11y's brand.spec.ts) and on the card (lib/og-image.test.ts).
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

const { Wordmark } = await import("./wordmark.tsx");
const { leadLayout } = await import("../lib/brand.ts");

// What a screen reader reads, or a selection copies: the text, the mark's drawing left out.
const textOf = (html: string) => html.replace(/<svg[\s\S]*?<\/svg>/g, "").replace(/<[^>]+>/g, "");

for (const lead of [false, true]) {
  const name = lead ? "the lead lockup" : "the lockup";

  test(`${name} reads and copies as the one word Harbinger`, () => {
    const html = renderToStaticMarkup(createElement(Wordmark, { lead }));
    assert.equal(textOf(html), "Harbinger");
    // One text node: a screen reader never reads the H apart from the rest.
    assert.equal(html.match(/>[^<]+</g)?.length, 1, html);
  });

  test(`${name}'s mark is hidden from assistive technology, so the name is said once`, () => {
    const html = renderToStaticMarkup(createElement(Wordmark, { lead }));
    assert.match(html, /<svg[^>]*aria-hidden="true"/);
    assert.doesNotMatch(html, /role="img"|aria-label=/);
  });
}

test("the lead lockup's H is there to read but not to see, its margin setting the A past the blade's tip", () => {
  const html = renderToStaticMarkup(createElement(Wordmark, { lead: true }));
  assert.match(html, /^<span[^>]*data-lead="true"/);
  const word = /<span data-slot="wordmark-word" class="([^"]*)" style="([^"]*)">Harbinger<\/span>/.exec(html);
  assert.ok(word, html);
  assert.match(word[1], /\bfirst-letter:text-transparent\b/);
  assert.match(word[1], /\bfirst-letter:me-\(--wordmark-h-margin\)/);
  // Drawn back under the mark, by the mark's width, so the H sits where the mark is.
  const { markWidth, hMargin } = leadLayout();
  assert.ok(word[2].includes(`margin-inline-start:-${markWidth}cap`), word[2]);
  assert.ok(word[2].includes(`--wordmark-h-margin:calc(${hMargin}cap - var(--tracking-wide))`), word[2]);
  // The mark, in flow before it, sets the lockup on the text's baseline as the lockup's does.
  assert.match(html, /<svg[^>]*style="width:calc\(1\.3cap/);
});

test("decorative hides the lead lockup too, where a label beside it says the name", () => {
  const html = renderToStaticMarkup(createElement(Wordmark, { lead: true, decorative: true }));
  assert.match(html, /^<span[^>]*aria-hidden="true"/);
});
