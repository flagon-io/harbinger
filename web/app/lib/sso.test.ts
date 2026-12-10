import assert from "node:assert/strict";
import { test } from "node:test";

import {
  addressDomain,
  afterCallback,
  afterFailure,
  bindingCookie,
  bindingValue,
  certificatesExpiry,
  escapeHTML,
  isSlug,
  looksLikeAddress,
  noticeCookie,
  postedFromApp,
  protocolName,
  providerRefusal,
  readBinding,
  readFormBody,
  readSAMLPost,
  recoveryCodesFileName,
  relayedFields,
  samlServiceProviderUrl,
  recoveryCodesText,
  SAML_FINISH_PATH,
  SAML_RELAY_STATE_MAX,
  SAML_RESPONSE_MAX,
  samlRefusal,
  samlRelayPage,
  ssoRedirectUri,
  ssoRefused,
  ssoSettingsBody,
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

const form = (fields: [string, string][]) => new URLSearchParams(fields).toString();

test("a protocol is named as people write it", () => {
  assert.equal(protocolName("oidc"), "OpenID Connect");
  assert.equal(protocolName("saml"), "SAML 2.0");
});

test("SAML's certificates are flagged once they expire within 30 days, and once they have", () => {
  const now = Date.parse("2026-12-10T00:00:00Z");
  assert.equal(certificatesExpiry("2027-12-10T00:00:00Z", now), "later");
  assert.equal(certificatesExpiry("2027-01-09T00:00:01Z", now), "later");
  assert.equal(certificatesExpiry("2027-01-09T00:00:00Z", now), "soon");
  assert.equal(certificatesExpiry("2026-12-10T00:00:01Z", now), "soon");
  assert.equal(certificatesExpiry("2026-12-10T00:00:00Z", now), "expired");
  assert.equal(certificatesExpiry("2025-12-10T00:00:00Z", now), "expired");
});

test("OpenID Connect's settings are saved with the secret only when one was typed", () => {
  const fields = (f: Record<string, string>) => (name: string) => f[name] ?? "";
  assert.deepEqual(
    ssoSettingsBody(
      fields({
        protocol: "oidc",
        issuer: " https://login.example.com ",
        client_id: " harbinger ",
        client_secret: "s3",
      }),
    ),
    {
      protocol: "oidc",
      issuer: "https://login.example.com",
      client_id: "harbinger",
      client_authentication: "client_secret",
      client_secret: "s3",
    },
  );
  assert.deepEqual(
    ssoSettingsBody(fields({ issuer: "https://login.example.com", client_id: "h", client_secret: " " })),
    { protocol: "oidc", issuer: "https://login.example.com", client_id: "h", client_authentication: "client_secret" },
  );
  // By its own key, a secret typed before switching is never sent.
  assert.deepEqual(
    ssoSettingsBody(
      fields({
        issuer: "https://login.example.com",
        client_id: "h",
        client_authentication: "private_key_jwt",
        client_secret: "s3",
      }),
    ),
    { protocol: "oidc", issuer: "https://login.example.com", client_id: "h", client_authentication: "private_key_jwt" },
  );
});

test("SAML's settings are its entity ID, single sign-on URL and certificates, never a client's", () => {
  const pem = "-----BEGIN CERTIFICATE-----\nMIIC\n-----END CERTIFICATE-----";
  const f: Record<string, string> = {
    protocol: "saml",
    issuer: "https://idp.example.com/metadata",
    sso_url: "https://idp.example.com/sso ",
    certificates: `\n${pem}\n`,
    client_id: "left over",
    client_secret: "left over",
  };
  assert.deepEqual(
    ssoSettingsBody((name) => f[name] ?? ""),
    {
      protocol: "saml",
      issuer: "https://idp.example.com/metadata",
      sso_url: "https://idp.example.com/sso",
      certificates: pem,
    },
  );
});

test("a SAML provider's post gives its response and the state it carries back, as they came", () => {
  const samlResponse = "PHNhbWxwOlJlc3BvbnNlIC4uLj4+/w==";
  assert.deepEqual(
    readSAMLPost(
      form([
        ["SAMLResponse", samlResponse],
        ["RelayState", "c3RhdGU"],
      ]),
    ),
    { ok: true, samlResponse, relayState: "c3RhdGU" },
  );
  assert.deepEqual(
    readSAMLPost(
      form([
        ["SAMLResponse", "x".repeat(SAML_RESPONSE_MAX)],
        ["RelayState", "s".repeat(SAML_RELAY_STATE_MAX)],
      ]),
    ).ok,
    true,
  );
});

test("a post with no state is a sign-in nothing here started, and never taken", () => {
  const unsolicited = readSAMLPost(form([["SAMLResponse", "abc"]]));
  assert.deepEqual(unsolicited, { ok: false, reason: "unsolicited", samlResponse: "abc" });
  assert.deepEqual(
    readSAMLPost(
      form([
        ["SAMLResponse", "abc"],
        ["RelayState", ""],
      ]),
    ),
    unsolicited,
  );
  assert.match(samlRefusal("unsolicited"), /started at your identity provider/);
  // Posted on as it came, still without a state, for the next step to say so.
  assert.deepEqual(relayedFields(unsolicited), { samlResponse: "abc", relayState: "" });
});

test("the fields go on as they came, or empty when they can't be read", () => {
  assert.deepEqual(relayedFields({ ok: true, samlResponse: "abc", relayState: "s" }), {
    samlResponse: "abc",
    relayState: "s",
  });
  assert.deepEqual(relayedFields({ ok: false, reason: "malformed" }), { samlResponse: "", relayState: "" });
  assert.deepEqual(relayedFields(null), { samlResponse: "", relayState: "" });
  // Empty, they're read as malformed: what the page then says.
  assert.deepEqual(
    readSAMLPost(
      form([
        ["SAMLResponse", ""],
        ["RelayState", ""],
      ]),
    ),
    { ok: false, reason: "malformed" },
  );
});

test("a post missing its response, with either field twice, or past what the API takes is refused", () => {
  for (const fields of [
    [],
    [["RelayState", "s"]],
    [
      ["SAMLResponse", ""],
      ["RelayState", "s"],
    ],
    [
      ["SAMLResponse", "a"],
      ["SAMLResponse", "b"],
      ["RelayState", "s"],
    ],
    [
      ["SAMLResponse", "a"],
      ["RelayState", "s"],
      ["RelayState", "t"],
    ],
    [
      ["SAMLResponse", "x".repeat(SAML_RESPONSE_MAX + 1)],
      ["RelayState", "s"],
    ],
    [
      ["SAMLResponse", "a"],
      ["RelayState", "s".repeat(SAML_RELAY_STATE_MAX + 1)],
    ],
  ] as [string, string][][]) {
    assert.deepEqual(readSAMLPost(form(fields)), { ok: false, reason: "malformed" }, JSON.stringify(fields));
  }
  assert.deepEqual(readSAMLPost("not a form at all"), { ok: false, reason: "malformed" });
});

test("a post's form is read as text, never past its limit, and never when it's another type", async () => {
  const post = (body: string, type = "application/x-www-form-urlencoded") =>
    new Request("https://app.example.com/sso/saml/finish", {
      method: "POST",
      headers: { "content-type": type },
      body,
    });
  const body = form([
    ["SAMLResponse", "PHNhbWw+/w=="],
    ["RelayState", "s"],
  ]);
  assert.equal(await readFormBody(post(body)), body);
  assert.equal(await readFormBody(post(body, "application/x-www-form-urlencoded; charset=utf-8")), body);
  assert.equal(await readFormBody(post(body), body.length), body);
  assert.equal(await readFormBody(post(body), body.length - 1), null);
  assert.equal(await readFormBody(post(body, "multipart/form-data; boundary=x")), null);
  assert.equal(await readFormBody(post(body, "application/json")), null);
  assert.equal(await readFormBody(new Request("https://app.example.com/sso/saml/finish", { method: "POST" })), null);
});

test("text is escaped for HTML, in an element or an attribute", () => {
  assert.equal(escapeHTML(`<a href="x">'&'</a>`), "&#60;a href=&#34;x&#34;&#62;&#39;&#38;&#39;&#60;/a&#62;");
  assert.equal(escapeHTML("PHNhbWw+/w=="), "PHNhbWw+/w==");
});

test("the relay page posts both fields on to the app's own finish, by its nonce'd script, every value escaped", () => {
  const page = samlRelayPage({ samlResponse: `"><script>alert(1)</script>`, relayState: "a&b" }, "bm9uY2U=");
  assert.ok(page.startsWith("<!doctype html>"));
  assert.ok(page.includes(`<form id="saml" method="post" action="${SAML_FINISH_PATH}">`));
  assert.ok(page.includes(`name="SAMLResponse" value="&#34;&#62;&#60;script&#62;alert(1)&#60;/script&#62;"`));
  assert.ok(page.includes(`name="RelayState" value="a&#38;b"`));
  assert.ok(page.includes(`<script nonce="bm9uY2U=">document.getElementById("saml").submit();</script>`));
  assert.ok(page.includes("<noscript><p>"));
  // The only script is the page's own: nothing that came in the post became one.
  assert.equal(page.match(/<script/g)?.length, 1);
});

test("only a post from the app's own pages finishes a SAML sign-in", () => {
  const app = "https://app.example.com";
  const headers = (h: Record<string, string>) => new Headers(h);
  assert.equal(postedFromApp(headers({ "sec-fetch-site": "same-origin" }), app), true);
  assert.equal(postedFromApp(headers({ "sec-fetch-site": "same-origin", origin: "https://evil.example" }), app), true);
  assert.equal(postedFromApp(headers({ "sec-fetch-site": "cross-site", origin: app }), app), false);
  assert.equal(postedFromApp(headers({ "sec-fetch-site": "same-site" }), app), false);
  assert.equal(postedFromApp(headers({ "sec-fetch-site": "none" }), app), false);
  assert.equal(postedFromApp(headers({ origin: app }), app), true);
  assert.equal(postedFromApp(headers({ origin: "https://app.example.com" }), `${app}/`), true);
  assert.equal(postedFromApp(headers({ origin: "https://evil.example" }), app), false);
  assert.equal(postedFromApp(headers({ origin: "null" }), app), false);
  assert.equal(postedFromApp(headers({}), app), false);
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

test("SAML's entity ID and ACS URL are the app's /sso/saml/<workspace ID>, the workspace's own", () => {
  const id = "workspace_01kc54x3swfmn9p7jcbnq7z2mw";
  assert.equal(samlServiceProviderUrl("https://app.example.com", id), `https://app.example.com/sso/saml/${id}`);
  assert.equal(samlServiceProviderUrl("http://localhost:3002/", id), `http://localhost:3002/sso/saml/${id}`);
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
