import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

import { clientSource, originLock } from "@harbinger/config/origin";
import { siteUrl } from "@harbinger/config";

import { loadGate } from "./gate.ts";
import { sessionCookieName, sudoUrl } from "./session.ts";

// Our own deployments of the console (.deploy/fly/<environment>/sudo.fly.toml) start only with every setting it checks
// at boot: each is read here as the process would read it, so a line dropped from one fails here, not on Fly.

const fly = join(import.meta.dirname, "..", "..", "..", ".deploy", "fly");

/** A fly.toml's [env], as the process it runs reads it. */
function flyEnv(environment: string, app: string): Record<string, string> {
  const src = readFileSync(join(fly, environment, `${app}.fly.toml`), "utf8");
  const section = /^\[env\]\n([\s\S]*?)(?=^\[)/m.exec(src.replaceAll("\r\n", "\n"))?.[1] ?? "";
  return Object.fromEntries([...section.matchAll(/^ {2}([A-Z][A-Z0-9_]*) = "([^"]*)"$/gm)].map((m) => [m[1], m[2]]));
}

const domains = { staging: "useharbinger.dev", production: "useharbinger.com" } as const;

for (const [environment, domain] of Object.entries(domains)) {
  test(`${environment}'s console starts with its settings, behind the same gate as its API`, () => {
    const env = flyEnv(environment, "sudo");
    const api = flyEnv(environment, "api");
    assert.equal(env.APP_ENV, environment);
    assert.equal(sudoUrl(env), `https://sudo.${domain}`);
    assert.equal(sudoUrl(env), api.SUDO_PUBLIC_URL, "the console's address is the one the API knows it by");
    assert.equal(siteUrl(env, "app"), `https://app.${domain}`);
    assert.equal(sessionCookieName(env), "__Host-harbinger-sudo");
    assert.equal(env.SUDO_GATE, api.SUDO_GATE, "the console's gate is the API's");
    assert.equal(env.SUDO_ALLOWED_NETWORKS, api.SUDO_ALLOWED_NETWORKS, "the console's networks are the API's");
    assert.notEqual(loadGate(env).mode, "none");
    // ORIGIN_SECRET is a secret on Fly, never in the file: a stand-in, to read the rest.
    assert.equal(originLock({ ...env, ORIGIN_SECRET: "x".repeat(32) }).mode, "enforce");
    assert.equal(clientSource(env).header, "cf-connecting-ip");
    assert.equal(env.API_ORIGIN, `http://harbinger-${environment}-api.flycast`);
  });
}
