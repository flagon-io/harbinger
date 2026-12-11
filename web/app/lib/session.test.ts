import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { test } from "node:test";

import {
  SESSION_COOKIE,
  SESSION_IDLE,
  endedSessionCookie,
  fieldErrors,
  landing,
  landsHome,
  linkPrefetch,
  refreshesSession,
  sessionCookie,
  signedInHint,
  slugFrom,
} from "./session.ts";
import { WORKSPACE_PICKER } from "./last-workspace.ts";

test("the session cookie is host-only, secure, hidden from scripts, and lasts as long as a session unused", () => {
  assert.match(SESSION_COOKIE, /^__Host-/);
  assert.equal(SESSION_IDLE, 14 * 24 * 60 * 60);
  assert.deepEqual(sessionCookie(), { httpOnly: true, secure: true, sameSite: "lax", path: "/", maxAge: SESSION_IDLE });
  // Ending it keeps every attribute (a browser drops a cookie only when set with the same ones), and none of its life.
  assert.deepEqual(endedSessionCookie(), { ...sessionCookie(), maxAge: 0 });
});

const page = (pathname: string, headers: Record<string, string> = {}, more: object = {}) =>
  refreshesSession({ method: "GET", pathname, headers: new Headers(headers), hasSession: true, ...more });

test("a page used with a session moves the cookie on: a full load or a client navigation", () => {
  assert.equal(page("/"), true);
  assert.equal(page("/new"), true);
  assert.equal(page("/acme"), true);
  assert.equal(page("/acme/settings"), true);
  assert.equal(page("/acme", { rsc: "1" }), true);
  assert.equal(page("/terms"), true);
});

test("nothing moves the cookie on without one, nor for anything that isn't someone using a page", () => {
  assert.equal(page("/acme", {}, { hasSession: false }), false);
  assert.equal(page("/acme", {}, { method: "POST" }), false);
  assert.equal(page("/acme", {}, { method: "HEAD" }), false);
  // The browser's speculative loads.
  assert.equal(page("/acme", { "sec-purpose": "prefetch;prerender" }), false);
  assert.equal(page("/acme", { purpose: "prefetch" }), false);
  // Next's files, files, probes, and the sign-in pages, where a session starts or is cleared.
  for (const path of [
    "/_next/static/chunks/main.js",
    "/_next/image",
    "/favicon.ico",
    "/icon.svg",
    "/robots.txt",
    "/manifest.webmanifest",
    "/icons/192",
    "/apple-icon",
    "/livez",
    "/readyz",
    "/.well-known/security.txt",
    "/login",
    "/login/expired",
    "/signup",
    "/sso",
    "/sso/acme",
    "/sso/callback",
    "/sso/saml/finish",
  ]) {
    assert.equal(page(path), false, path);
  }
  // A workspace whose slug only starts like one of those is still a page.
  assert.equal(page("/login-team"), true);
  assert.equal(page("/icons-and-co"), true);
});

test("signed in, you make a workspace, land in your only one, or choose among several", () => {
  assert.equal(landing([]), "/new");
  assert.equal(landing([{ slug: "acme" }]), "/acme");
  assert.equal(landing([{ slug: "acme" }, { slug: "globex" }]), WORKSPACE_PICKER);
  assert.equal(WORKSPACE_PICKER, "/workspaces");
});

test("where the install runs a single workspace, you land in it, never choosing", () => {
  assert.equal(landing([{ slug: "acme" }], true), "/acme");
  assert.equal(landing([{ slug: "acme" }, { slug: "globex" }], true), "/acme");
  assert.equal(landing([], true), "/new");
});

test("home is decided before it's drawn, signed in or not; nothing else is", () => {
  assert.equal(landsHome({ method: "GET", pathname: "/" }), true);
  assert.equal(landsHome({ method: "HEAD", pathname: "/" }), true);
  assert.equal(landsHome({ method: "POST", pathname: "/" }), false);
  assert.equal(landsHome({ method: "GET", pathname: "/acme" }), false);
  assert.equal(landsHome({ method: "GET", pathname: "/new" }), false);
});

test("a link home is never prefetched; every other link is Next.js's to prefetch", () => {
  assert.equal(linkPrefetch("/"), false);
  for (const href of ["/acme", "/new", "/settings/workspaces", "/acme/settings/profile"]) {
    assert.equal(linkPrefetch(href), undefined, href);
  }
});

// Home is a redirect that asks the API twice (app/home/route.ts): a link to it prefetched as it comes into view, the
// header's mark on every page, asked both on every page load for nothing. Every link home in the app's source says
// it's never prefetched, and so does every link to where wayBack goes (a WayBack's href), which may be home; the
// header's mark (HomeCrumb), taking any href, leaves it to linkPrefetch.
test("no link home in the app is prefetched", () => {
  const app = join(import.meta.dirname, "..", "app");
  const problems: string[] = [];
  let wayBacks = 0;
  for (const file of readdirSync(app, { recursive: true, encoding: "utf8" }).filter((f) => f.endsWith(".tsx"))) {
    const source = readFileSync(join(app, file), "utf8");
    // The names a WayBack is kept under in this file (const back = wayBack(...), or useWayBack(...)).
    const backs = [...source.matchAll(/\b(?:const|let) (\w+) = (?:useWayBack|wayBack)\(/g)].map((m) => m[1]);
    // Each <Link ...> as written: its attributes, arrow functions' => included, up to the tag's end.
    for (const [tag] of source.matchAll(/<Link\b(?:=>|[^>])*>/g)) {
      const home = /\bhref="\/"/.test(tag) && !/\bprefetch=\{false\}/.test(tag);
      const back = backs.find((name) => tag.includes(`href={${name}.href}`));
      wayBacks += back ? 1 : 0;
      const wayBack = back !== undefined && !tag.includes(`prefetch={linkPrefetch(${back}.href)}`);
      if (home || wayBack) {
        problems.push(`${file.split(sep).join("/")}: ${tag}`);
      }
    }
  }
  assert.deepEqual(problems, []);
  assert.ok(wayBacks > 0, "your settings' way back is a link this checks");
  const mark = readFileSync(join(app, "_shell", "home-crumb.tsx"), "utf8");
  assert.ok(mark.includes("prefetch={linkPrefetch(href)}"), "the header's mark leaves its prefetch to linkPrefetch");
});

test("a name suggests a slug the API takes", () => {
  assert.equal(slugFrom("Acme Supply"), "acme-supply");
  assert.equal(slugFrom("  Café & Co.  "), "cafe-co");
  assert.equal(slugFrom("x".repeat(60)).length, 40);
  assert.equal(slugFrom("a".repeat(39) + " b"), "a".repeat(39));
});

test("each field shows its first problem", () => {
  assert.deepEqual(fieldErrors({ message: "m", errors: { email: ["one", "two"], code: [] } }), { email: "one" });
  assert.deepEqual(fieldErrors({ message: "m" }), {});
});

test("the signed-in hint follows the session's cookie: set while there is one, ended once there isn't", () => {
  assert.equal(signedInHint({ hasSession: true, hinted: false, refreshes: false }), "set");
  assert.equal(signedInHint({ hasSession: true, hinted: true, refreshes: true }), "set");
  assert.equal(signedInHint({ hasSession: true, hinted: true, refreshes: false }), null);
  assert.equal(signedInHint({ hasSession: false, hinted: true, refreshes: false }), "end");
  assert.equal(signedInHint({ hasSession: false, hinted: false, refreshes: false }), null);
});

// The hint grants nothing: only the proxy, keeping it in step with the session, and the headers of www and the docs,
// choosing a link (signedInHinted), ever name it. Nothing that calls the API or decides who someone is reads it.
test("nothing but the app's proxy and the sites' headers reads the signed-in hint", () => {
  const web = join(import.meta.dirname, "..", "..");
  const readers: string[] = [];
  const walk = (dir: string) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const path = join(dir, entry.name);
      if (entry.name === "node_modules" || entry.name.startsWith(".")) {
        continue;
      } else if (entry.isDirectory()) {
        walk(path);
      } else if (
        /(?<!\.test)\.tsx?$/.test(entry.name) &&
        /\bsignedInHint(Name|ed)\b/.test(readFileSync(path, "utf8"))
      ) {
        readers.push(relative(web, path).split(sep).join("/"));
      }
    }
  };
  for (const site of ["app", "www", "docs", "ui"]) {
    walk(join(web, site));
  }
  assert.deepEqual(readers.sort(), ["app/proxy.ts", "docs/components/site/header.tsx", "www/app/(site)/layout.tsx"]);
});

// Which hosts may read the hint is the install's to say (COOKIE_DOMAIN, cookieDomain in @harbinger/config): the proxy
// sets and ends it on that domain every time, or on the app's host alone, never on a parent domain it guessed.
test("the app sets the signed-in hint only where the install says its sites are", () => {
  const proxy = readFileSync(join(import.meta.dirname, "..", "proxy.ts"), "utf8");
  const calls = [
    ...proxy.matchAll(/signedInHintCookie\(\s*siteUrl\(process\.env, "app"\),\s*(\w+),\s*(\w+\(process\.env\)|\w+)\)/g),
  ];
  assert.equal(calls.length, 2, "the proxy sets the hint, and ends it");
  for (const [, , domain] of calls) {
    assert.equal(domain, "cookieDomain(process.env)");
  }
});
