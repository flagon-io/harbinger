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
  defaultSpendCapUsd,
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
  assert.match(hero, /No card for Free/);
  assert.match(hero, new RegExp(`A \\$${defaultSpendCapUsd} spend cap on pay as you go`));
  assert.match(hero, /Never per seat/);
  assert.match(hero, /href="#estimate"/);
});

test("the hero says the whole model: free up to a ceiling, or the minimum in usage credit past it", () => {
  const hero = html.slice(0, html.indexOf('id="plans"'));
  assert.match(hero, new RegExp(`Free up to a ceiling, or \\$${monthlyMinimumUsd} a month in usage credit past it`));
  assert.doesNotMatch(hero, /Free to start/);
});

test("the hero's card is both plans, side by side, each by its heading and with its own way to start", () => {
  const hero = html.slice(0, html.indexOf('id="plans"'));
  const list = hero.slice(hero.indexOf('aria-label="The two plans"'));
  const columns = list.split(/<div data-slot="card"/).slice(1);
  assert.equal(columns.length, plans_.length);
  columns.forEach((column, i) => {
    const plan = plans_[i];
    assert.match(column, new RegExp(`<h2[^>]*>${plan.name}</h2>`));
    assert.ok(column.includes(`>${plan.price}</span>`), `${plan.name}'s price`);
    assert.ok(column.includes(plan.priceNote) && column.includes(plan.priceMeans), `${plan.name}'s price note`);
    for (const point of plan.points) assert.ok(column.includes(point.replace(/'/g, "&#x27;")), point);
    assert.ok(column.includes(`href="${plan.start.path.replace(/&/g, "&amp;")}"`), `${plan.name} starts on itself`);
  });
  assert.match(columns[0], /<h2[^>]*>Free<\/h2>.*\$0.*a month.*Nothing is ever billed.*Up to 3 members.*No card/);
  assert.match(columns[1], /\$25.*a month.*All of it usage credit.*whichever is more, never both.*Unlimited members/);
  assert.match(columns[1], new RegExp(`A \\$${defaultSpendCapUsd} spend cap from the start, yours to change`));
});

test("the hero says every feature is on both plans, and under it the allowance once, every amount the catalog's", () => {
  const hero = html.slice(0, html.indexOf('id="plans"'));
  assert.equal(hero.match(/The same allowance on both/g)?.length, 1);
  // Outside the card, under the hero's words and card both: after the plans' list ends.
  const card = hero.indexOf('aria-label="The two plans"');
  const allowance = hero.indexOf("The same allowance on both");
  assert.ok(
    allowance > hero.indexOf("</ul>", hero.indexOf("Start on pay as you go", card)),
    "the allowance follows the card",
  );
  for (const a of freeAllowance) {
    assert.equal(hero.split(`>${a.name}</dt>`).length - 1, 1, `${a.name} once`);
    assert.ok(hero.includes(`>${a.amount}</dd>`), `${a.name}: ${a.amount}`);
  }
  assert.match(hero, /<h1[^>]*>Two plans\. Every feature\.<\/h1>/);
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
    if (/^Start on/.test(text)) assert.match(href, /^\/signup\?return_to=/, `"${text}" goes to sign-up`);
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

test("the plans' section is the detail, not the hero again: no second set of plan cards", () => {
  const plans = section("plans");
  assert.match(plans, /Where the plans differ\./);
  assert.doesNotMatch(plans, /all of it usage credit/);
  assert.ok(plans.indexOf("<table") < plans.indexOf('id="security"'));
});

test("the page goes from both plans to their detail, the estimator, then the rates", () => {
  const order = ["plans", "estimate", "rates", "packages", "per-seat", "promises"].map((id) =>
    html.indexOf(`id="${id}"`),
  );
  assert.deepEqual(
    order,
    [...order].sort((a, b) => a - b),
  );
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
  const hero = html.slice(0, html.indexOf('id="plans"'));
  assert.match(hero, /Up to 3 members/);
  assert.match(hero, /Unlimited members, never per seat/);
  assert.match(
    section("plans"),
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

test("the page is drawn in shadcn's type: no display face, no capitals, no streak or band", () => {
  assert.doesNotMatch(html, /\b(type-display|font-display|leading-display|band-field|streak|uppercase)\b/);
  assert.equal(html.match(/<h1\b/g)?.length, 1);
  assert.match(html, /<h1 class="[^"]*\bfont-semibold\b[^"]*\btracking-tight\b[^"]*">/);
});
