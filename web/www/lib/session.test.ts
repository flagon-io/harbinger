import assert from "node:assert/strict";
import { test } from "node:test";

import {
  SESSION_COOKIE,
  SESSION_IDLE,
  endedSessionCookie,
  fieldErrors,
  landing,
  landsSignedIn,
  refreshesSession,
  sessionCookie,
  slugFrom,
} from "./session.ts";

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
  ]) {
    assert.equal(page(path), false, path);
  }
  // A workspace whose slug only starts like one of those is still a page.
  assert.equal(page("/login-team"), true);
  assert.equal(page("/icons-and-co"), true);
});

test("signed in, you land in your first workspace, or make one", () => {
  assert.equal(landing([{ slug: "acme" }, { slug: "globex" }]), "/acme");
  assert.equal(landing([]), "/new");
});

test("home with a session is decided before it's drawn; nothing else is", () => {
  assert.equal(landsSignedIn({ method: "GET", pathname: "/", hasSession: true }), true);
  assert.equal(landsSignedIn({ method: "HEAD", pathname: "/", hasSession: true }), true);
  assert.equal(landsSignedIn({ method: "GET", pathname: "/", hasSession: false }), false);
  assert.equal(landsSignedIn({ method: "POST", pathname: "/", hasSession: true }), false);
  assert.equal(landsSignedIn({ method: "GET", pathname: "/acme", hasSession: true }), false);
  assert.equal(landsSignedIn({ method: "GET", pathname: "/new", hasSession: true }), false);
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
