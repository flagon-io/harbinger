// Tile, rendered on the server, and the rule in globals.css that colors it: a tile's field and its letter are set
// together, outside any layer, for each tone, so a highlighted row (a menu item's focus:**:text-accent-foreground)
// can't recolor the letter alone. The running check, a hovered row's tile keeping its color, is the a11y suite's.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

const { Tile } = await import("./tile.tsx");

const css = readFileSync(join(import.meta.dirname, "..", "styles", "globals.css"), "utf8");

test("a tile says its tone, and has no color class of its own for a row to fight", () => {
  for (const tone of ["brand", "tint"] as const) {
    const html = renderToStaticMarkup(createElement(Tile, { tone, children: "N" }));
    assert.match(html, new RegExp(`data-tile="${tone}"`));
    assert.doesNotMatch(html, /class="[^"]*\b(bg|text)-(brand|accent)/, html);
  }
  assert.match(renderToStaticMarkup(createElement(Tile, { children: "N" })), /data-tile="brand"/);
});

test("each tone sets its field and its letter, and everything inside the letter, outside any layer", () => {
  // At the start of a line: a rule inside a layer's block is indented, so these are outside any.
  for (const [tone, bg, fg] of [
    ["brand", "--brand", "--brand-foreground"],
    ["tint", "--brand-tint", "--brand"],
  ]) {
    assert.match(css, new RegExp(`^\\[data-tile="${tone}"\\] \\{\\n  background-color: var\\(${bg}\\);`, "m"));
    assert.match(
      css,
      new RegExp(`^\\[data-tile="${tone}"\\],\\n\\[data-tile="${tone}"\\] \\* \\{\\n  color: var\\(${fg}\\);`, "m"),
    );
  }
});
