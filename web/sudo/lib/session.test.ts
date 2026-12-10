import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import {
  addPasskeyUrl,
  endedSessionCookie,
  needsSignIn,
  sessionCookie,
  sessionCookieName,
  sudoUrl,
} from "./session.ts";

test("the console's address is required outside local, an origin, and https but for a loopback host", () => {
  assert.equal(sudoUrl({ APP_ENV: "local" }), "http://localhost:3003");
  assert.throws(() => sudoUrl({ APP_ENV: "production" }), /SUDO_PUBLIC_URL is not set in production/);
  assert.throws(() => sudoUrl({ APP_ENV: "production", SUDO_PUBLIC_URL: "none" }), /can't be none/);
  assert.equal(
    sudoUrl({ APP_ENV: "production", SUDO_PUBLIC_URL: "https://sudo.example.com/" }),
    "https://sudo.example.com",
  );
  assert.throws(
    () => sudoUrl({ APP_ENV: "production", SUDO_PUBLIC_URL: "http://sudo.example.com" }),
    (err: Error) => /SUDO_PUBLIC_URL is not an https origin/.test(err.message) && !err.message.includes("sudo.example"),
  );
  assert.throws(
    () => sudoUrl({ APP_ENV: "production", SUDO_PUBLIC_URL: "https://sudo.example.com/console" }),
    /more than an origin/,
  );
  assert.equal(sudoUrl({ APP_ENV: "production", SUDO_PUBLIC_URL: "http://127.0.0.1:3003" }), "http://127.0.0.1:3003");
  assert.equal(sudoUrl({ APP_ENV: "test", SUDO_PUBLIC_URL: "http://sudo.test:3003" }), "http://sudo.test:3003");
});

test("the session's cookie is __Host-, but for local over plain HTTP alone", () => {
  assert.equal(
    sessionCookieName({ APP_ENV: "production", SUDO_PUBLIC_URL: "https://sudo.example.com" }),
    "__Host-harbinger-sudo",
  );
  assert.equal(
    sessionCookieName({ APP_ENV: "staging", SUDO_PUBLIC_URL: "https://sudo.example.dev" }),
    "__Host-harbinger-sudo",
  );
  assert.equal(sessionCookieName({ APP_ENV: "local" }), "harbinger-sudo");
  assert.equal(
    sessionCookieName({ APP_ENV: "local", SUDO_PUBLIC_URL: "https://sudo.localhost" }),
    "__Host-harbinger-sudo",
  );
  // A test run over plain HTTP keeps the prefix: a loopback address is a secure context, so the browser keeps it.
  assert.equal(
    sessionCookieName({ APP_ENV: "test", SUDO_PUBLIC_URL: "http://127.0.0.1:3003" }),
    "__Host-harbinger-sudo",
  );
});

test("the cookie is HttpOnly, SameSite=Strict, host-only for every path, and ends when the session does", () => {
  const expires = "2026-12-10T17:30:00Z";
  const cookie = sessionCookie("__Host-harbinger-sudo", expires);
  assert.deepEqual(cookie, {
    httpOnly: true,
    secure: true,
    sameSite: "strict",
    path: "/",
    expires: new Date(expires),
  });
  assert.equal("domain" in cookie, false, "never a Domain: the product, the site and the docs never see it");
  assert.equal(sessionCookie("harbinger-sudo", expires).secure, false);
  assert.equal(endedSessionCookie("__Host-harbinger-sudo").maxAge, 0);
});

test("a page load without a session goes to the sign-in; the sign-in, the probes and Next's files never do", () => {
  for (const pathname of ["/", "/people/user_01kc54x3swfmn9p7jcbnq7z2mv", "/operator-log"]) {
    assert.equal(needsSignIn({ method: "GET", pathname, hasSession: false }), true, pathname);
    assert.equal(needsSignIn({ method: "GET", pathname, hasSession: true }), false, pathname);
  }
  for (const pathname of ["/sign-in", "/sign-in/expired", "/livez", "/readyz", "/_next/static/chunk.js", "/icon.svg"]) {
    assert.equal(needsSignIn({ method: "GET", pathname, hasSession: false }), false, pathname);
  }
  assert.equal(
    needsSignIn({ method: "POST", pathname: "/", hasSession: false }),
    false,
    "an action answers for itself",
  );
});

test("an operator without a key is sent to the app's own security settings", () => {
  assert.equal(addPasskeyUrl("https://app.example.com"), "https://app.example.com/settings/security");
});

test("the console checks every setting it reads as it starts", () => {
  const source = readFileSync(new URL("../instrumentation-node.ts", import.meta.url), "utf8");
  for (const check of [
    'loadEnvironment(process.env, ["API_ORIGIN"])',
    "originLock(process.env)",
    "clientSource(process.env)",
    "internalToken(process.env)",
    "sudoUrl(process.env)",
    'siteUrl(process.env, "app")',
    "loadGate(process.env)",
    "checkKeys(gate.keysUrl)",
    "process.exit(1)",
  ]) {
    assert.ok(source.includes(check), `instrumentation-node.ts calls ${check}`);
  }
});
