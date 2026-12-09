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
const {
  freeAllowance,
  markupLabel,
  markups,
  monthlyMinimumUsd,
  packages: packages_,
  planDifferences,
  plans: plans_,
  securityFeatures,
} = await import("../../../lib/pricing.ts");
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
  const hero = html.slice(0, html.indexOf('id="plans"'));
  assert.match(hero, /<a\b[^>]*href="\/signup"[^>]*>Make a workspace<\/a>/);
  assert.match(hero, /Free every month/);
  assert.match(hero, /No card to start/);
  assert.match(hero, /No per-seat pricing/);
  assert.match(hero, /href="#estimate"/);
});

test("the call to sign up comes again on the plans, in the estimator, after the promises and at the end", () => {
  for (const id of ["plans", "estimate", "promises", "closer-title"]) {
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

test("the plans are two cards, Free and pay as you go, each starting at sign-up", () => {
  const plans = section("plans");
  const cards = plans
    .slice(0, plans.indexOf("<table"))
    .split(/<li\b[^>]*rounded-2xl/)
    .slice(1);
  assert.equal(cards.length, plans_.length);
  cards.forEach((card, i) => {
    assert.match(card, new RegExp(`<h3[^>]*>${plans_[i].name}</h3>`));
    assert.match(card, /<a\b[^>]*href="\/signup"[^>]*>Make a workspace<\/a>/);
  });
  assert.match(cards[0], /No card\./);
  assert.match(cards[1], /all of it usage credit/);
  assert.match(cards[1], /Add a card when you want to go past the ceiling\./);
});

test("under the plans, where they differ, then security on every plan, every feature named", () => {
  const plans = section("plans");
  for (const d of planDifferences) {
    assert.match(plans, new RegExp(`<th[^>]*scope="row"[^>]*>${d.name}</th>`), d.name);
  }
  const security = plans.slice(plans.indexOf('id="security"'));
  assert.match(security, /Security is on every plan\./);
  for (const f of securityFeatures) {
    assert.ok(security.toLowerCase().includes(f.replace(/^the /, "").toLowerCase()), f);
  }
});

test("Free is up to 3 members and pay as you go unlimited, never per seat, and the page says so where it counts", () => {
  const plans = section("plans");
  assert.match(plans, /Every feature, for up to 3 members/);
  assert.match(plans, /Unlimited members, never priced per seat/);
  assert.match(
    plans,
    /<th[^>]*scope="row"[^>]*>Members<\/th><td[^>]*>Up to 3<\/td><td[^>]*>Unlimited, never per seat<\/td>/,
  );
  assert.match(section("per-seat"), /Invite everyone on pay as you go\./);
  const faq = section("faq");
  assert.match(faq, /How many people can be in a workspace\?/);
  assert.match(faq, /pending invitations included/);
  assert.match(faq, /Apps and MCP connections aren&#x27;t people/);
  assert.match(faq, /Moving to Free removes no one/);
  assert.doesNotMatch(html, /Every feature\. Unlimited members\./);
  assert.doesNotMatch(html, /everyone on your team/);
});

test("packages come after the plans, and say talk to us or coming soon, never a price", () => {
  assert.ok(html.indexOf('id="packages"') > html.indexOf('id="plans"'));
  const packages = section("packages");
  for (const p of packages_) {
    assert.match(packages, new RegExp(`<h3[^>]*>${p.name}</h3>`));
  }
  assert.match(packages, /Talk to us/);
  assert.match(packages, /Coming soon/);
  assert.doesNotMatch(packages, /\$\d/);
});

test("the platform fee is gone: the page calls the $25 usage credit", () => {
  assert.doesNotMatch(html, /platform fee/i);
  assert.match(html, /\$25 a month, all of it usage credit/);
});

test("the estimator's cap starts at pay as you go's default, not empty", () => {
  assert.match(section("estimate"), /<input\b[^>]*type="number"[^>]*value="100"/);
});

test("the rates end with the markup, printed as pricing.ts says it", () => {
  const rates = section("rates");
  assert.match(rates, /The markup, printed/);
  for (const kind of ["platform", "passThrough"] as const) assert.ok(rates.includes(markupLabel(kind)), kind);
});

test("the questions' numbers are pricing.ts's: the pass-through markup, audit history and the minimum", () => {
  const faq = section("faq");
  assert.ok(faq.includes(`our model cost plus ${Math.round(markups.passThrough * 100)}%`));
  const audit = freeAllowance.find((a) => a.name === "Audit log history")?.amount;
  assert.ok(faq.includes(`Why is audit history ${audit}?`));
  assert.match(faq, new RegExp(`and you pay \\$${monthlyMinimumUsd};`));
});

test("Enterprise has its own call to talk to us", () => {
  assert.match(section("enterprise"), /<a\b[^>]*href="\/contact"[^>]*>Talk to us about Enterprise<\/a>/);
});

test("the streak is drawn once, and hidden from assistive technology", () => {
  const streaks = html.match(/<div\b[^>]*class="[^"]*(?<![\w-])streak\b[^"]*"[^>]*>/g) ?? [];
  assert.equal(streaks.length, 1);
  assert.match(streaks[0], /aria-hidden="true"/);
});
