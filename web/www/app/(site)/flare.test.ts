// The pieces the pages draw with, rendered: shadcn's type and buttons, what assistive technology hears of each (a
// card's drawing nothing, a mock its label), each reading the design system's tokens, never a color of its own.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "@harbinger/ui/testing/tsx";

const { buttonLink, Checks, FeatureCard, heading, lead, Mock } = await import("./flare.tsx");

const render = (element: React.ReactElement) => renderToStaticMarkup(element);

test("headings are shadcn's typography: semibold and tight, never the display face or capitals", () => {
  for (const classes of [...Object.values(heading), lead]) {
    assert.doesNotMatch(classes, /\b(type-display|font-display|leading-display|uppercase|tracking-widest)\b/);
    assert.doesNotMatch(classes, /#[0-9a-f]{3,6}|oklch/i, "no color of its own");
  }
  for (const classes of Object.values(heading)) assert.match(classes, /\bfont-semibold\b.*\btracking-tight\b/);
  assert.match(heading.hero, /\btext-4xl\b.*\blg:text-5xl\b/);
  assert.match(heading.section, /\btext-3xl\b/);
  assert.match(lead, /\btext-xl\b.*\btext-muted-foreground\b/);
});

test("a button link is shadcn's large button, a finger's 44 pixels tall on a phone", () => {
  const primary = buttonLink().split(" ");
  for (const c of ["bg-primary", "h-10", "max-md:h-11"]) assert.ok(primary.includes(c), c);
  const outline = buttonLink("outline").split(" ");
  for (const c of ["border-border", "bg-background", "max-md:h-11"]) assert.ok(outline.includes(c), c);
  assert.doesNotMatch(buttonLink(), /\bcta\b/);
});

test("a mock is a picture with a label, dark whatever the theme", () => {
  const html = render(Mock({ label: "An example workspace's contacts", children: "Mara Ellis" }));
  assert.match(html, /^<div role="img" aria-label="An example workspace&#x27;s contacts" class="dark /);
});

test("a feature card is shadcn's card; its drawing is hidden from assistive technology, its heading isn't", () => {
  const html = render(
    createElement(FeatureCard, { title: "Workspaces, really isolated", body: "Kept apart.", drawing: "404" }),
  );
  assert.match(html, /<div data-slot="card"/);
  assert.match(html, /<div aria-hidden="true" class="dark [^"]*">404<\/div>/);
  assert.match(html, /<h3 class="[^"]*">Workspaces, really isolated<\/h3>/);
});

test("checks are a list, each mark hidden, in the primary color", () => {
  const page = render(createElement(Checks, { items: ["One", "Two"] }));
  assert.equal(page.match(/<li /g)?.length, 2);
  assert.equal(page.match(/<svg [^>]*\btext-primary\b[^>]*aria-hidden="true"/g)?.length, 2);
});
