// The brand's graphics, rendered on the server: each is decoration hidden from assistive technology, in the mark's
// color token (never a color of its own, so bone's deep shade and void's Acid come from the theme), measured in the
// module; the corners' metadata is the one part that's read.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

const { Module, ModuleCorners, Signal, signalRings } = await import("./brand-graphics.tsx");
const { brandModule } = await import("../lib/brand.ts");

const render = (element: React.ReactElement) => renderToStaticMarkup(element);
const noColorOfItsOwn = /#[0-9a-f]{3,6}\b|oklch|rgb|hsl/i;

// The classes on the first element with a class, as a set: their order is Prettier's.
const classes = (html: string) => new Set(/class="([^"]*)"/.exec(html)![1].split(" "));

test("a module is a hidden square in the mark's color, 18 pixels unless sized", () => {
  const html = render(createElement(Module));
  assert.match(html, /^<span aria-hidden="true" class="[^"]*"><\/span>$/);
  assert.deepEqual(classes(html), new Set(["bg-mark", "block", "size-4.5", "shrink-0"]));
  const sized = classes(render(createElement(Module, { className: "size-2" })));
  assert.ok(sized.has("size-2") && !sized.has("size-4.5"), "sized by className");
});

test("the corners are four hidden modules, with the metadata between the bottom two, read", () => {
  const html = render(createElement(ModuleCorners, { start: "Staging · iad", end: "MIT" }));
  assert.equal(html.match(/<span aria-hidden="true" class="[^"]*\bbg-mark\b/g)?.length, 4);
  const meta = /<div class="([^"]*)"><p>Staging · iad<\/p><p>MIT<\/p><\/div>/.exec(html);
  assert.ok(meta, "the lines, between the bottom two");
  for (const c of ["font-mono", "text-muted-foreground", "uppercase"]) assert.ok(meta[1].split(" ").includes(c), c);
  assert.ok(classes(html).has("pointer-events-none"), "never in the way of what's under it");
  assert.doesNotMatch(html, noColorOfItsOwn);
});

test("without metadata, the corners are the modules alone", () => {
  const html = render(createElement(ModuleCorners));
  assert.doesNotMatch(html, /<p>/);
  assert.equal(html.match(/bg-mark/g)?.length, 4);
});

test("the signal is a hidden drawing: a module and four rings, spreading, thinning and fading outward", () => {
  const html = render(createElement(Signal, { className: "size-96" }));
  assert.match(
    html,
    /^<svg aria-hidden="true" focusable="false" viewBox="[^"]+" fill="none" class="pointer-events-none size-96">/,
  );
  assert.doesNotMatch(html, noColorOfItsOwn);
  const s = brandModule.side;
  assert.match(html, new RegExp(`<rect x="${-s / 2}" y="${-s / 2}" width="${s}" height="${s}" class="fill-mark">`));
  assert.equal(html.match(/stroke-width=/g)?.length, 4);

  assert.equal(signalRings[0].className, "stroke-mark", "the innermost ring in the mark's color");
  const opacity = (c: string) => (c === "stroke-mark" ? 100 : Number(c.split("/")[1]));
  const edges = [s / 2, ...signalRings.map((ring) => ring.half)];
  const gaps = edges.slice(1).map((edge, i) => edge - edges[i]);
  for (let i = 1; i < signalRings.length; i++) {
    const [inner, outer] = [signalRings[i - 1], signalRings[i]];
    assert.ok(gaps[i] > gaps[i - 1], `ring ${i + 1} is further out than the last gap`);
    assert.ok(outer.width < inner.width, `ring ${i + 1} is thinner`);
    assert.ok(opacity(outer.className) < opacity(inner.className), `ring ${i + 1} is fainter`);
  }
});
