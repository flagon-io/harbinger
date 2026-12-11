// A page's opening, rendered: shadcn's typography and nothing else, its words announced alone, with no decoration
// beside them, and its skeleton laid out as the opening it stands in for, so nothing moves when the page lands.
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

const { PageHero, PageHeroSkeleton, Section } = await import("./marketing.tsx");
const { heading } = await import("./flare.tsx");

const hero = (aside?: React.ReactNode) =>
  renderToStaticMarkup(
    createElement(PageHero, { eyebrow: "Pricing", title: "The line that matters.", lede: "What it means.", aside }),
  );

test("a page's opening is its words in shadcn's type, with no decoration: no streak, no drawing, no capitals", () => {
  const html = hero();
  assert.match(html, new RegExp(`<h1 class="${heading.hero}">The line that matters\\.</h1>`));
  assert.match(html, /<p class="text-xl [^"]*text-muted-foreground[^"]*">What it means\.<\/p>/);
  assert.match(html, /<p class="text-sm text-muted-foreground">Pricing<\/p>/, "the eyebrow, plain");
  assert.doesNotMatch(html, /<svg\b|aria-hidden|\b(streak|uppercase|type-display|text-brand)\b/);
});

// The classes of the first element whose class list holds `marker`.
const classesWith = (html: string, marker: string) => {
  const list = html.match(/class="([^"]*)"/g)?.find((c) => c.split(/[" ]/).includes(marker));
  assert.ok(list, `no element with ${marker}`);
  return [...new Set(list.slice(7, -1).split(" "))].sort();
};

test("with an aside, the opening is two columns from lg, the words first on a phone", () => {
  const html = hero(createElement("div", { id: "aside" }));
  const grid = classesWith(html, "max-w-page");
  assert.ok(grid.includes("lg:grid-cols-2"));
  assert.ok(html.indexOf("<h1") < html.indexOf('id="aside"'));
  assert.ok(!classesWith(hero(), "max-w-page").includes("lg:grid-cols-2"), "one column without one");
});

test("the opening's skeleton holds the same grid as an opening with an aside, so nothing moves when the page lands", () => {
  const skeleton = renderToStaticMarkup(createElement(PageHeroSkeleton));
  assert.deepEqual(classesWith(skeleton, "max-w-page"), classesWith(hero("aside"), "max-w-page"));
  assert.ok(skeleton.includes(`class="${heading.hero}"`), "the headline's lines in its type");
});

test("a section is named by its heading, in shadcn's type", () => {
  const html = renderToStaticMarkup(createElement(Section, { id: "plans", title: "Where the plans differ." }));
  assert.match(html, /^<section id="plans" aria-labelledby="plans-title"/);
  assert.match(html, new RegExp(`<h2 id="plans-title" class="${heading.section}">Where the plans differ\\.</h2>`));
});
