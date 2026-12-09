import assert from "node:assert/strict";
import { test } from "node:test";
import {
  comingSoon,
  comingSoonRedirect,
  contentSecurityPolicy,
  createNonce,
  createRequestId,
  loadEnvironment,
  localizeUrl,
  preferenceCookie,
  preferenceDomain,
  responseHeaders,
  robotsRules,
  siteUrls,
  teamDocsEnabled,
  userContentOrigins,
  wwwRedirect,
} from "./index.ts";

test("APP_ENV has no default and only full names", () => {
  assert.throws(() => loadEnvironment({}), /APP_ENV is not set/);
  assert.throws(() => loadEnvironment({ APP_ENV: "prod" }), /not one of/);
  assert.equal(loadEnvironment({ APP_ENV: "production", API_ORIGIN: "x" }, ["API_ORIGIN"]), "production");
});

test("a required setting may be missing only locally, and its value is never printed", () => {
  assert.equal(loadEnvironment({ APP_ENV: "local" }, ["API_ORIGIN"]), "local");
  for (const APP_ENV of ["test", "staging", "production"]) {
    assert.throws(() => loadEnvironment({ APP_ENV }, ["API_ORIGIN"]), /not set in .*: API_ORIGIN/);
  }
  assert.throws(
    () => loadEnvironment({ APP_ENV: "staging", SECRET: "hunter2" }, ["SECRET", "API_ORIGIN"]),
    (err: Error) => !err.message.includes("hunter2"),
  );
});

test("noindex everywhere but production", () => {
  for (const env of ["local", "test", "staging"] as const) {
    assert.equal(responseHeaders(env)["X-Robots-Tag"], "noindex");
  }
  assert.equal(responseHeaders("production")["X-Robots-Tag"], undefined);
  assert.equal(responseHeaders("production")["X-Content-Type-Options"], "nosniff");
});

test("www. redirects to the bare domain, keeping the path and query", () => {
  assert.equal(wwwRedirect("www.useharbinger.com", "/a/b?c=d"), "https://useharbinger.com/a/b?c=d");
  assert.equal(wwwRedirect("WWW.useharbinger.com:443", "/"), "https://useharbinger.com:443/");
  for (const host of ["useharbinger.com", "docs.useharbinger.com", "172.19.0.2:3000", "www.", "", null]) {
    assert.equal(wwwRedirect(host, "/"), null, `${host} was redirected`);
  }
});

test("the team's docs are everywhere but production", () => {
  assert.equal(teamDocsEnabled("production"), false);
  for (const env of ["local", "test", "staging"] as const) assert.equal(teamDocsEnabled(env), true);
});

test("production says whether it's coming soon; elsewhere it's off unless set", () => {
  assert.throws(() => comingSoon({ APP_ENV: "production" }), /COMING_SOON is not set in production/);
  assert.equal(comingSoon({ APP_ENV: "production", COMING_SOON: "true" }), true);
  assert.equal(comingSoon({ APP_ENV: "production", COMING_SOON: "false" }), false);
  assert.equal(comingSoon({ APP_ENV: "staging" }), false);
  assert.equal(comingSoon({ APP_ENV: "local", COMING_SOON: "true" }), true);
  assert.throws(() => comingSoon({ APP_ENV: "staging", COMING_SOON: "yes" }), /neither true nor false/);
});

test("coming soon, every page goes to /, but not / or its assets", () => {
  assert.equal(comingSoonRedirect("/"), null);
  assert.equal(comingSoonRedirect("/_next/static/chunks/main.js"), null);
  assert.equal(comingSoonRedirect("/favicon.ico"), null);
  assert.equal(comingSoonRedirect("/livez"), null);
  assert.equal(comingSoonRedirect("/readyz"), null);
  for (const path of [
    "/robots.txt",
    "/sitemap.xml",
    "/manifest.webmanifest",
    "/icon.svg",
    "/apple-icon.png",
    "/opengraph-image",
    "/icons/192.png",
    "/brand/email/wordmark-void-on-bone@2x.png",
  ]) {
    assert.equal(comingSoonRedirect(path), null, `${path} is the site's own, coming soon or not`);
  }
  for (const path of [
    "/engineering",
    "/llms.txt",
    "/api/search",
    "/get-started.md",
    "/livez/x",
    "/readyz/x",
    "/sitemap.xml/x",
    "/pricing/opengraph-image",
  ]) {
    assert.equal(comingSoonRedirect(path), "/");
  }
});

test("robots.txt lets crawlers read every page everywhere, and only production offers its sitemap", () => {
  for (const environment of ["local", "test", "staging", "production"] as const) {
    const robots = robotsRules(environment, "https://example.test");
    // Never a disallow: outside production each page says noindex, and a crawler turned away would never read it.
    assert.deepEqual(robots.rules, [{ userAgent: "*", allow: "/" }], environment);
    assert.equal(responseHeaders(environment)["X-Robots-Tag"] === "noindex", environment !== "production");
    if (environment === "production") {
      assert.equal(robots.sitemap, "https://example.test/sitemap.xml");
    } else {
      assert.equal("sitemap" in robots, false, environment);
    }
  }
});

test("each environment links to its own sites", () => {
  assert.equal(siteUrls("production").docs, "https://docs.useharbinger.com");
  assert.equal(siteUrls("staging").www, "https://useharbinger.dev");
  assert.equal(siteUrls("local").docs, "http://localhost:3001");
});

test("a preference is shared by every site of an environment", () => {
  assert.equal(preferenceDomain("useharbinger.com"), "useharbinger.com");
  assert.equal(preferenceDomain("docs.useharbinger.dev"), "useharbinger.dev");
  assert.equal(preferenceDomain("acme.useharbinger.com"), "useharbinger.com");
  assert.equal(preferenceDomain("localhost"), undefined);
  assert.equal(preferenceDomain("127.0.0.1"), undefined);
  assert.equal(
    preferenceCookie("theme", "dark", "docs.useharbinger.com", true),
    "harbinger-theme=dark; Path=/; Max-Age=31536000; SameSite=Lax; Domain=useharbinger.com; Secure",
  );
  assert.equal(
    preferenceCookie("theme", "light", "localhost", false),
    "harbinger-theme=light; Path=/; Max-Age=31536000; SameSite=Lax",
  );
});

test("a link to production leads to the same page in this environment", () => {
  assert.equal(
    localizeUrl("https://api.useharbinger.com/openapi.json", "staging"),
    "https://api.useharbinger.dev/openapi.json",
  );
  assert.equal(localizeUrl("https://useharbinger.com/signup", "local"), "http://localhost:3000/signup");
  assert.equal(localizeUrl("https://docs.useharbinger.com", "staging"), "https://docs.useharbinger.dev");
  assert.equal(localizeUrl("https://api.useharbinger.com/x", "production"), "https://api.useharbinger.com/x");
  assert.equal(localizeUrl("https://useharbinger.community/", "staging"), "https://useharbinger.community/");
  assert.equal(localizeUrl("/get-started", "staging"), "/get-started");
});

// The policy as a map of directive to its sources.
function directives(policy: string): Map<string, string[]> {
  return new Map(
    policy.split("; ").map((d) => {
      const [name, ...sources] = d.split(" ");
      return [name, sources];
    }),
  );
}

test("every response gets a nonce of its own", () => {
  const nonces = new Set(Array.from({ length: 100 }, createNonce));
  assert.equal(nonces.size, 100);
  for (const nonce of nonces) {
    assert.match(nonce, /^[A-Za-z0-9+/]{22}==$/);
  }
});

test("scripts run only with the response's nonce, in every environment", () => {
  for (const env of ["local", "test", "staging", "production"] as const) {
    const csp = directives(contentSecurityPolicy(env, "abc123=="));
    assert.deepEqual(csp.get("script-src"), ["'nonce-abc123=='", "'strict-dynamic'"]);
    assert.deepEqual(csp.get("style-src"), ["'self'", "'nonce-abc123=='"]);
    assert.deepEqual(csp.get("style-src-attr"), ["'unsafe-inline'"]);
    assert.deepEqual(csp.get("default-src"), ["'self'"]);
    assert.deepEqual(csp.get("connect-src"), ["'self'"]);
    assert.deepEqual(csp.get("object-src"), ["'none'"]);
    assert.deepEqual(csp.get("base-uri"), ["'none'"]);
    assert.deepEqual(csp.get("form-action"), ["'self'"]);
    assert.deepEqual(csp.get("frame-ancestors"), ["'none'"]);
    for (const [name, sources] of csp) {
      if (name !== "style-src-attr") {
        assert.ok(!sources.includes("'unsafe-inline'"), `${env}: ${name} allows 'unsafe-inline'`);
      }
      assert.ok(!sources.includes("'unsafe-eval'"), `${env}: ${name} allows 'unsafe-eval'`);
    }
  }
});

// The authorization page sends the browser to an app's redirect URI, on another origin, by navigating: form-action
// 'self' would block a form's redirect there, so nothing may also restrict where the page navigates.
test("a page may navigate to another origin, though its forms post only to itself", () => {
  for (const env of ["local", "test", "staging", "production"] as const) {
    const csp = directives(contentSecurityPolicy(env, "abc123=="));
    assert.equal(csp.has("navigate-to"), false, `${env}: navigate-to`);
    assert.deepEqual(csp.get("form-action"), ["'self'"]);
  }
});

test("only the local dev server may eval, and insert styles without the nonce", () => {
  const dev = directives(contentSecurityPolicy("local", "abc123==", true));
  assert.deepEqual(dev.get("script-src"), ["'nonce-abc123=='", "'strict-dynamic'", "'unsafe-eval'"]);
  assert.deepEqual(dev.get("style-src"), ["'self'", "'unsafe-inline'"]);
  for (const env of ["test", "staging", "production"] as const) {
    const csp = contentSecurityPolicy(env, "abc123==", true);
    assert.ok(!csp.includes("unsafe-eval"), `${env} allows eval`);
    assert.deepEqual(directives(csp).get("style-src"), ["'self'", "'nonce-abc123=='"]);
  }
});

test("everything over HTTPS outside local and test", () => {
  assert.ok(directives(contentSecurityPolicy("staging", "abc123==")).has("upgrade-insecure-requests"));
  assert.ok(directives(contentSecurityPolicy("production", "abc123==")).has("upgrade-insecure-requests"));
  assert.ok(!directives(contentSecurityPolicy("local", "abc123==")).has("upgrade-insecure-requests"));
  assert.ok(!directives(contentSecurityPolicy("test", "abc123==")).has("upgrade-insecure-requests"));
});

test("people's pictures are shown, and uploaded, only from the origins configured", () => {
  const none = directives(contentSecurityPolicy("staging", "abc123=="));
  assert.deepEqual(none.get("img-src"), ["'self'", "data:", "blob:"]);
  assert.deepEqual(none.get("connect-src"), ["'self'"]);
  const csp = directives(
    contentSecurityPolicy("staging", "abc123==", false, {
      content: "https://avatars.example.dev",
      upload: "https://s3.example.dev",
    }),
  );
  assert.deepEqual(csp.get("img-src"), ["'self'", "data:", "blob:", "https://avatars.example.dev"]);
  assert.deepEqual(csp.get("connect-src"), ["'self'", "https://s3.example.dev"]);
});

test("people's files come from both origins or neither, RustFS locally, HTTPS once deployed", () => {
  assert.deepEqual(userContentOrigins({ APP_ENV: "local" }), {
    content: "http://127.0.0.1:9000",
    upload: "http://127.0.0.1:9000",
  });
  for (const APP_ENV of ["test", "staging", "production"]) {
    assert.equal(userContentOrigins({ APP_ENV }), null, `${APP_ENV}: off without either`);
  }
  assert.deepEqual(
    userContentOrigins({
      APP_ENV: "staging",
      USER_CONTENT_ORIGIN: "https://bucket.example.dev/",
      USER_CONTENT_UPLOAD_ORIGIN: "https://s3.example.dev",
    }),
    { content: "https://bucket.example.dev", upload: "https://s3.example.dev" },
  );
  assert.throws(
    () => userContentOrigins({ APP_ENV: "staging", USER_CONTENT_ORIGIN: "https://bucket.example.dev" }),
    /USER_CONTENT_UPLOAD_ORIGIN is not set/,
  );
  const both = (content: string, APP_ENV = "staging") =>
    userContentOrigins({ APP_ENV, USER_CONTENT_ORIGIN: content, USER_CONTENT_UPLOAD_ORIGIN: "https://s3.example.dev" });
  assert.throws(() => both("http://bucket.example.dev"), /USER_CONTENT_ORIGIN is not an https origin/);
  assert.throws(() => both("https://bucket.example.dev/avatars"), /more than an origin/);
  assert.throws(
    () => both("not a url secret-value"),
    (err: Error) => /not a URL/.test(err.message) && !err.message.includes("secret-value"),
  );
  assert.equal(both("http://127.0.0.1:9000", "local")?.content, "http://127.0.0.1:9000");
});

test("a nonce that isn't base64 can't reach the header", () => {
  for (const nonce of ["", "a'; script-src *", "a b", "a;b"]) {
    assert.throws(() => contentSecurityPolicy("production", nonce), /not base64/);
  }
});

test("a request ID is a new UUIDv7 each time, ordered by time", () => {
  const id = createRequestId(Date.UTC(2026, 11, 8));
  assert.match(id, /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
  assert.equal(id.slice(0, 13).replace("-", ""), Date.UTC(2026, 11, 8).toString(16).padStart(12, "0"));
  assert.notEqual(createRequestId(), createRequestId());
  assert.ok(createRequestId(1000) < createRequestId(2000));
});
