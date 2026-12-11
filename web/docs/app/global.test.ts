// What keeps a page from scrolling sideways on a phone, checked in the stylesheet itself: a long inline name or address
// breaks, and a diagram stops shrinking at a width it can still be read at, then scrolls inside its own box. And what
// keeps the header still: the page doesn't bounce past its ends.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

const css = readFileSync(new URL("./global.css", import.meta.url), "utf8");

// The declarations of the first rule whose selector is exactly `selector`.
function rule(selector: string): string {
  const at = css.indexOf(`${selector} {`);
  assert.notEqual(at, -1, `global.css has no rule for ${selector}`);
  return css.slice(at, css.indexOf("}", at));
}

test("the page doesn't bounce past its ends, so the sticky header never moves", () => {
  assert.match(rule("html"), /overscroll-behavior-y: none;/);
});

test("inline code breaks rather than widening the page", () => {
  assert.match(rule("& :not(pre) > code:not(:where(.not-prose, .not-prose *))"), /overflow-wrap: anywhere;/);
});

test("a diagram scrolls inside its box below the width it's legible at, never the page", () => {
  assert.match(rule('.prose-docs [data-slot="diagram-scroll"]'), /overflow-x: auto;/);
  const svg = rule('.prose-docs [data-slot="diagram-scroll"] svg');
  assert.match(svg, /width: 100%;/);
  assert.match(svg, /height: auto;/);
  const min = /min-width: ([\d.]+)rem;/.exec(svg);
  assert.ok(min, "the diagram needs a min-width");
  // Its hint shows exactly when the figure is narrower than that.
  assert.ok(css.includes(`@container (width < ${min[1]}rem)`), "the hint's container query must match the min-width");
});

test("a page's prose is shadcn's typography: semibold, tight headings and links in the primary color", () => {
  const headings = rule("& :where(h2, h3, h4):not(:where(.not-prose, .not-prose *))");
  assert.match(headings, /font-weight: 600;/);
  assert.match(headings, /letter-spacing: -0\.025em;/);
  const link = rule("& a:not(:where(.not-prose, .not-prose *))");
  assert.match(link, /color: var\(--primary\);/);
  assert.match(link, /text-decoration: underline;/);
  assert.doesNotMatch(css, /--brand|text-decoration-color|uppercase/, "no brand-tinted underline, no capitals");
});

test("inline code is shadcn's: muted, mono and semibold", () => {
  const code = rule("& :not(pre) > code:not(:where(.not-prose, .not-prose *))");
  assert.match(code, /background: var\(--muted\);/);
  assert.match(code, /font-family: var\(--font-mono\);/);
  assert.match(code, /font-weight: 600;/);
});
