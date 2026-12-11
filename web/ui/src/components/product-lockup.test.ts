// ProductLockup, rendered on the server as a page is: Harbinger's name is always written out, the slash is only drawn,
// never read or copied, and the element it's rendered as (a link home, a dialog's title) is called "Harbinger Docs".
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

const { ProductLockup, productLabel } = await import("./product-lockup.tsx");

const slashOf = (html: string) => html.match(/<span[^>]*data-slot="product-lockup-slash"[^>]*>([^<]*)<\/span>/);

test("the slash is hidden from assistive technology and can't be selected", () => {
  const html = renderToStaticMarkup(createElement(ProductLockup, { product: "Docs" }));
  const slash = slashOf(html);
  assert.ok(slash, html);
  assert.equal(slash[1], "/");
  assert.match(slash[0], /\baria-hidden="true"/);
  assert.match(slash[0], /class="[^"]*\bselect-none\b/);
});

test("the text left to copy or read is Harbinger's name, written in full, and the product's", () => {
  const html = renderToStaticMarkup(createElement(ProductLockup, { product: "Docs" }));
  // Everything but the slash and the mark's drawing: what a selection would copy.
  const text = html
    .replace(slashOf(html)![0], "")
    .replace(/<svg[\s\S]*?<\/svg>/g, "")
    .replace(/<[^>]+>/g, "");
  assert.equal(text, "Harbinger Docs");
});

test("rendered as a link, the link is called Harbinger and the product, and the mark isn't read twice", () => {
  const html = renderToStaticMarkup(
    createElement(ProductLockup, { product: "Docs", render: createElement("a", { href: "/", className: "flex" }) }),
  );
  const link = html.match(/^<a\b[^>]*>/)?.[0] ?? "";
  assert.match(link, /\baria-label="Harbinger Docs"/, html);
  assert.match(link, /\bhref="\/"/);
  assert.match(link, /class="[^"]*\bflex\b[^"]*\bfont-wordmark\b|class="[^"]*\bfont-wordmark\b[^"]*\bflex\b/);
  assert.match(html, /<svg[^>]*aria-hidden="true"/);
  assert.doesNotMatch(html, /role="img"/);
  assert.equal(productLabel("Status"), "Harbinger Status");
});

test("as a plain span, with nothing to label, the name says Harbinger and the mark is hidden", () => {
  const html = renderToStaticMarkup(createElement(ProductLockup, { product: "Status" }));
  assert.match(html, /^<span\b(?![^>]*aria-label)[^>]*>/);
  assert.match(html, /<svg[^>]*aria-hidden="true"/);
  assert.doesNotMatch(html, /role="img"/);
  assert.match(html, /<\/svg>Harbinger<span/);
  assert.match(html, />Status<\/span>$/);
});
