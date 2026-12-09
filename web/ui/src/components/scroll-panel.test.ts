// ScrollPanel, rendered on the server as a page is: shadcn's Scroll Area, laid out to cap at its className's height,
// and keeping a scroll that reaches its end from carrying on to the page.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

const { ScrollPanel } = await import("./scroll-panel.tsx");

const html = renderToStaticMarkup(createElement(ScrollPanel, { className: "max-h-72" }, "Pages"));
const root = html.match(/<div[^>]*data-slot="scroll-area"[^>]*>/)?.[0] ?? "";

test("it's shadcn's Scroll Area, with what's in it in the viewport", () => {
  assert.ok(root, html);
  assert.match(html, /data-slot="scroll-area-viewport"[^>]*>Pages</);
});

test("a column with its cap, so the viewport shrinks to it", () => {
  for (const name of ["flex", "flex-col", "max-h-72"])
    assert.match(root, new RegExp(`class="[^"]*(?<=["\\s])${name}(?=["\\s])`));
});

test("its viewport stops a scroll at its ends", () => {
  assert.match(root, /\*:data-\[slot=scroll-area-viewport\]:overscroll-contain/);
});
