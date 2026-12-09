// Every site's header ends the same way: the design system's HeaderActions draws its right side, so the way into the
// product, its buttons and the theme look and fold alike on each (Design system > Chrome). A header that builds its
// own, or styles a button of its own, drifts the moment either changes; this fails first.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

const web = join(import.meta.dirname, "..", "..");

// Each site's header, as a path under web/; and the app's signed-in 404, the one page of the app with a site's header
// rather than its shell's sidebar, whose body has buttons of its own.
const sites = ["www/app/(site)/layout.tsx", "docs/components/site/header.tsx"];
const app404 = "app/app/not-found.tsx";
const headers = [...sites, app404];

const source = (path: string) => readFileSync(join(web, path), "utf8");

test("every header is the shared row, never one of its own", () => {
  for (const path of headers) {
    const header = source(path);
    assert.match(header, /<(HeaderRow|Row)\b/, `${path} renders HeaderRow`);
    assert.doesNotMatch(header, /\bh-header-row\b|\bh-14\b/, `${path} sizes a row of its own`);
  }
});

test("every site's header draws its actions with HeaderActions", () => {
  for (const path of sites) {
    const header = source(path);
    assert.match(header, /from "@harbinger\/ui\/components\/header-actions"/, `${path} imports HeaderActions`);
    assert.match(header, /<HeaderActions\b/, `${path} renders HeaderActions`);
  }
});

// Next.js sends the app's root 404 with every page, with whatever client code it imports: HeaderActions' theme toggle
// would weigh on them all. Its row, logo and links are header-row's, which run nothing in the browser.
test("the app's 404 takes only the header's parts that run nothing in the browser", () => {
  const header = source(app404);
  assert.match(header, /from "@harbinger\/ui\/components\/header-row"/);
  assert.doesNotMatch(header, /components\/header-actions"|components\/theme-toggle"/);
});

test("no site's header builds the actions HeaderActions draws", () => {
  for (const path of headers) {
    const header = source(path);
    for (const [pattern, what] of [
      [/\bcta\(/, "a call to action of its own"],
      [/<ThemeToggle\b/, "a theme toggle of its own"],
      [/\bappLinks\(|\/login\b|\/signup\b/, "its own Sign in or Sign up"],
      [/signedInHintName/, "the hint's cookie by name, rather than signedInHinted"],
    ] as const) {
      assert.doesNotMatch(header, pattern, `${path} has ${what}`);
    }
  }
});

test("no site's header renders a raw Button or buttonVariants", () => {
  for (const path of sites) {
    const header = source(path);
    assert.doesNotMatch(header, /@harbinger\/ui\/components\/ui\/button/, `${path} imports shadcn's button`);
    assert.doesNotMatch(header, /<Button\b|\bbuttonVariants\b/, `${path} styles a button of its own: use headerLink`);
  }
});
