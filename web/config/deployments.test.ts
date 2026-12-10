import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

import { comingSoon, cookieDomain, resourceUrl, securityContact, statusSummaryUrl } from "./index.ts";

// What an install may leave out, our own deployments (.deploy/fly) say outright: the launch switch, the domain their
// sites share cookies on, where to report a vulnerability, where to ask for help, and who makes Harbinger, in every
// email's footer. Left out of one of ours, each would quietly take an install's default (open, host-only cookies, the
// policy page, no Help, no attribution), so each is held here.

const fly = join(import.meta.dirname, "..", "..", ".deploy", "fly");

/** A fly.toml's [env], as the process it runs reads it. */
function flyEnv(environment: string, app: string): Record<string, string> {
  const src = readFileSync(join(fly, environment, `${app}.fly.toml`), "utf8");
  const section = /^\[env\]\n([\s\S]*?)(?=^\[)/m.exec(src.replaceAll("\r\n", "\n"))?.[1] ?? "";
  return Object.fromEntries([...section.matchAll(/^ {2}([A-Z][A-Z0-9_]*) = "([^"]*)"$/gm)].map((m) => [m[1], m[2]]));
}

const environments = ["staging", "production"] as const;

test("every deployed app says whether it's coming soon", () => {
  for (const environment of environments) {
    for (const app of ["api", "app", "www", "docs"]) {
      const env = flyEnv(environment, app);
      assert.match(env.COMING_SOON ?? "", /^(true|false)$/, `${environment}'s ${app} says COMING_SOON`);
      assert.doesNotThrow(() => comingSoon(env));
    }
  }
});

test("every deployed site names the domain its cookies are shared on, and where to report a vulnerability", () => {
  for (const environment of environments) {
    for (const app of ["app", "www", "docs"]) {
      const env = flyEnv(environment, app);
      assert.ok(env.COOKIE_DOMAIN, `${environment}'s ${app} sets COOKIE_DOMAIN`);
      assert.equal(cookieDomain(env), env.COOKIE_DOMAIN);
    }
    for (const app of ["www", "docs"]) {
      const env = flyEnv(environment, app);
      assert.ok(env.SECURITY_CONTACT, `${environment}'s ${app} sets SECURITY_CONTACT`);
      assert.equal(securityContact(env, null), env.SECURITY_CONTACT);
    }
  }
});

test("every deployed app says where to ask for help", () => {
  for (const environment of environments) {
    const env = flyEnv(environment, "app");
    assert.ok(env.SUPPORT_URL, `${environment}'s app sets SUPPORT_URL`);
    assert.equal(resourceUrl(env, "support"), env.SUPPORT_URL);
  }
});

test("every deployed app links to the status page", () => {
  for (const environment of environments) {
    const env = flyEnv(environment, "app");
    assert.equal(
      resourceUrl(env, "status"),
      "https://status.useharbinger.com",
      `${environment}'s app sets STATUS_PAGE_URL`,
    );
    assert.ok(statusSummaryUrl(env), `${environment}'s app sets STATUS_SUMMARY_URL, for the status dot`);
  }
});

test("every deployed site links to the status page from its footer", () => {
  for (const environment of environments) {
    assert.equal(
      resourceUrl(flyEnv(environment, "www"), "status"),
      "https://status.useharbinger.com",
      `${environment}'s www sets STATUS_PAGE_URL`,
    );
  }
});

test("every deployed API signs its emails' footer", () => {
  for (const environment of environments) {
    assert.ok(flyEnv(environment, "api").MAIL_FOOTER_ATTRIBUTION, `${environment}'s API sets MAIL_FOOTER_ATTRIBUTION`);
  }
});
