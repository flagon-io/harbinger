import assert from "node:assert/strict";
import { test } from "node:test";

import {
  addressDomain,
  afterCallback,
  afterFailure,
  bindingCookie,
  bindingValue,
  isSlug,
  looksLikeAddress,
  noticeCookie,
  providerRefusal,
  readBinding,
  recoveryCodesFileName,
  recoveryCodesText,
  ssoRedirectUri,
  ssoRefused,
} from "./sso.ts";

test("the sign-in page asks about single sign-on only for something shaped like an address", () => {
  for (const ok of ["ada@example.com", " ada@mail.example.co.uk ", "a+b@xn--bcher-kva.example"]) {
    assert.equal(looksLikeAddress(ok), true, ok);
  }
  for (const no of ["", "ada", "ada@", "ada@example", "@example.com", "ada@example.", "a da@example.com"]) {
    assert.equal(looksLikeAddress(no), false, no);
  }
  assert.equal(addressDomain(" Ada@Example.COM "), "example.com");
  assert.equal(addressDomain("ada"), "");
});

test("the binding cookie is the server's, sent back from the provider, to /sso alone, for the sign-in's 10 minutes", () => {
  assert.deepEqual(bindingCookie(), { httpOnly: true, secure: true, sameSite: "lax", path: "/sso", maxAge: 600 });
  assert.equal(bindingCookie(0).maxAge, 0);
  assert.deepEqual(noticeCookie(), { httpOnly: true, secure: true, sameSite: "lax", path: "/", maxAge: 60 });
});

test("a binding is read back as it was written, a test with the workspace to go back to", () => {
  const binding = "Zm9yIHRoZSBkb2NzLCBub3QgYSBiaW5kaW5nIGF0IGFsbA";
  assert.deepEqual(readBinding(bindingValue({ binding })), { binding });
  assert.deepEqual(readBinding(bindingValue({ binding, test: "acme" })), { binding, test: "acme" });
  assert.deepEqual(readBinding("test.acme.a.b"), { binding: "a.b", test: "acme" });
});

test("a cookie the app didn't write is no binding, and never sends the browser anywhere", () => {
  for (const value of [
    undefined,
    "",
    "sign-in.",
    "zm9y",
    "test.acme.",
    "test..x",
    "test.Evil.x",
    "test.//evil.com.x",
  ]) {
    assert.equal(readBinding(value), null, String(value));
  }
});

test("the redirect URI is the app's own /sso/callback", () => {
  assert.equal(ssoRedirectUri("https://app.example.com"), "https://app.example.com/sso/callback");
  assert.equal(ssoRedirectUri("http://localhost:3002/"), "http://localhost:3002/sso/callback");
});

test("a sign-in goes to its workspace, a test back to its settings, and anything else home", () => {
  assert.equal(afterCallback({ test: false, workspace_slug: "acme" }), "/acme");
  assert.equal(afterCallback({ test: true, workspace_slug: "acme" }), "/acme/settings/security?sso=tested");
  assert.equal(afterCallback({ test: false, workspace_slug: "" }), "/");
  assert.equal(afterCallback({ test: false, workspace_slug: "/evil.com" }), "/");
  assert.equal(afterCallback({ test: true, workspace_slug: "//evil.com" }), "/");
});

test("a failure is told where it started: a test on its settings, a sign-in on /sso", () => {
  assert.equal(afterFailure({ binding: "x", test: "acme" }), "/acme/settings/security?sso=failed");
  assert.equal(afterFailure({ binding: "x" }), "/sso?sso=failed");
  assert.equal(afterFailure(null), "/sso?sso=failed");
});

test("the provider's refusal is said in our words, never its own", () => {
  assert.match(providerRefusal("access_denied"), /declined/);
  assert.match(providerRefusal("login_required"), /sign in there first/);
  assert.match(providerRefusal("server_error"), /Try again/);
  const odd = providerRefusal("<script>alert(1)</script>");
  assert.ok(!odd.includes("script"));
  assert.match(odd, /refused/);
});

test("a 403 is single sign-on's only where the workspace requires it", () => {
  assert.equal(ssoRefused({ sso_required: true }, 403), true);
  assert.equal(ssoRefused({ sso_required: false }, 403), false);
  assert.equal(ssoRefused({ sso_required: true }, 200), false);
  assert.equal(ssoRefused({ sso_required: true }, 404), false);
});

test("only a slug's shape starts single sign-on", () => {
  assert.equal(isSlug("acme"), true);
  assert.equal(isSlug("acme-corp"), true);
  for (const slug of ["Acme", "ab", "-acme", "acme-", "a.b.c", `${"a".repeat(41)}`]) {
    assert.equal(isSlug(slug), false, slug);
  }
});

test("the recovery codes' file says what they're for, then lists each, one a line", () => {
  const text = recoveryCodesText({ name: "Acme", slug: "acme" }, ["k7m2q-x9p4w", "a1b2c-d3e4f"]);
  assert.ok(text.startsWith("Harbinger recovery codes for Acme (acme)\n"));
  assert.ok(text.endsWith("\nk7m2q-x9p4w\na1b2c-d3e4f\n"));
  assert.equal(recoveryCodesFileName("acme"), "harbinger-recovery-codes-acme.txt");
});
