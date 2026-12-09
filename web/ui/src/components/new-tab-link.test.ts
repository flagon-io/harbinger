// NewTabLink, rendered on the server: it opens a new tab without handing the new page this one, and tells everyone it
// will, the arrow for the eye and the words for a screen reader.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

const { NewTabLink } = await import("./new-tab-link.tsx");

const html = renderToStaticMarkup(
  createElement(NewTabLink, { href: "https://example.com/", className: "underline", children: "Join us" }),
);

test("a new-tab link opens a new tab, with no handle on this page and no referrer", () => {
  assert.match(
    html,
    /^<a href="https:\/\/example\.com\/" class="underline" target="_blank" rel="noopener noreferrer">/,
  );
});

test("a new-tab link says so: hidden words for a screen reader, after the label, and an arrow hidden from it", () => {
  assert.match(html, /Join us<svg [^>]*aria-hidden="true"/);
  assert.match(html, /<span class="sr-only"> \(opens in a new tab\)<\/span><\/a>$/);
});

test("a caller can't open it in this tab or drop its rel", () => {
  const props = { href: "/x", target: "_self", rel: "opener", children: "x" } as never;
  const forced = renderToStaticMarkup(createElement(NewTabLink, props));
  assert.match(forced, /target="_blank" rel="noopener noreferrer"/);
});
