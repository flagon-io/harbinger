// A page's opening, rendered: the home page's, framed, raises the scythe in the streak's place, from the signal on a
// wide screen and alone where the signal has no room; every other page keeps the plain streak. Each is decoration,
// hidden from assistive technology, so the opening is announced as its words alone.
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

test("every other opening keeps the plain streak, and no scythe", () => {
  const html = hero(false);
  const [streak, ...more] = streaks(html);
  assert.ok(streak && more.length === 0, "one streak");
  assert.match(streak, /aria-hidden="true"/);
  assert.equal(svgs(html).length, 0);
});
