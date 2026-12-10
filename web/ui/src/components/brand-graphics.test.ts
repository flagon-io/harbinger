// The brand's graphics, rendered on the server: each is decoration hidden from assistive technology, in the mark's
// color token (never a color of its own, so bone's deep shade and void's Acid come from the theme), measured in the
// module.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

const { Module, ModuleCorners, Scythe, Signal, scythe, scytheMeasures, signalRings } =
  await import("./brand-graphics.tsx");
const { brandModule, mark } = await import("../lib/brand.ts");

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

test("the corners are four hidden modules, never in the way of what's under them", () => {
  const html = render(createElement(ModuleCorners));
  assert.match(html, /^<div aria-hidden="true" class="[^"]*">/);
  assert.equal(html.match(/<span aria-hidden="true" class="[^"]*\bbg-mark\b/g)?.length, 4);
  assert.doesNotMatch(html, /<p>/);
  assert.ok(classes(html).has("pointer-events-none"), "never in the way of what's under it");
  assert.doesNotMatch(html, noColorOfItsOwn);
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

// A path's commands, and its numbers as points.
const commands = (d: string) => d.replace(/[^A-Za-z]/g, "");
type Point = { x: number; y: number };
const points = (d: string): Point[] => {
  const n = d.match(/-?[\d.]+/g)!.map(Number);
  return Array.from({ length: n.length / 2 }, (_, i) => ({ x: n[2 * i], y: n[2 * i + 1] }));
};
const distance = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y);
// The angle of the line from a to b, in degrees above level (y down).
const angle = (a: Point, b: Point) => (Math.atan2(a.y - b.y, b.x - a.x) * 180) / Math.PI;

test("the scythe's blade is the mark's own, every point in place, scaled and turned as one", () => {
  const markBlade = mark.d.slice(mark.d.lastIndexOf("M"));
  assert.equal(commands(scythe.blade), commands(markBlade), "the same heel, crescent, nick and hook");
  const [from, to] = [points(markBlade), points(scythe.blade)];
  assert.equal(to.length, from.length);
  // Turned and scaled as one shape: every distance between its points is the mark's, times the blade's scale.
  for (let i = 1; i < from.length; i++) {
    const ratio = distance(to[0], to[i]) / distance(from[0], from[i]);
    assert.ok(Math.abs(ratio - scytheMeasures.blade.scale) < 0.02, `point ${i} is at the blade's scale (${ratio})`);
  }
});

test("the scythe's snath is a module thick, and the blade leaves it at an elbow, as a real scythe's does", () => {
  assert.equal(scythe.width, brandModule.side);
  const [, control, top] = points(scythe.snath);
  const snathHeading = angle(control, top);
  const [heelTop, back] = points(scythe.blade);
  const elbow = snathHeading - angle(heelTop, back);
  assert.ok(Math.abs(elbow - scytheMeasures.blade.elbow) < 0.5, `the elbow is ${elbow} degrees`);
  assert.ok(elbow > 63 && elbow <= 90, "opened from the mark's own angle, toward a right angle");
  // On the streak's diagonal: up and to the right, neither level nor upright.
  assert.ok(snathHeading > 30 && snathHeading < 75, `the snath rises at ${snathHeading} degrees`);
  assert.equal(scythe.nibs.length, 2, "two grips");
});

test("the scythe is hidden decoration, in the mark's color, that moves only for someone who hasn't asked for less", () => {
  for (const html of [
    render(createElement(Scythe, { className: "h-36" })),
    render(createElement(Signal, { scythe: true, className: "w-96" })),
  ]) {
    assert.match(
      html,
      /^<svg aria-hidden="true" focusable="false" viewBox="[^"]+"[^>]* class="[^"]*\bpointer-events-none\b/,
    );
    assert.ok(classes(html).has("overflow-visible"), "its swing isn't clipped to its box");
    assert.doesNotMatch(html, noColorOfItsOwn);
    assert.doesNotMatch(html, /\bstyle=/, "no style attribute: the docs site's policy refuses them");
    assert.match(html, /<path d="[^"]+" fill="none" stroke-width="18" class="stroke-mark">/, "the snath");
    assert.match(html, /<rect x="-9" y="-9" width="18" height="18" class="fill-mark">/, "the module it rises from");
    const animated = html.match(/[\w:-]*animate-[\w-]+/g) ?? [];
    assert.deepEqual(
      [...new Set(animated)].sort(),
      ["motion-safe:animate-glint", "motion-safe:animate-reap", "motion-safe:animate-swing"],
      "every motion is motion-safe",
    );
    assert.match(html, /class="glint /, "the light's strip, off the blade when it isn't running");
  }
  assert.doesNotMatch(render(createElement(Signal)), /animate-|<path/, "the plain signal raises no scythe");
});

test("the scythe's motion is defined, and its light rests off the blade", () => {
  const css = readFileSync(new URL("../styles/globals.css", import.meta.url), "utf8");
  for (const name of ["swing", "glint", "reap"]) assert.match(css, new RegExp(`@keyframes ${name} \\{`), name);
  assert.match(css, /--animate-swing: swing /);
  assert.match(css, /--animate-glint: glint /);
  const rest = /@utility glint \{\s*clip-path: (polygon\([^)]*\) fill-box);/.exec(css)?.[1];
  assert.ok(rest, "the glint utility clips");
  const xs = rest
    .match(/-?[\d.]+%/g)!
    .filter((_, i) => i % 2 === 0)
    .map(parseFloat);
  assert.ok(Math.min(...xs) >= 100, "at rest the strip is past the blade's right edge");
  assert.match(css, /@utility animate-reap \{\s*@supports \(animation-timeline: scroll\(\)\)/);
});
