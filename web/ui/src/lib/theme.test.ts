// The first frame's theme needs no script: the server puts only an explicit choice on <html>, and globals.css gives
// <html> with no class the system's theme, and each class its own color scheme.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { preferenceCookieName } from "@harbinger/config";

import { chosenTheme, themeCookieName } from "./theme.ts";

test("the theme's cookie is the shared preference cookie ThemeSync writes", () => {
  assert.equal(themeCookieName, preferenceCookieName("theme"));
});

test("only light or dark goes on <html>: auto, nothing and anything else leave it to the system", () => {
  assert.equal(chosenTheme("light"), "light");
  assert.equal(chosenTheme("dark"), "dark");
  for (const value of ["system", undefined, "", "Dark", "blue"]) {
    assert.equal(chosenTheme(value), undefined, String(value));
  }
});

const css = readFileSync(new URL("../styles/globals.css", import.meta.url), "utf8");

test("globals.css gives <html> without .light the dark theme when the system asks for it", () => {
  const variant = /@custom-variant dark \{([\s\S]*?)\n\}/.exec(css);
  assert.ok(variant, "globals.css has no dark variant");
  assert.match(
    variant[1],
    /@media \(prefers-color-scheme: dark\) \{\s*&:is\(:where\(html\):not\(\.light\), :where\(html\):not\(\.light\) \*\)/,
  );
});

test("globals.css sets each theme's color scheme from <html>'s class, and both without one", () => {
  assert.match(css, /html \{[^}]*color-scheme: light dark;/);
  assert.match(css, /html\.light \{\s*color-scheme: light;/);
  assert.match(css, /html\.dark \{\s*color-scheme: dark;/);
});
