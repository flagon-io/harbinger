// ThemeProvider, rendered on the server as a page is: both its inline scripts, the one adopting the shared cookie and
// next-themes' own, carry the response's nonce, or the Content-Security-Policy refuses them.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToString } from "react-dom/server";

import "../testing/tsx.ts";

const { ThemeProvider } = await import("./theme-provider.tsx");

test("each of the theme's scripts carries the nonce", () => {
  const html = renderToString(createElement(ThemeProvider, { nonce: "bm9uY2U=", children: "page" }));
  const scripts = html.match(/<script\b[^>]*>/g) ?? [];
  assert.equal(scripts.length, 2, html);
  for (const script of scripts) {
    assert.match(script, /\bnonce="bm9uY2U="/);
  }
  assert.match(html, /harbinger-theme=/);
});
