// The fine print, rendered: each page is marked as a draft not yet in effect, with the day it last changed, has its
// sections under headings in order, and says what it must (the privacy policy names every processor).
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

const { legalEmail, privacyEmail, securityEmail } = await import("../../../lib/marketing.ts");

// An address, as the pattern of a link that writes to it.
const mailto = (address: string) => new RegExp(`href="mailto:${address.replaceAll(".", "\\.")}"`);

async function render(path: string): Promise<string> {
  const { default: Page } = await import(path);
  return renderToStaticMarkup(createElement(Page));
}

// Each page, when its text last changed, and the sections it must have, by id, in order.
const pages = {
  privacy: {
    file: "./privacy/page.tsx",
    updated: ["2026-12-11", "December 11, 2026"],
    sections: [
      "who-we-are",
      "what-we-collect",
      "locations",
      "audit-log",
      "cookies",
      "analytics",
      "what-we-dont-do",
      "where",
      "processors",
      "how-long",
      "your-rights",
      "contact",
    ],
  },
  terms: {
    file: "./terms/page.tsx",
    updated: ["2026-12-09", "December 9, 2026"],
    sections: [
      "these-terms",
      "accounts",
      "workspaces",
      "plans",
      "acceptable-use",
      "your-content",
      "open-source",
      "availability",
      "ending",
      "liability",
      "changes",
      "contact",
    ],
  },
  security: {
    file: "./security/page.tsx",
    updated: ["2026-12-09", "December 9, 2026"],
    sections: [
      "report",
      "workspaces-apart",
      "signing-in",
      "tokens-and-apps",
      "security-log",
      "in-transit",
      "every-plan",
      "open-source",
    ],
  },
} as const;

const html = Object.fromEntries(
  await Promise.all(Object.entries(pages).map(async ([name, page]) => [name, await render(page.file)] as const)),
) as Record<keyof typeof pages, string>;

// A section's markup, by its id, up to the next section.
function section(page: string, id: string): string {
  const start = page.indexOf(`id="${id}"`);
  assert.ok(start >= 0, `the page has #${id}`);
  const next = page.indexOf("<section", start);
  return page.slice(start, next === -1 ? undefined : next);
}

for (const [name, page] of Object.entries(pages)) {
  const markup = html[name as keyof typeof pages];

  test(`${name}: a note at the top says it's a draft, not in effect yet, and when it last changed`, () => {
    const notice = markup.indexOf('role="note"');
    assert.ok(notice >= 0, "the notice is a note");
    assert.ok(notice < markup.indexOf("<section"), "the notice comes before the first section");
    assert.match(markup, /aria-labelledby="draft-notice"/);
    assert.match(markup, /A draft, not in effect yet/);
    assert.match(markup, /before Harbinger\s+opens to customers/);
    assert.ok(markup.includes(`Last updated <time dateTime="${page.updated[0]}">${page.updated[1]}</time>`));
    assert.doesNotMatch(markup, /role="alert"/, "it's no alarm");
    assert.doesNotMatch(markup, /destructive/, "it isn't a danger");
    assert.doesNotMatch(markup, /Not yet published|is being written/, "no placeholder is left");
  });

  test(`${name}: names no address that doesn't exist`, () => {
    assert.doesNotMatch(markup, /hello@/);
  });

  test(`${name}: one h1, then its sections, each under an h2, in order`, () => {
    assert.equal(markup.match(/<h1\b/g)?.length, 1);
    assert.doesNotMatch(markup, /<h[3-6]\b/, "no heading skips a level");
    const ids = [...markup.matchAll(/<section id="([^"]+)" aria-labelledby="\1-title"/g)].map((m) => m[1]);
    assert.deepEqual(ids, page.sections);
    for (const id of page.sections) assert.match(section(markup, id), new RegExp(`<h2 id="${id}-title"`));
  });
}

test("privacy: names each processor, and what each does for us", () => {
  const processors = section(html.privacy, "processors");
  for (const name of ["Fly.io", "Tigris", "Resend", "PostHog"]) {
    assert.match(processors, new RegExp(`<strong[^>]*>${name.replace(".", "\\.")}</strong>: \\w`), name);
  }
});

test("privacy: credits DB-IP's location database, as its license asks, and says where locations are worked out", () => {
  const locations = section(html.privacy, "locations");
  assert.match(locations, /<a href="https:\/\/db-ip\.com"[^>]*>IP Geolocation by DB-IP<\/a>/);
  assert.match(locations, /href="https:\/\/creativecommons\.org\/licenses\/by\/4\.0\/"/);
  assert.match(locations, /on our own\s+servers/);
  assert.match(locations, /as long as the record/);
});

test("privacy: describes PostHog as it's set up", () => {
  const analytics = section(html.privacy, "analytics");
  assert.match(analytics, /no cookie/);
  assert.match(analytics, /discard IP data/);
  assert.match(analytics, /by their user ID alone/);
  assert.match(analytics, /no heatmaps/);
  assert.match(analytics, /utm_\*/);
  assert.match(analytics, /Global Privacy Control/);
  assert.match(analytics, /no cookie banner/);
  assert.doesNotMatch(analytics, /replay masks/);
});

test("privacy: says how to reach us, by the privacy address and through the contact page", () => {
  const contact = section(html.privacy, "contact");
  assert.equal(privacyEmail, "privacy@useharbinger.com");
  assert.match(contact, mailto(privacyEmail));
  assert.match(contact, /href="\/contact"/);
});

test("terms: the plans as the pricing says them, from its own numbers", async () => {
  const { defaultSpendCapUsd, freeMemberCap, monthlyMinimumUsd } = await import("../../../lib/pricing.ts");
  const plans = section(html.terms, "plans");
  assert.match(plans, new RegExp(`for up to\\s+(<!-- -->)?${freeMemberCap}(<!-- -->)?\\s+members`));
  assert.ok(plans.includes(`A month costs $${monthlyMinimumUsd} or your usage`));
  assert.match(plans, /all usage credit/);
  assert.ok(plans.includes(`a $${defaultSpendCapUsd} spend cap`));
  assert.match(plans, /Export is always free/);
  assert.match(plans, /href="\/pricing"/);
});

test("terms: says how to reach us, by the legal address and through the contact page", () => {
  const contact = section(html.terms, "contact");
  assert.equal(legalEmail, "legal@useharbinger.com");
  assert.match(contact, mailto(legalEmail));
  assert.match(contact, /href="\/contact"/);
});

test("terms: the code's license is separate, and no uptime guarantee is promised", () => {
  assert.match(section(html.terms, "open-source"), /MIT License/);
  assert.match(section(html.terms, "availability"), /No plan comes with an uptime guarantee/);
});

test("security: says first how to report a vulnerability privately, where security.txt points", () => {
  const report = section(html.security, "report");
  assert.ok(html.security.indexOf('id="report"') < html.security.indexOf('id="workspaces-apart"'));
  assert.match(report, /href="https:\/\/github\.com\/flagon-io\/harbinger\/security\/advisories\/new"/);
  assert.ok(report.indexOf("security/advisories/new") < report.indexOf("mailto:"), "GitHub first, email the fallback");
  assert.equal(securityEmail, "security@useharbinger.com");
  assert.match(report, mailto(securityEmail));
  assert.match(report, /href="\/\.well-known\/security\.txt"/);
});

test("security: says what's built, what's still to come, and claims no audit it hasn't had", () => {
  assert.match(section(html.security, "workspaces-apart"), /row-level security turned on and forced/);
  assert.match(section(html.security, "signing-in"), /passwords known from breaches/);
  assert.match(section(html.security, "every-plan"), /two-factor authentication and passkeys come next/);
  assert.match(section(html.security, "open-source"), /don&#x27;t hold security certifications or third-party audits/);
});
