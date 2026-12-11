import assert from "node:assert/strict";
import { test } from "node:test";
import {
  appComingSoon,
  appComingSoonRedirect,
  comingSoon,
  comingSoonRedirect,
  contentSecurityPolicy,
  cookieDomain,
  createNonce,
  createRequestId,
  loadEnvironment,
  localUrls,
  originSetting,
  ownUrl,
  localizeText,
  localizeUrl,
  preferenceCookie,
  policySettings,
  policyUrl,
  productionText,
  productionUrls,
  resourceSettings,
  resourceUrl,
  statusSummaryUrl,
  responseHeaders,
  robotsRules,
  securityContact,
  securityTxt,
  signedInHintCookie,
  signedInHinted,
  singleWorkspaceRedirect,
  signedInHintName,
  signedInHintValue,
  siteSettings,
  siteUrl,
  siteUrls,
  teamDocsEnabled,
  userContentOrigins,
  workspaceMode,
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
    assert.throws(
      () => loadEnvironment({ APP_ENV }, ["API_ORIGIN"]),
      /API_ORIGIN is not set in [a-z]+: it takes where this server reaches the API, an origin such as /,
    );
  }
  assert.throws(
    () => loadEnvironment({ APP_ENV: "staging", SECRET: "hunter2" }, ["SECRET", "API_ORIGIN"]),
    (err: Error) => !err.message.includes("hunter2"),
  );
  assert.throws(
    () => loadEnvironment({ APP_ENV: "prod" }),
    (err: Error) => !err.message.includes('"prod"'),
  );
});

test("an origin setting that is wrong says what it takes, never what it was", () => {
  for (const value of ["not a url", "http://example.com", "https://example.com/path"]) {
    assert.throws(
      () => originSetting("USER_CONTENT_ORIGIN", value, true),
      (err: Error) =>
        err.message.startsWith("USER_CONTENT_ORIGIN is ") &&
        err.message.includes("it takes an https origin") &&
        !err.message.includes(value),
    );
  }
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

test("coming soon is a launch switch: open unless set, and only true or false when it is", () => {
  assert.equal(comingSoon({ APP_ENV: "production" }), false);
  assert.equal(comingSoon({ APP_ENV: "production", COMING_SOON: "" }), false);
  assert.equal(comingSoon({ APP_ENV: "production", COMING_SOON: "true" }), true);
  assert.equal(comingSoon({ APP_ENV: "production", COMING_SOON: "false" }), false);
  assert.equal(comingSoon({ APP_ENV: "staging" }), false);
  assert.equal(comingSoon({ APP_ENV: "local", COMING_SOON: "true" }), true);
  for (const value of ["yes", "TRUE", "1"]) {
    assert.throws(() => comingSoon({ APP_ENV: "production", COMING_SOON: value }), /neither true nor false/);
  }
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
    "/apple-touch-icon.png",
    "/apple-touch-icon-precomposed.png",
    "/opengraph-image",
    "/.well-known/security.txt",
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
    "/.well-known/security.txt/x",
    "/.well-known/other.txt",
  ]) {
    assert.equal(comingSoonRedirect(path), "/");
  }
});

test("coming soon, every page of the app goes to www's coming-soon page, but not its probes or assets", () => {
  for (const path of ["/", "/login", "/acme/settings", "/settings/tokens"]) {
    assert.equal(appComingSoonRedirect(path, "https://example.com"), "https://example.com/");
  }
  for (const path of ["/livez", "/readyz", "/_next/static/chunks/main.js", "/favicon.ico", "/icon.svg"]) {
    assert.equal(appComingSoonRedirect(path, "https://example.com"), null, `${path} answers, coming soon or not`);
  }
});

test("the app closes only toward a site, since without one there's no coming-soon page", () => {
  const open = { APP_ENV: "production", COMING_SOON: "false", SITE_PUBLIC_URL: "none" };
  assert.equal(appComingSoon(open), null);
  assert.equal(
    appComingSoon({ ...open, COMING_SOON: "true", SITE_PUBLIC_URL: "https://example.com" }),
    "https://example.com",
  );
  assert.throws(
    () => appComingSoon({ ...open, COMING_SOON: "true" }),
    /COMING_SOON is true, but SITE_PUBLIC_URL is none/,
  );
});

test("the workspace mode is multi unless it says single, and only single or multi when it does", () => {
  for (const environment of ["local", "test", "staging", "production"]) {
    assert.equal(workspaceMode({ APP_ENV: environment }), "multi");
    assert.equal(workspaceMode({ APP_ENV: environment, WORKSPACE_MODE: "" }), "multi");
    assert.equal(workspaceMode({ APP_ENV: environment, WORKSPACE_MODE: "multi" }), "multi");
    assert.equal(workspaceMode({ APP_ENV: environment, WORKSPACE_MODE: "single" }), "single");
  }
  for (const value of ["one", "Single", "MULTI", "single ", "true"]) {
    assert.throws(
      () => workspaceMode({ APP_ENV: "production", WORKSPACE_MODE: value }),
      /^Error: WORKSPACE_MODE is neither single nor multi/,
    );
  }
});

test("in single-workspace mode, every page of the site goes to the app, but not its probes or assets", () => {
  for (const path of ["/", "/pricing", "/about", "/terms", "/login"]) {
    assert.equal(singleWorkspaceRedirect(path, "https://app.example.com"), "https://app.example.com/");
  }
  for (const path of [
    "/livez",
    "/readyz",
    "/_next/static/chunks/main.js",
    "/robots.txt",
    "/.well-known/security.txt",
  ]) {
    assert.equal(singleWorkspaceRedirect(path, "https://app.example.com"), null, `${path} answers in either mode`);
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

test("security.txt says where to report a vulnerability, by RFC 9116, from the site serving it", () => {
  const now = new Date(Date.UTC(2026, 11, 8, 14, 23, 45));
  assert.equal(
    securityTxt("mailto:security@example.com", "https://example.com/security", "https://docs.example.com", now),
    [
      "Contact: mailto:security@example.com",
      "Expires: 2027-12-03T00:00:00Z",
      "Policy: https://example.com/security",
      "Preferred-Languages: en",
      "Canonical: https://docs.example.com/.well-known/security.txt",
      "",
    ].join("\n"),
  );
  // An install with no security policy of its own leaves the optional field out.
  assert.doesNotMatch(securityTxt("https://example.com/report", null, "https://docs.example.com", now), /Policy/);
});

test("security.txt's contact is the install's own: its SECURITY_CONTACT, else its policy, else none", () => {
  const policy = "https://example.com/security";
  const env = { APP_ENV: "production" };
  assert.equal(
    securityContact({ ...env, SECURITY_CONTACT: "https://example.com/report" }, policy),
    "https://example.com/report",
  );
  assert.equal(
    securityContact({ ...env, SECURITY_CONTACT: "mailto:security@example.com" }, null),
    "mailto:security@example.com",
  );
  assert.equal(securityContact(env, policy), policy);
  assert.equal(securityContact({ ...env, SECURITY_CONTACT: " " }, policy), policy);
  assert.equal(securityContact(env, null), null);
  for (const contact of ["http://example.org/report", "report@example.org", "mailto:nobody", "ftp://example.com"]) {
    assert.throws(
      () => securityContact({ ...env, SECURITY_CONTACT: contact }, policy),
      (err: Error) => err.message.startsWith("SECURITY_CONTACT is ") && !err.message.includes(contact),
      contact,
    );
  }
});

test("the status page and support are optional: unset or blank, there's none, and no link to one", () => {
  for (const env of [{ APP_ENV: "production" }, { APP_ENV: "local" }]) {
    for (const resource of ["status", "support"] as const) {
      assert.equal(resourceUrl(env, resource), null);
      assert.equal(resourceUrl({ ...env, [resourceSettings[resource]]: " " }, resource), null);
    }
  }
  assert.throws(() => resourceUrl({}, "status"), /APP_ENV is not set/);
});

test("the status page is a URL, path and all, and HTTPS outside local and test", () => {
  const env = { APP_ENV: "production" };
  assert.equal(
    resourceUrl({ ...env, STATUS_PAGE_URL: "https://status.example.com" }, "status"),
    "https://status.example.com",
  );
  assert.equal(
    resourceUrl({ ...env, STATUS_PAGE_URL: "https://example.com/status/" }, "status"),
    "https://example.com/status",
  );
  assert.equal(
    resourceUrl({ APP_ENV: "local", STATUS_PAGE_URL: "http://status.test" }, "status"),
    "http://status.test",
  );
  for (const value of [
    "status.example.com",
    "http://status.example.com",
    "https://status.example.com/?q=1",
    "mailto:status@example.com",
    "none",
  ]) {
    assert.throws(
      () => resourceUrl({ ...env, STATUS_PAGE_URL: value }, "status"),
      (err: Error) => err.message.startsWith("STATUS_PAGE_URL is ") && !err.message.includes(value),
      value,
    );
  }
});

test("support is an https URL or a mailto: address", () => {
  const env = { APP_ENV: "production" };
  assert.equal(resourceUrl({ ...env, SUPPORT_URL: "https://example.com/help" }, "support"), "https://example.com/help");
  assert.equal(resourceUrl({ ...env, SUPPORT_URL: "mailto:help@example.com" }, "support"), "mailto:help@example.com");
  for (const value of ["help@example.com", "mailto:nobody", "http://example.com/help", "ftp://example.com"]) {
    assert.throws(
      () => resourceUrl({ ...env, SUPPORT_URL: value }, "support"),
      (err: Error) => err.message.startsWith("SUPPORT_URL is ") && !err.message.includes(value),
      value,
    );
  }
});

test("security.txt's fields are RFC 9116's, each once, and its Expires is ahead and under a year", () => {
  const now = new Date();
  for (const policy of ["https://example.com/security", null]) {
    for (const origin of ["https://example.com", "http://localhost:3001"]) {
      const text = securityTxt("https://example.com/report", policy, origin, now);
      // Lines end in LF (or CRLF), the last one too, and each is a field: a name, ": " and a value.
      assert.match(text, /\n$/);
      const lines = text.replace(/\r?\n$/, "").split(/\r?\n/);
      const fields = new Map<string, string>();
      for (const line of lines) {
        const field = /^([A-Za-z0-9-]+): (\S.*)$/.exec(line);
        assert.ok(field, `${line} is a field`);
        assert.ok(!fields.has(field[1]), `${field[1]} appears once`);
        fields.set(field[1], field[2]);
      }
      const expected = ["Canonical", "Contact", "Expires", ...(policy ? ["Policy"] : []), "Preferred-Languages"];
      assert.deepEqual([...fields.keys()].sort(), expected);
      assert.match(fields.get("Contact")!, /^https:\/\//);
      assert.equal(fields.get("Policy"), policy ?? undefined);
      assert.equal(fields.get("Canonical"), `${origin}/.well-known/security.txt`);
      assert.equal(fields.get("Preferred-Languages"), "en");
      // An RFC 3339 time in UTC, ahead of now and less than a year away.
      const expires = fields.get("Expires")!;
      assert.match(expires, /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$/);
      const until = Date.parse(expires) - now.getTime();
      assert.ok(until > 300 * 24 * 60 * 60 * 1000, "Expires is months ahead");
      assert.ok(until < 365 * 24 * 60 * 60 * 1000, "Expires is under a year away");
    }
  }
});

const cloud = {
  APP_ENV: "production",
  SITE_PUBLIC_URL: "https://useharbinger.com",
  APP_PUBLIC_URL: "https://app.useharbinger.com",
  API_PUBLIC_URL: "https://api.useharbinger.com",
  MCP_PUBLIC_URL: "https://mcp.useharbinger.com",
  DOCS_PUBLIC_URL: "https://docs.useharbinger.com",
};
const staging = siteUrls({
  APP_ENV: "staging",
  SITE_PUBLIC_URL: "https://useharbinger.dev",
  APP_PUBLIC_URL: "https://app.useharbinger.dev",
  API_PUBLIC_URL: "https://api.useharbinger.dev",
  MCP_PUBLIC_URL: "https://mcp.useharbinger.dev",
  DOCS_PUBLIC_URL: "https://docs.useharbinger.dev",
});
const local = siteUrls({ APP_ENV: "local" });

test("an install's addresses are its settings, never assumed from its environment", () => {
  assert.deepEqual(siteUrls(cloud), productionUrls);
  assert.deepEqual(local, localUrls);
  // Kept as origins: a trailing slash goes, and a host is lower case.
  assert.equal(siteUrl({ ...cloud, APP_PUBLIC_URL: "https://App.Example.com/" }, "app"), "https://app.example.com");
  assert.equal(
    siteUrl({ ...cloud, MCP_PUBLIC_URL: "https://api.example.com/mcp/" }, "mcp"),
    "https://api.example.com/mcp",
  );
  for (const APP_ENV of ["test", "staging", "production"]) {
    for (const site of ["www", "app", "api", "mcp", "docs"] as const) {
      const name = siteSettings[site];
      assert.throws(() => siteUrl({ APP_ENV }, site), new RegExp(`^Error: ${name} is not set in ${APP_ENV}: it takes`));
    }
  }
});

test("the site and the docs may be none, said outright; the app, the API and the MCP server may not", () => {
  const none = { ...cloud, SITE_PUBLIC_URL: "none", DOCS_PUBLIC_URL: "none" };
  assert.deepEqual(siteUrls(none), { ...productionUrls, www: null, docs: null });
  for (const site of ["app", "api", "mcp"] as const) {
    assert.throws(() => siteUrl({ ...cloud, [siteSettings[site]]: "none" }, site), /can't be none/);
  }
  assert.throws(() => siteUrl({ APP_ENV: "production" }, "www"), /SITE_PUBLIC_URL is not set .*, or none$/);
});

test("an address is HTTPS but on loopback, an origin but the MCP server's, and its value is never printed", () => {
  for (const host of ["localhost:3002", "127.0.0.1:3002", "[::1]:3002"]) {
    assert.equal(siteUrl({ ...cloud, APP_PUBLIC_URL: `http://${host}` }, "app"), `http://${host}`);
  }
  assert.equal(siteUrl({ ...cloud, APP_ENV: "test", APP_PUBLIC_URL: "http://app.test" }, "app"), "http://app.test");
  const bad = [
    ["APP_PUBLIC_URL", "http://app.example.com", /is not https/],
    ["APP_PUBLIC_URL", "ftp://app.example.com", /is not https/],
    ["APP_PUBLIC_URL", "harbinger.internal", /is not a URL/],
    ["APP_PUBLIC_URL", "https://example.com/app", /is more than an origin/],
    ["SITE_PUBLIC_URL", "https://example.com?x=1", /is more than an origin/],
    ["DOCS_PUBLIC_URL", "https://user:secret@docs.example.com", /is more than an origin/],
    ["MCP_PUBLIC_URL", "https://example.com/mcp#x", /is more than a URL without a query/],
  ] as const;
  const sites = {
    APP_PUBLIC_URL: "app",
    SITE_PUBLIC_URL: "www",
    DOCS_PUBLIC_URL: "docs",
    MCP_PUBLIC_URL: "mcp",
  } as const;
  for (const [name, value, error] of bad) {
    assert.throws(
      () => siteUrl({ ...cloud, [name]: value }, sites[name] as "app"),
      (err: Error) => error.test(err.message) && err.message.startsWith(name) && !err.message.includes(value),
      `${name}=${value}`,
    );
  }
});

test("each policy is the operator's own, or none, said outright", () => {
  assert.equal(policyUrl({ APP_ENV: "local" }, "terms"), "http://localhost:3000/terms");
  assert.equal(policyUrl({ APP_ENV: "local" }, "privacy"), "http://localhost:3000/privacy");
  assert.equal(
    policyUrl({ APP_ENV: "production", TERMS_OF_SERVICE_URL: "https://example.com/legal/terms/" }, "terms"),
    "https://example.com/legal/terms",
  );
  assert.equal(policyUrl({ APP_ENV: "production", PRIVACY_POLICY_URL: "none" }, "privacy"), null);
  for (const policy of ["terms", "privacy", "security"] as const) {
    assert.throws(
      () => policyUrl({ APP_ENV: "staging" }, policy),
      new RegExp(`^Error: ${policySettings[policy]} is not set in staging: .*, or none$`),
    );
  }
  assert.throws(
    () => policyUrl({ APP_ENV: "production", SECURITY_POLICY_URL: "http://example.com/security" }, "security"),
    /SECURITY_POLICY_URL is not https/,
  );
});

// An install's shared cookies are on the domain it names: never guessed from a host, where a public suffix
// (example.co.uk) would look like any parent domain.
test("the cookies an install's sites share are on the domain it says, or each host's own", () => {
  const alone = {
    APP_ENV: "production",
    APP_PUBLIC_URL: "https://harbinger.example.co.uk",
    SITE_PUBLIC_URL: "none",
    DOCS_PUBLIC_URL: "none",
  };
  assert.equal(cookieDomain({ ...cloud, COOKIE_DOMAIN: "useharbinger.com" }), "useharbinger.com");
  assert.equal(cookieDomain({ ...cloud, COOKIE_DOMAIN: ".UseHarbinger.com " }), "useharbinger.com");
  assert.equal(cookieDomain({ ...cloud, COOKIE_DOMAIN: "none" }), undefined);
  // Without a site there's nothing to share with: each host's own, unless it says otherwise.
  assert.equal(cookieDomain(alone), undefined);
  assert.equal(cookieDomain({ ...alone, COOKIE_DOMAIN: "example.co.uk" }), "example.co.uk");
  // Locally, and at loopback addresses, host-only: a cookie ignores ports, so every app on localhost shares it.
  assert.equal(cookieDomain({ APP_ENV: "local" }), undefined);
  assert.equal(
    cookieDomain({
      APP_ENV: "production",
      APP_PUBLIC_URL: "http://localhost:3002",
      SITE_PUBLIC_URL: "http://localhost:3000",
      DOCS_PUBLIC_URL: "none",
    }),
    undefined,
  );
  // A site at a name needs it said.
  assert.throws(
    () => cookieDomain(cloud),
    /^Error: COOKIE_DOMAIN is not set in production, and the install has a site/,
  );
  for (const [domain, why] of [
    ["example.net", /not a domain APP_PUBLIC_URL is on/],
    ["harbinger.com", /not a domain APP_PUBLIC_URL is on/],
    ["app.useharbinger.com", /not a domain SITE_PUBLIC_URL is on/],
    ["intranet", /not a domain name/],
    ["https://useharbinger.com", /not a domain name/],
    ["useharbinger.com/x", /not a domain name/],
    ["127.0.0.1", /not a domain name/],
  ] as const) {
    assert.throws(
      () => cookieDomain({ ...cloud, COOKIE_DOMAIN: domain }),
      (err: Error) => why.test(err.message) && !err.message.includes(domain),
      domain,
    );
  }
  assert.equal(
    preferenceCookie("theme", "dark", "useharbinger.com", true),
    "harbinger-theme=dark; Path=/; Max-Age=31536000; SameSite=Lax; Domain=useharbinger.com; Secure",
  );
  assert.equal(
    preferenceCookie("theme", "light", undefined, false),
    "harbinger-theme=light; Path=/; Max-Age=31536000; SameSite=Lax",
  );
});

// The hint grants nothing: it's no secret (a page may read it), it carries no more than "1", and it's never the
// session's cookie, which is the app's alone. Who may read it is the install's to say (cookieDomain): with no domain,
// the app's host alone.
test("the signed-in hint is shared by the install's sites, and is never the session", () => {
  assert.equal(signedInHintName, "harbinger-signed-in");
  assert.equal(signedInHintValue, "1");
  assert.doesNotMatch(signedInHintName, /^__Host-|session/);
  assert.deepEqual(signedInHintCookie(staging.app, 60, "useharbinger.dev"), {
    httpOnly: false,
    secure: true,
    sameSite: "lax",
    path: "/",
    maxAge: 60,
    domain: "useharbinger.dev",
  });
  assert.equal(
    signedInHintCookie(productionUrls.app, 0, cookieDomain({ ...cloud, COOKIE_DOMAIN: "useharbinger.com" })).domain,
    "useharbinger.com",
  );
  assert.equal("domain" in signedInHintCookie("https://harbinger.example.co.uk", 60, undefined), false);
  // Locally, localhost's cookies are every port's: www on :3000 reads what the app on :3002 set.
  assert.deepEqual(signedInHintCookie(local.app, 60, cookieDomain({ APP_ENV: "local" })), {
    httpOnly: false,
    secure: false,
    sameSite: "lax",
    path: "/",
    maxAge: 60,
  });
});

test("a request is hinted signed in only by the hint's own value", () => {
  const jar = (cookies: Record<string, string>) => ({
    get: (name: string) => (name in cookies ? { value: cookies[name] } : undefined),
  });
  assert.equal(signedInHinted(jar({ [signedInHintName]: signedInHintValue })), true);
  assert.equal(signedInHinted(jar({})), false);
  assert.equal(signedInHinted(jar({ [signedInHintName]: "0" })), false);
  assert.equal(signedInHinted(jar({ [signedInHintName]: "" })), false);
  assert.equal(signedInHinted(jar({ session: signedInHintValue })), false, "another cookie says nothing");
});

test("a link to production leads to the same page in this environment", () => {
  assert.equal(
    localizeUrl("https://api.useharbinger.com/openapi.json", staging),
    "https://api.useharbinger.dev/openapi.json",
  );
  assert.equal(localizeUrl("https://useharbinger.com/signup", local), "http://localhost:3000/signup");
  assert.equal(localizeUrl("https://docs.useharbinger.com", staging), "https://docs.useharbinger.dev");
  assert.equal(localizeUrl("https://api.useharbinger.com/x", productionUrls), "https://api.useharbinger.com/x");
  assert.equal(localizeUrl("https://useharbinger.community/", staging), "https://useharbinger.community/");
  assert.equal(localizeUrl("/get-started", staging), "/get-started");
  assert.equal(localizeUrl("https://mcp.useharbinger.com", staging), "https://mcp.useharbinger.dev");
  assert.equal(localizeUrl("https://mcp.useharbinger.com", local), "http://localhost:8080/mcp");
  assert.equal(localizeUrl("https://app.useharbinger.com/settings", staging), "https://app.useharbinger.dev/settings");
  assert.equal(localizeUrl("https://app.useharbinger.com/login", local), "http://localhost:3002/login");
  assert.equal(localizeText("Open app.useharbinger.com/settings.", staging), "Open app.useharbinger.dev/settings.");
});

test("text naming production's addresses names this environment's", () => {
  const text = [
    "The API is at `https://api.useharbinger.com`; its MCP server, `https://mcp.useharbinger.com`.",
    "curl https://api.useharbinger.com/users/me",
    "Sign up at useharbinger.com/signup, or read docs.useharbinger.com/api.",
  ].join("\n");
  assert.equal(localizeText(text, productionUrls), text);
  assert.equal(
    localizeText(text, staging),
    [
      "The API is at `https://api.useharbinger.dev`; its MCP server, `https://mcp.useharbinger.dev`.",
      "curl https://api.useharbinger.dev/users/me",
      "Sign up at useharbinger.dev/signup, or read docs.useharbinger.dev/api.",
    ].join("\n"),
  );
  assert.equal(
    localizeText(text, local),
    [
      "The API is at `http://localhost:8080`; its MCP server, `http://localhost:8080/mcp`.",
      "curl http://localhost:8080/users/me",
      "Sign up at localhost:3000/signup, or read localhost:3001/api.",
    ].join("\n"),
  );
  assert.equal(
    localizeText('{"issuer":"https://api.useharbinger.com"}', staging),
    '{"issuer":"https://api.useharbinger.dev"}',
  );
  assert.equal(localizeText("It's useharbinger.com.", staging), "It's useharbinger.dev.");
});

test("a site the install doesn't have keeps production's address", () => {
  const here = { ...productionUrls, www: null, docs: null, app: "https://harbinger.example.com" };
  assert.equal(localizeUrl("https://useharbinger.com/pricing", here), "https://useharbinger.com/pricing");
  assert.equal(localizeUrl("https://app.useharbinger.com/login", here), "https://harbinger.example.com/login");
  assert.equal(
    localizeText("Sign up at useharbinger.com, then open app.useharbinger.com.", here),
    "Sign up at useharbinger.com, then open harbinger.example.com.",
  );
});

test("text names production's addresses only, never part of a longer name", () => {
  for (const text of [
    "support@useharbinger.com",
    "www.useharbinger.com",
    "acme.useharbinger.com",
    "useharbinger.community",
    "useharbinger.com.au",
    "notuseharbinger.com",
    "https://api.useharbinger.dev",
  ]) {
    assert.equal(localizeText(text, staging), text, text);
  }
});

test("text naming this environment's addresses names production's, as the docs are written", () => {
  const text = [
    "The API is at `https://api.useharbinger.com`; its MCP server, `https://mcp.useharbinger.com`.",
    "curl https://api.useharbinger.com/users/me",
    "Sign up at useharbinger.com/signup, or read docs.useharbinger.com/api.",
    "api.useharbinger.com mcp.useharbinger.com useharbinger.com",
  ].join("\n");
  const selfHosted = {
    ...productionUrls,
    www: null,
    app: "https://harbinger.example.com",
    api: "http://localhost:8080",
  };
  for (const [env, here] of Object.entries({ production: productionUrls, staging, local, selfHosted })) {
    assert.equal(productionText(localizeText(text, here), here), text, env);
  }
  assert.equal(productionText("api.useharbinger.dev", staging), "api.useharbinger.com");
  assert.equal(productionText("API.useharbinger.DEV", staging), "api.useharbinger.com");
  assert.equal(productionText("localhost:8080", local), "api.useharbinger.com");
  assert.equal(productionText("localhost:8080/mcp", local), "mcp.useharbinger.com");
  assert.equal(productionText("http://localhost:3001/api", local), "https://docs.useharbinger.com/api");
  // Production's own addresses, and another environment's, are left as typed.
  assert.equal(productionText("api.useharbinger.dev", productionUrls), "api.useharbinger.dev");
  assert.equal(productionText("api.useharbinger.com", staging), "api.useharbinger.com");
  assert.equal(productionText("localhost:8080", staging), "localhost:8080");
});

test("text that isn't one of this environment's addresses is untouched", () => {
  for (const text of [
    "tenant isolation",
    "support@useharbinger.dev",
    "www.useharbinger.dev",
    "acme.useharbinger.dev",
    "useharbinger.devices",
    "notuseharbinger.dev",
    "useharbinger.dev.au",
  ]) {
    assert.equal(productionText(text, staging), text, text);
  }
  for (const text of ["localhost:80800", "mylocalhost:3000", "localhost:5432", "https://localhost:8080"]) {
    assert.equal(productionText(text, local), text, text);
  }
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

test("a rewrite or redirect to the server's own page stays on the origin the request came in on", () => {
  // A loopback host as the server took it, never written as localhost: on another origin, Next would proxy the
  // rewrite over HTTP rather than serve it in the same request.
  for (const origin of [
    "http://127.0.0.1:13783",
    "http://0.0.0.0:3000",
    "http://[::1]:3000",
    "https://app.example.com",
  ]) {
    const url = ownUrl("/_not-found", { url: `${origin}/no-such-workspace?tab=1` });
    assert.equal(url.origin, new URL(origin).origin);
    assert.equal(url.pathname, "/_not-found");
    assert.equal(url.search, "", "the request's query isn't carried to another page");
  }
  assert.equal(
    ownUrl("/acme/members?x=1", { url: "http://127.0.0.1:13783/acme/settings/members" }).href,
    "http://127.0.0.1:13783/acme/members?x=1",
  );
});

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
    assert.deepEqual(csp.get("worker-src"), ["'self'"], "a map's worker, from the site alone");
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
  // A site at http://localhost, tried on one machine: upgrading would send its own links to an HTTPS it doesn't serve.
  assert.ok(
    !directives(contentSecurityPolicy("production", "abc123==", false, null, true)).has("upgrade-insecure-requests"),
  );
});

test("only the app's payment pages let Stripe.js in: its script, its frames and its API, nothing else", () => {
  const none = directives(contentSecurityPolicy("production", "abc123=="));
  assert.equal(none.has("frame-src"), false);
  const csp = directives(contentSecurityPolicy("production", "abc123==", false, null, false, true));
  assert.deepEqual(csp.get("script-src"), ["'nonce-abc123=='", "'strict-dynamic'", "https://js.stripe.com"]);
  assert.deepEqual(csp.get("frame-src"), ["https://js.stripe.com", "https://hooks.stripe.com"]);
  assert.deepEqual(csp.get("connect-src"), ["'self'", "https://api.stripe.com"]);
  assert.deepEqual(csp.get("frame-ancestors"), ["'none'"]);
  assert.deepEqual(csp.get("default-src"), ["'self'"]);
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

test("the status page's summary is optional, an https URL, and never echoed", () => {
  const env = { APP_ENV: "production" };
  assert.equal(statusSummaryUrl(env), null);
  assert.equal(statusSummaryUrl({ ...env, STATUS_SUMMARY_URL: " " }), null);
  assert.equal(
    statusSummaryUrl({ ...env, STATUS_SUMMARY_URL: "https://status.example.com/history/summary.json" }),
    "https://status.example.com/history/summary.json",
  );
  for (const bad of ["http://status.example.com/s.json", "not a url", "https://status.example.com/s.json?token=hush"]) {
    assert.throws(
      () => statusSummaryUrl({ ...env, STATUS_SUMMARY_URL: bad }),
      (err: Error) => err.message.startsWith("STATUS_SUMMARY_URL") && !err.message.includes(bad),
    );
  }
  assert.equal(
    statusSummaryUrl({ APP_ENV: "local", STATUS_SUMMARY_URL: "http://localhost:4000/s.json" }),
    "http://localhost:4000/s.json",
  );
});
