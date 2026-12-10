// A page's opening, rendered: the home page's, framed, raises the scythe in the streak's place, from the signal on a
// wide screen, alone beside the words on a laptop, and as a quiet backdrop behind the headline on a phone or a tablet;
// every other page keeps the plain streak. Each is decoration, hidden from assistive technology, so the opening is
// announced as its words alone.
import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import { registerHooks } from "node:module";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "@harbinger/ui/testing/tsx";

// Next.js resolves the app's "@/" alias, imports without an extension and its own entry points ("next/link"); Node
// needs each spelled out.
const root = new URL("../../", import.meta.url);
registerHooks({
  resolve(specifier, context, nextResolve) {
    if (/^next\/[\w-]+$/.test(specifier)) return nextResolve(`${specifier}.js`, context);
    const local = specifier.startsWith("@/")
      ? new URL(specifier.slice(2), root)
      : specifier.startsWith(".") && context.parentURL?.startsWith("file:")
        ? new URL(specifier, context.parentURL)
        : null;
    if (local && !/\.[cm]?[jt]sx?$/.test(local.pathname)) {
      for (const ext of [".tsx", ".ts"]) {
        const file = fileURLToPath(local) + ext;
        if (existsSync(file)) return { url: pathToFileURL(file).href, shortCircuit: true };
      }
    }
    return nextResolve(specifier, context);
  },
});

const { PageHero } = await import("./marketing.tsx");

const hero = (corners: boolean) =>
  renderToStaticMarkup(createElement(PageHero, { title: "The line that matters.", lede: "What it means.", corners }));

const streaks = (html: string) => html.match(/<div\b[^>]*class="[^"]*(?<![\w-])streak\b[^"]*"[^>]*>/g) ?? [];
const svgs = (html: string) => html.match(/<svg\b[^>]*>/g) ?? [];

test("the home page's opening raises the scythe in the streak's place, from the signal and alone, never both at once", () => {
  const html = hero(true);
  assert.equal(streaks(html).length, 0, "no plain streak");
  const drawings = svgs(html);
  assert.equal(drawings.length, 2, "the signal with its scythe, and the scythe alone");
  for (const svg of drawings) assert.match(svg, /aria-hidden="true" focusable="false"/);
  // Each scythe draws one snath; the signal's shows from xl up, the lone one below it.
  assert.equal(html.match(/stroke-width="18" class="stroke-mark"/g)?.length, 2);
  assert.match(html, /<div class="relative -z-10 max-xl:hidden[^"]*"><svg\b/, "the signal's, from xl up");
  assert.match(drawings[1], /class="[^"]*\bxl:hidden\b/, "the lone scythe, below xl");
});

// The classes of the element whose class list holds `marker`.
const classesWith = (html: string, marker: string) => {
  const list = html.match(/class="([^"]*)"/g)?.find((c) => c.split(/[" ]/).includes(marker));
  assert.ok(list, `no element with ${marker}`);
  return new Set(list.slice(7, -1).split(" "));
};

test("below lg the lone scythe is a backdrop: out of the flow, behind the words, stepped back, so the headline starts at the top", () => {
  const cell = classesWith(hero(true), "max-lg:absolute");
  for (const c of ["max-lg:absolute", "max-lg:-z-10", "max-lg:opacity-25", "dark:max-lg:opacity-30"]) {
    assert.ok(cell.has(c), c);
  }
  // No height of its own below lg (the streak's cell has one), and placed in the grid only from lg.
  for (const c of cell) assert.ok(!/^(sm:)?h-/.test(c) && c !== "ms-16", `${c} takes room below lg`);
  for (const c of ["lg:col-start-2", "lg:row-start-1", "lg:h-52"]) assert.ok(cell.has(c), c);
  // At its brightest, opacity a quarter (three tenths on void), the words over it keep AA by a wide margin; the
  // docs give the worked figures (docs/design/brand.md, the scythe).
  assert.doesNotMatch([...cell].join(" "), /max-lg:opacity-([4-9]\d|100)\b/, "never louder than a backdrop");
});

test("the framed opening's skeleton holds the same backdrop cell, so nothing moves when the page lands", async () => {
  const { PageHeroSkeleton } = await import("./marketing.tsx");
  const html = renderToStaticMarkup(createElement(PageHeroSkeleton, { framed: true }));
  const framed = [...classesWith(html, "max-lg:absolute")].sort();
  assert.deepEqual(framed, [...classesWith(hero(true), "max-lg:absolute")].sort());
});

test("every other opening keeps the plain streak, and no scythe", () => {
  const html = hero(false);
  const [streak, ...more] = streaks(html);
  assert.ok(streak && more.length === 0, "one streak");
  assert.match(streak, /aria-hidden="true"/);
  assert.equal(svgs(html).length, 0);
});
