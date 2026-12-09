// The pricing page, rendered: every call to sign up goes to sign-up, at each point a reader decides, and the
// estimator is on it, labelled, starting at $0.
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
const root = new URL("../../../", import.meta.url);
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

const { default: Pricing } = await import("./page.tsx");
const html = renderToStaticMarkup(createElement(Pricing));

// Each section's markup, by its id, up to the next section.
function section(id: string): string {
  const start = html.indexOf(`id="${id}"`);
  assert.ok(start >= 0, `the page has #${id}`);
  const next = html.indexOf("<section", start);
  return html.slice(start, next === -1 ? undefined : next);
}

const signups = (part: string) => part.match(/<a\b[^>]*href="\/signup"/g)?.length ?? 0;

test("the hero's primary call to action is to make a workspace, with what it takes to start under it", () => {
  const hero = html.slice(0, html.indexOf('id="free"'));
  assert.match(hero, /<a\b[^>]*href="\/signup"[^>]*>Make a workspace<\/a>/);
  assert.match(hero, /Free every month/);
  assert.match(hero, /No card to start/);
  assert.match(hero, /No per-seat pricing/);
  assert.match(hero, /href="#estimate"/);
});

test("the call to sign up comes again after the free allowance, in the estimator, after the promises and at the end", () => {
  for (const id of ["free", "estimate", "promises", "closer-title"]) {
    assert.ok(signups(section(id)) >= 1, `#${id} asks you to sign up`);
  }
});

test("every sign-up link goes to sign-up, and nothing else poses as one", () => {
  const anchors = [...html.matchAll(/<a\b[^>]*href="([^"]*)"[^>]*>([^<]*)<\/a>/g)];
  for (const [, href, text] of anchors) {
    if (/workspace/i.test(text)) assert.equal(href, "/signup", `"${text}" goes to sign-up`);
  }
  assert.ok(signups(html) >= 5);
});

test("the estimator is labelled, keyboard-ready and announces its total politely, starting at $0", () => {
  const estimate = section("estimate");
  const sliders = [...estimate.matchAll(/<input\b[^>]*type="range"[^>]*>/g)].map((m) => m[0]);
  assert.ok(sliders.length >= 5);
  for (const slider of sliders) {
    const id = slider.match(/\bid="([^"]+)"/)?.[1];
    assert.ok(id, slider);
    assert.ok(estimate.includes(`for="${id}"`), `slider ${id} has a label`);
    assert.match(slider, /aria-valuetext="[^"]+"/);
  }
  assert.match(estimate, /<output\b[^>]*aria-live="polite"[^>]*>.*?\$0/);
});

test("Enterprise has its own call to talk to us", () => {
  assert.match(section("enterprise"), /<a\b[^>]*href="\/contact"[^>]*>Talk to us about Enterprise<\/a>/);
});

test("the streak is drawn once, and hidden from assistive technology", () => {
  const streaks = html.match(/<svg\b[^>]*viewBox="16 0 76 48"[^>]*>/g) ?? [];
  assert.equal(streaks.length, 1);
  assert.match(streaks[0], /aria-hidden="true"/);
});
