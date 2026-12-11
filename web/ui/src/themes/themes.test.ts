// Every brand sets every token the structure (globals.css) reads, in light and in dark, so a new brand can't ship
// missing one and leave a component drawn in nothing. And each brand is the one lib/brands names, scoped to its name.
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { test } from "node:test";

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
// set. Tailwind's own (--tw-*, --spacing) and shadcn's sidebar width (set inline) aren't the brand's.
const own = new Set([...declared(block(structure, ":root {")), ...declared(block(structure, "@theme inline {"))]);
const required = [...new Set([...structure.matchAll(/var\((--[\w-]+)/g)].map((m) => m[1]))].filter(
  (name) => !own.has(name) && !/^--(tw-|spacing|sidebar-width)/.test(name),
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

test("the structure reads the faces, the corners and the colors from the brand", () => {
  for (const name of ["--face-sans", "--face-mono", "--face-wordmark", "--radius"]) {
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
