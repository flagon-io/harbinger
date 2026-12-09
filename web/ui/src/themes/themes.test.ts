// Every brand sets every token the structure (globals.css) reads, in light and in dark, so a new brand can't ship
// missing one and leave a component drawn in nothing. And each brand is the one lib/brands names, scoped to its name.
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";

import { mark } from "../lib/brand.ts";
import { brands, defaultBrand } from "../lib/brands.ts";

const read = (path: string) => readFileSync(new URL(path, import.meta.url), "utf8");
const structure = read("../styles/globals.css").replace(/\/\*[\s\S]*?\*\//g, "");

// The body of the block that opens at `opener`, without the blocks nested in it.
function block(source: string, opener: string): string {
  const start = source.indexOf(opener);
  assert.notEqual(start, -1, `no ${opener}`);
  let depth = 0;
  let body = "";
  for (let i = start + opener.length; i < source.length; i++) {
    const c = source[i];
    if (c === "{") depth++;
    else if (c === "}") {
      if (depth === 0) return body;
      depth--;
    } else if (depth === 0) body += c;
  }
  throw new Error(`${opener} never closes`);
}

const declared = (body: string) => new Set([...body.matchAll(/(--[\w-]+):/g)].map((m) => m[1]));

// What the structure reads but doesn't set for the page (its measures in :root, its mapping in @theme): the brand's to
// set. A rule may set a brand's variable for its own element (cta), which doesn't count. Tailwind's own (--tw-*,
// --spacing), shadcn's sidebar width (set inline) and code's colors (set inline by the highlighter) aren't the brand's.
const own = new Set([...declared(block(structure, ":root {")), ...declared(block(structure, "@theme inline {"))]);
const required = [...new Set([...structure.matchAll(/var\((--[\w-]+)/g)].map((m) => m[1]))].filter(
  (name) => !own.has(name) && !/^--(tw-|spacing|sidebar-width|shiki-)/.test(name),
);
// The colors: every token a --color-* utility reads. Dark mode sets each again, as a dark part of a light page
// (an element marked `dark`) inherits the light ones otherwise.
const colors = [...block(structure, "@theme inline {").matchAll(/--color-[\w-]+:\s*var\((--[\w-]+)\)/g)].map(
  (m) => m[1],
);

const files = readdirSync(new URL(".", import.meta.url)).filter((f) => f.endsWith(".css"));

test("there's a file for each brand, and the default is one of them", () => {
  assert.deepEqual(files.map((f) => f.replace(/\.css$/, "")).sort(), [...brands].sort());
  assert.ok(brands.includes(defaultBrand));
  for (const file of files) assert.match(structure, new RegExp(`@import "\\.\\./themes/${file}";`));
});

test("the structure reads the faces, the corners, the titles and the colors from the brand", () => {
  for (const name of [
    "--face-sans",
    "--face-display",
    "--display-weight",
    "--radius",
    "--control-shape",
    "--cta-shape",
    "--cta-offset",
    "--field-radius",
    "--badge-radius",
    "--cta-edge",
    "--streak",
  ]) {
    assert.ok(required.includes(name), `globals.css reads ${name}`);
  }
  assert.ok(colors.length > 30);
});

for (const brand of brands) {
  const css = read(`./${brand}.css`);
  const light = declared(block(css, `[data-brand="${brand}"] {`));
  const dark = declared(block(css, "@variant dark {"));

  test(`${brand}: sets every token the structure reads`, () => {
    for (const name of required) assert.ok(light.has(name), `${brand} sets ${name}`);
  });

  test(`${brand}: sets every color again for dark, on a dark <html> and inside anything marked dark`, () => {
    for (const name of colors) assert.ok(dark.has(name), `${brand}'s dark sets ${name}`);
    assert.ok(css.includes(`[data-brand="${brand}"],\n[data-brand="${brand}"] .dark {\n  @variant dark {`));
  });
}

// A path's points: where it starts, and each curve's end.
const ends = (d: string) => {
  const [start, ...curves] = d
    .replace(/Z$/, "")
    .split(/(?=[MC])/)
    .map((part) =>
      part
        .slice(1)
        .trim()
        .split(/[\s,]+/)
        .map(Number),
    );
  return [start, ...curves.map((c) => c.slice(-2))].map(([x, y]) => ({ x, y }));
};

test("flare's streak is the blade drawn free: tapered to a point at its tail, hooked down to the blade's tip", () => {
  const streak = decodeURIComponent(/--streak: url\("data:image\/svg\+xml,([^"]+)"\)/.exec(read("./flare.css"))![1]);
  assert.match(streak, /preserveAspectRatio='none'/);
  const d = /d='([^']+)'/.exec(streak)![1];
  // Two curves and nothing straight: out to the tip along the top, back to the tail along the bottom, ending where
  // it began, so the tail is a point, never the flat edge where the mark's blade joins the H's stem.
  assert.match(d, /^M[^MLHVZ]*C[^MLHVZ]*C[^MLHVZ]*Z$/, d);
  const [tail, tip, back] = ends(d);
  assert.deepEqual(back, tail, "the tail closes on a point");
  assert.deepEqual(tip, mark.tip, "the tip is the blade's");
  assert.ok(tail.x < tip.x && tail.y > tip.y, "it rises to the right");
  // Its back crests above the tip, as the blade's does, so the tip hooks down at its end.
  const crest = Number(/C[\d.-]+ [\d.-]+ [\d.-]+ (-?[\d.]+) /.exec(d)![1]);
  assert.ok(crest < tip.y, "the back crests above the tip");
});
