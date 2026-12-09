// The brand's loud pieces, rendered: what assistive technology hears of each (the streak and a card's drawing nothing,
// a mock its label, the band its heading), each reading the brand's tokens, never a color of its own.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "@harbinger/ui/testing/tsx";

const { Band, Checks, FeatureCard, Mock, Streak } = await import("./flare.tsx");

const render = (element: React.ReactElement) => renderToStaticMarkup(element);

test("the streak is decoration, drawn from the brand's own stroke, sweeping in", () => {
  const html = render(createElement(Streak, { className: "h-40" }));
  assert.match(html, /^<div aria-hidden="true" class="[^"]*"><\/div>$/);
  const classes = /class="([^"]*)"/.exec(html)![1].split(" ");
  for (const c of ["streak", "animate-sweep", "h-40"]) assert.ok(classes.includes(c), c);
  assert.doesNotMatch(html, /#[0-9a-f]{3,6}|oklch/i, "no color of its own");
});

test("the band is a section named by its heading, in the band's colors", () => {
  const html = render(createElement(Band, { id: "switched-on", title: "Turn on what you need.", lede: "One switch." }));
  assert.match(html, /^<section id="switched-on" aria-labelledby="switched-on-title" class="[^"]*\bband-field\b/);
  assert.match(html, /<h2 id="switched-on-title" class="[^"]*type-display[^"]*">Turn on what you need\.<\/h2>/);
});

test("a mock is a picture with a label, dark whatever the theme", () => {
  const html = render(Mock({ label: "An example workspace's contacts", children: "Mara Ellis" }));
  assert.match(html, /^<div role="img" aria-label="An example workspace&#x27;s contacts" class="dark /);
});

test("a card's drawing is hidden from assistive technology; its heading isn't", () => {
  const html = render(
    createElement(FeatureCard, { title: "Workspaces, really isolated", body: "Kept apart.", drawing: "404" }),
  );
  assert.match(html, /<div aria-hidden="true" class="dark [^"]*">404<\/div>/);
  assert.match(html, /<h3 class="[^"]*">Workspaces, really isolated<\/h3>/);
});

test("checks are a list, each mark hidden, in the signal unless on the band", () => {
  const page = render(createElement(Checks, { items: ["One", "Two"] }));
  assert.equal(page.match(/<li /g)?.length, 2);
  assert.equal(page.match(/<svg [^>]*\btext-brand\b[^>]*aria-hidden="true"/g)?.length, 2);
  assert.doesNotMatch(render(createElement(Checks, { items: ["One"], onBand: true })), /text-brand/);
});
