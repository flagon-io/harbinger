// CSPProvider, rendered on the server as a page is: Base UI's inline script carries the nonce it's given, and Base UI
// writes no style element of its own (React would hoist it without the nonce; globals.css has its rule).
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { createElement, type ReactNode } from "react";
import { renderToString } from "react-dom/server";

import "../testing/tsx.ts";

const { CSPProvider } = await import("./csp-provider.tsx");
const { Slider } = await import("./ui/slider.tsx");
const { ScrollArea } = await import("./ui/scroll-area.tsx");

function render(nonce: string | undefined, children: ReactNode): string {
  return renderToString(createElement(CSPProvider, { nonce, children }));
}

test("a Slider's script before hydration carries the nonce", () => {
  const html = render("bm9uY2U=", createElement(Slider, { defaultValue: [30] }));
  const scripts = html.match(/<script\b[^>]*>/g) ?? [];
  assert.ok(scripts.length > 0, "the Slider wrote no script");
  for (const script of scripts) {
    assert.match(script, /\bnonce="bm9uY2U="/);
  }
});

test("a Scroll Area writes no style element, only the class globals.css styles", () => {
  const html = render("bm9uY2U=", createElement(ScrollArea, null, "content"));
  assert.doesNotMatch(html, /<style\b/);
  assert.match(html, /\bbase-ui-disable-scrollbar\b/);
  const css = readFileSync(new URL("../styles/globals.css", import.meta.url), "utf8");
  assert.match(css, /\.base-ui-disable-scrollbar\s*\{\s*scrollbar-width:\s*none;/);
  assert.match(css, /\.base-ui-disable-scrollbar::-webkit-scrollbar\s*\{\s*display:\s*none;/);
});
