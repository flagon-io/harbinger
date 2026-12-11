// What every web app here shares about where it runs: which environment, checked at boot, and the headers every
// response carries because of it.

/** The environments, always written out in full ("production", never "prod"). */
export const environments = ["local", "test", "staging", "production"] as const;
export type Environment = (typeof environments)[number];

/**
 * Reads APP_ENV and the settings an app names as required, and throws, so the app refuses to start, when any is
 * missing. APP_ENV has no default. A required setting may be left out only locally, where the app falls back to its
 * own local value.
 */
export function loadEnvironment(
  env: Record<string, string | undefined>,
  required: readonly string[] = [],
): Environment {
  const appEnv = env.APP_ENV;
  if (!appEnv) {
    throw new Error(`APP_ENV is not set: one of ${environments.join(", ")}`);
  }
  if (!(environments as readonly string[]).includes(appEnv)) {
    throw new Error(`APP_ENV is not one of ${environments.join(", ")}`);
  }
  if (appEnv !== "local") {
    const missing = required.find((name) => !env[name]);
    if (missing) {
      // The name, and what it takes: a setting's value is never printed.
      const takes = requiredSettings[missing];
      throw new Error(`${missing} is not set in ${appEnv}${takes ? `: it takes ${takes}` : ""}`);
    }
  }
  return appEnv as Environment;
}

/** What each setting loadEnvironment may require takes, for the error that stops the process without it. */
export const requiredSettings: Record<string, string> = {
  API_ORIGIN: "where this server reaches the API, an origin such as http://api.internal:8080",
};

/**
 * The headers on every response. The security baseline goes everywhere. Everywhere but production also gets
 * noindex, so staging never shows up in search. That comes from APP_ENV when the app runs, never from a file someone
 * has to remember to change, and robots.txt never disallows crawling, which would stop crawlers reading the noindex.
 */
export function responseHeaders(environment: Environment): Record<string, string> {
  const headers: Record<string, string> = {
    "Strict-Transport-Security": "max-age=63072000; includeSubDomains",
    "X-Content-Type-Options": "nosniff",
    "Referrer-Policy": "strict-origin-when-cross-origin",
    "Permissions-Policy": "camera=(), microphone=(), geolocation=()",
    "Cross-Origin-Opener-Policy": "same-origin",
    "Cross-Origin-Resource-Policy": "same-origin",
  };
  if (environment !== "production") {
    headers["X-Robots-Tag"] = "noindex";
  }
  return headers;
}

/**
 * Where a request to a www. host belongs: the same path and query on the bare domain, over HTTPS. The bare domain is
 * canonical (useharbinger.com, never www.useharbinger.com), so each page has one address. Returns null for any other
 * host, so a request to the bare domain, or a health check to the Machine's own address, is never redirected.
 */
export function wwwRedirect(host: string | null, pathAndQuery: string): string | null {
  const name = (host ?? "").toLowerCase();
  if (!name.startsWith("www.") || name.length <= "www.".length) {
    return null;
  }
  return `https://${name.slice("www.".length)}${pathAndQuery}`;
}

/**
 * Whether the docs show the team's own sections (Engineering, Design) beside the public ones: everywhere but
 * production. Decided as each request is served, from the environment the server runs in, never at build time: one
 * image runs in every environment.
 */
export function teamDocsEnabled(environment: Environment): boolean {
  return environment !== "production";
}

/**
 * Whether the install is closed until launch, from COMING_SOON: www and the docs show the coming-soon page at / and
 * send every other page there, and the app sends every page to www's. A launch switch for an install with a public
 * site to launch: unset, it's open, since closing is only ever for a launch still to come, and an install without one
 * never needs to name it. Our own deployments say it either way (.deploy/fly), and a test holds them to it. Anything
 * but true or false is a mistake, and throws: each app checks it as it starts.
 */
export function comingSoon(env: Record<string, string | undefined>): boolean {
  const value = env.COMING_SOON;
  if (value === "true") return true;
  if (value === "false" || !value) return false;
  throw new Error("COMING_SOON is neither true nor false: true keeps the install closed, false or unset opens it");
}

/** How many workspaces the install runs: as many as people make, or one. */
export type WorkspaceMode = "single" | "multi";

/**
 * The install's workspace mode, from WORKSPACE_MODE, as the API reads it: multi unless it says single, in every
 * environment. Single runs one workspace, for a business hosting Harbinger for itself: the app shows no way to switch
 * workspaces or make another, and the site shows no pages of its own, sending everyone to the app. Anything but single
 * or multi is a mistake, and throws: each app checks it as it starts.
 */
export function workspaceMode(env: Record<string, string | undefined>): WorkspaceMode {
  const value = env.WORKSPACE_MODE;
  if (value === "single") return "single";
  if (value === "multi" || !value) return "multi";
  throw new Error(
    "WORKSPACE_MODE is neither single nor multi: single runs one workspace, and multi (the default) as many as people make",
  );
}

/**
 * Where a request to the site goes where the install runs a single workspace: the site has no pages to show, since
 * there's nothing to market, so every page, / included, goes to the app's home, which opens the workspace (307, so
 * nothing remembers it should the mode change). Null, as comingSoonRedirect says, for the probes, what a page is built
 * from, and what crawlers, browsers and launchers read.
 */
export function singleWorkspaceRedirect(pathname: string, app: string): string | null {
  return appComingSoonRedirect(pathname, app);
}

/** The web apps' liveness probe, Fly's health check: it answers from the process alone and touches nothing else. */
export const livenessPath = "/livez";

/** www's readiness probe, whether it reaches the API: the deploy's smoke test asks it, never Fly's health check. */
export const readinessPath = "/readyz";

/**
 * What crawlers, browsers and launchers read at the site's root, served as they are even while it's coming soon: the
 * home page's Open Graph image among them, the one card a link can unfurl into until launch.
 */
const siteFiles = [
  "/robots.txt",
  "/sitemap.xml",
  "/manifest.webmanifest",
  "/icon.svg",
  "/apple-icon.png",
  "/apple-touch-icon.png",
  "/apple-touch-icon-precomposed.png",
  "/opengraph-image",
  "/.well-known/security.txt",
];

/**
 * Where a request goes while the app is coming soon: every page to /, the coming-soon page, for now (307, so nothing
 * remembers it). Null for / itself, for what the page is built from (Next's assets), for what crawlers, browsers and
 * launchers read (robots.txt, the sitemap, the manifest and the icons), for where to report a vulnerability
 * (security.txt), for the brand files emails show (/brand/), and
 * for the probes, which must answer whether or not the app is open.
 */
export function comingSoonRedirect(pathname: string): string | null {
  if (
    pathname === "/" ||
    pathname.startsWith("/_next/") ||
    pathname === "/favicon.ico" ||
    pathname === livenessPath ||
    pathname === readinessPath ||
    pathname.startsWith("/icons/") ||
    pathname.startsWith("/brand/") ||
    siteFiles.includes(pathname)
  ) {
    return null;
  }
  return "/";
}

/**
 * Where a request to the app (the signed-in product) goes while it's coming soon: it has no page of its own to show
 * until launch, so every page, its / included, goes to the site's coming-soon page at www (307, so nothing remembers
 * it). Null, as comingSoonRedirect says, for the probes and what a page is built from.
 */
export function appComingSoonRedirect(pathname: string, www: string): string | null {
  if (pathname !== "/" && comingSoonRedirect(pathname) === null) {
    return null;
  }
  return `${www}/`;
}

/**
 * Whether the app is closed until launch (comingSoon), and the site it then sends everyone to. Closed needs a site:
 * with SITE_PUBLIC_URL=none there's no coming-soon page to send anyone to, so that throws, naming both settings.
 */
export function appComingSoon(env: Record<string, string | undefined>): string | null {
  if (!comingSoon(env)) {
    return null;
  }
  const www = siteUrl(env, "www");
  if (!www) {
    throw new Error(`COMING_SOON is true, but ${siteSettings.www} is ${noAddress}: closing the app needs a site`);
  }
  return www;
}

/**
 * robots.txt, for a site at origin. Crawling is allowed in every environment: what keeps staging out of search is the
 * noindex every response carries outside production (responseHeaders), and a crawler that robots.txt turned away
 * would never fetch a page to read it, so a URL linked from elsewhere could still be listed, without its content.
 * Production alone points crawlers at its sitemap; elsewhere there's nothing to index.
 */
export function robotsRules(
  environment: Environment,
  origin: string,
): { rules: { userAgent: string; allow: string }[]; sitemap?: string } {
  return {
    rules: [{ userAgent: "*", allow: "/" }],
    ...(environment === "production" ? { sitemap: `${origin}/sitemap.xml` } : {}),
  };
}

/**
 * Where a vulnerability in the install is reported, security.txt's Contact (RFC 9116): SECURITY_CONTACT, an https URL
 * or a mailto: address, whoever runs the install's own. Unset, the install's security policy (policy), which says how
 * to report one; with neither, null, and no security.txt is served. Throws on a SECURITY_CONTACT that's neither,
 * naming the setting, never its value.
 */
export function securityContact(env: Env, policy: string | null): string | null {
  const environment = loadEnvironment(env);
  const raw = env.SECURITY_CONTACT?.trim();
  if (!raw) {
    return policy;
  }
  const takes =
    "an https URL, such as https://example.com/security, or a mailto: address, such as mailto:security@example.com";
  if (mailto.test(raw)) {
    return raw;
  }
  return addressSetting("SECURITY_CONTACT", raw, environment, true, takes);
}

/** A mailto: link to one address, and nothing after it. */
const mailto = /^mailto:[^@\s/?#]+@[^@\s/?#]+\.[^@\s/?#]+$/i;

/** What the app's sidebars link to beside the docs, each only where the install has one: none of them is required. */
export type Resource = "status" | "support";

/** The setting each resource's address is read from. */
export const resourceSettings = {
  status: "STATUS_PAGE_URL",
  support: "SUPPORT_URL",
} as const satisfies Record<Resource, string>;

/**
 * A resource's address, from its setting (resourceSettings), or null where it's unset: an install that runs no status
 * page, or offers no help desk, shows no link to one. The status page's is a URL, path and all; support's is a URL or
 * a mailto: address. HTTPS outside local and test but for a loopback host. Throws on anything else, naming the setting
 * and what it takes, never its value.
 */
export function resourceUrl(env: Env, resource: Resource): string | null {
  const environment = loadEnvironment(env);
  const name = resourceSettings[resource];
  const raw = env[name]?.trim();
  if (!raw) {
    return null;
  }
  if (resource === "support") {
    if (mailto.test(raw)) {
      return raw;
    }
    const takes =
      "an https URL, such as https://example.com/support, or a mailto: address, such as mailto:support@example.com";
    return addressSetting(name, raw, environment, true, takes);
  }
  return addressSetting(name, raw, environment, true, "an https URL, such as https://example.com/status");
}

/**
 * Where the status page publishes how it stands, for the status row's dot, or null where it's unset: then the dot is
 * unknown, and claims nothing. A JSON summary in any of the shapes the app reads (web/app/lib/resource-links.ts's
 * summaryFormats). An https URL, path and all, outside local and test but for a loopback host. Throws on anything else, naming the setting, never its value.
 */
export function statusSummaryUrl(env: Env): string | null {
  const environment = loadEnvironment(env);
  const raw = env.STATUS_SUMMARY_URL?.trim();
  if (!raw) {
    return null;
  }
  return addressSetting(
    "STATUS_SUMMARY_URL",
    raw,
    environment,
    true,
    "an https URL, such as https://status.example.com/summary.json",
  );
}

/** How far ahead security.txt's Expires is: under a year, as RFC 9116 recommends, counted from each time it's served. */
export const securityTxtLifetimeDays = 360;

/**
 * /.well-known/security.txt (RFC 9116), for a site at origin, as of now: where to report a vulnerability (Contact,
 * securityContact), the policy for doing so (Policy, the install's security policy, left out where it has none), and
 * the file's own address (Canonical), so a copy served anywhere else is known for one. Expires is counted from the
 * start of today (UTC) as it's served, so it never lapses and changes once a day, not with every request. Unsigned.
 */
export function securityTxt(contact: string, policy: string | null, origin: string, now: Date = new Date()): string {
  const today = Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate());
  const expires = new Date(today + securityTxtLifetimeDays * 24 * 60 * 60 * 1000);
  return [
    `Contact: ${contact}`,
    `Expires: ${expires.toISOString().replace(".000Z", "Z")}`,
    ...(policy ? [`Policy: ${policy}`] : []),
    "Preferred-Languages: en",
    `Canonical: ${origin}/.well-known/security.txt`,
    "",
  ].join("\n");
}

/**
 * What an install serves: the public site (www), the signed-in product (app), its API, the API's MCP server and the
 * docs. The API, its MCP server and the app are Harbinger; the site and the docs are optional.
 */
export type Site = "www" | "app" | "api" | "mcp" | "docs";

/** An install's addresses: the site's and the docs' are null where the install has none. */
export type SiteUrls = { www: string | null; app: string; api: string; mcp: string; docs: string | null };

/**
 * The setting each address is read from, named the same in every process that reads it. The API reads the MCP
 * server's as MCP_PUBLIC_URL too, and its own as PUBLIC_URL.
 */
export const siteSettings = {
  www: "SITE_PUBLIC_URL",
  app: "APP_PUBLIC_URL",
  api: "API_PUBLIC_URL",
  mcp: "MCP_PUBLIC_URL",
  docs: "DOCS_PUBLIC_URL",
} as const satisfies Record<Site, string>;

/** What a setting that may name no address says instead: that the install has none. */
export const noAddress = "none";

/** Harbinger Cloud's production addresses: what the docs are written with, and what localizeText rewrites. */
export const productionUrls = {
  www: "https://useharbinger.com",
  app: "https://app.useharbinger.com",
  api: "https://api.useharbinger.com",
  mcp: "https://mcp.useharbinger.com",
  docs: "https://docs.useharbinger.com",
} as const satisfies Record<Site, string>;

/** Each address with APP_ENV=local, where every setting has a default: `make dev`'s ports, and the API's /mcp. */
export const localUrls = {
  www: "http://localhost:3000",
  app: "http://localhost:3002",
  api: "http://localhost:8080",
  mcp: "http://localhost:8080/mcp",
  docs: "http://localhost:3001",
} as const satisfies Record<Site, string>;

const examples: Record<Site, string> = {
  www: "https://example.com",
  app: "https://app.example.com",
  api: "https://api.example.com",
  mcp: "https://mcp.example.com",
  docs: "https://docs.example.com",
};

type Env = Record<string, string | undefined>;

/**
 * One of the install's addresses, from its setting (siteSettings): never from a request's Host header, and never
 * assumed from APP_ENV, so an install links only to its own. Required outside local, where it defaults to localUrls.
 * The site and the docs are optional: their setting may say "none", and has to, so neither is ever left out by a
 * setting someone forgot. Null then.
 *
 * Each is an origin (scheme and host, and a port if it has one), but the MCP server's, which may have a path. HTTPS
 * outside local and test, but for a loopback host (http://localhost:3002), whose traffic never leaves the machine.
 * Throws on anything else, naming the setting and what it takes, never its value.
 */
export function siteUrl(env: Env, site: "app" | "api" | "mcp"): string;
export function siteUrl(env: Env, site: Site): string | null;
export function siteUrl(env: Env, site: Site): string | null {
  const environment = loadEnvironment(env);
  const name = siteSettings[site];
  const optional = site === "www" || site === "docs";
  const takes =
    `${site === "mcp" ? "a URL" : "an origin"}, such as ${examples[site]}` + (optional ? `, or ${noAddress}` : "");
  const raw = env[name] || (environment === "local" ? localUrls[site] : undefined);
  if (!raw) {
    throw new Error(`${name} is not set in ${environment}: it takes ${takes}`);
  }
  if (raw === noAddress) {
    if (!optional) {
      throw new Error(`${name} can't be ${noAddress}: it takes ${takes}`);
    }
    return null;
  }
  return addressSetting(name, raw, environment, site === "mcp", takes);
}

/** Every address of the install, for a process that names all five, as the docs do. */
export function siteUrls(env: Env): SiteUrls {
  return {
    www: siteUrl(env, "www"),
    app: siteUrl(env, "app"),
    api: siteUrl(env, "api"),
    mcp: siteUrl(env, "mcp"),
    docs: siteUrl(env, "docs"),
  };
}

/** The install's policies, which the sign-up form and the sign-in pages link to. */
export type Policy = "terms" | "privacy" | "security";

/** The setting each policy's address is read from. */
export const policySettings = {
  terms: "TERMS_OF_SERVICE_URL",
  privacy: "PRIVACY_POLICY_URL",
  security: "SECURITY_POLICY_URL",
} as const satisfies Record<Policy, string>;

/**
 * A policy's address, from its setting (policySettings), or null where the install has none. They're the operator's
 * own: whoever signs up agrees to the policies of whoever runs the install. Required outside local, where each is the
 * local site's page (/terms, /privacy, /security); "none" leaves it out, said rather than assumed, so a policy is never
 * dropped by a setting someone forgot. A URL, path and all, HTTPS outside local and test but for a loopback host.
 */
export function policyUrl(env: Env, policy: Policy): string | null {
  const environment = loadEnvironment(env);
  const name = policySettings[policy];
  const takes = `a URL, such as https://example.com/${policy}, or ${noAddress}`;
  const raw = env[name] || (environment === "local" ? `${localUrls.www}/${policy}` : undefined);
  if (!raw) {
    throw new Error(`${name} is not set in ${environment}: it takes ${takes}`);
  }
  return raw === noAddress ? null : addressSetting(name, raw, environment, true, takes);
}

/**
 * An address setting's value, checked: an origin, or with path, a URL without a query or fragment, kept without its
 * trailing slash. The error names the setting and what it takes, never its value.
 */
function addressSetting(name: string, raw: string, environment: Environment, path: boolean, takes: string): string {
  let url: URL;
  try {
    url = new URL(raw);
  } catch {
    throw new Error(`${name} is not a URL: it takes ${takes}`);
  }
  const loopback = url.hostname === "localhost" || url.hostname === "127.0.0.1" || url.hostname === "[::1]";
  const http = environment === "local" || environment === "test" || loopback;
  if (url.protocol !== "https:" && !(http && url.protocol === "http:")) {
    throw new Error(`${name} is not https (http is for localhost alone): it takes ${takes}`);
  }
  if (url.search || url.hash || url.username || url.password || (!path && url.pathname !== "/")) {
    throw new Error(`${name} is more than ${path ? "a URL without a query" : "an origin"}: it takes ${takes}`);
  }
  return path ? url.origin + url.pathname.replace(/\/+$/, "") : url.origin;
}

/** The cookie a preference is kept in: harbinger-<name>. */
export function preferenceCookieName(name: string): string {
  return `harbinger-${name}`;
}

/** Whether hostname is a name no cookie's Domain can be set on: localhost, or an IP address. */
function addressHost(hostname: string): boolean {
  return hostname === "localhost" || /^[\d.]+$/.test(hostname) || hostname.includes(":");
}

/** A domain name: two or more labels of letters, digits and inner hyphens, in lower case, the last not all digits. */
const domainName =
  /^(?=.{1,253}$)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?!\d+$)[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;

/**
 * The domain the cookies an install's sites share are set on, from COOKIE_DOMAIN: the preferences (the theme) and the
 * signed-in hint, so a choice made on one site holds on the others, and www and the docs know someone's signed in to
 * the app. Undefined for host-only cookies, each site's own.
 *
 * Set, it's a domain every address of the install is on (the app's, and the site's and the docs' where it has them),
 * such as example.com for app.example.com, or "none" for host-only. Unset, host-only, but outside local it must be set
 * when the install has a site at a name (not localhost or an address): the site and the app share a parent domain
 * then, and which one can't be told safely from their names alone (app.example.co.uk's parent isn't co.uk, a public
 * suffix nobody may set a cookie on), so the install says it. Locally, host-only: a cookie ignores ports, so the apps
 * on localhost:3000, :3001 and :3002 share it anyway. Throws on anything else, naming the setting, never its value.
 */
export function cookieDomain(env: Env): string | undefined {
  const environment = loadEnvironment(env);
  const takes = `a domain every address of the install is on, such as example.com for app.example.com, or ${noAddress}`;
  const raw = env.COOKIE_DOMAIN?.trim();
  const addresses = (["app", "www", "docs"] as const).flatMap((site) => {
    const url = siteUrl(env, site);
    return url ? [{ name: siteSettings[site], host: new URL(url).hostname }] : [];
  });
  if (!raw) {
    const named = !addressHost(addresses[0]!.host);
    if (environment !== "local" && named && siteUrl(env, "www")) {
      throw new Error(`COOKIE_DOMAIN is not set in ${environment}, and the install has a site: it takes ${takes}`);
    }
    return undefined;
  }
  if (raw === noAddress) {
    return undefined;
  }
  const domain = raw.toLowerCase().replace(/^\./, "");
  if (!domainName.test(domain)) {
    throw new Error(`COOKIE_DOMAIN is not a domain name: it takes ${takes}`);
  }
  for (const { name, host } of addresses) {
    if (host !== domain && !host.endsWith(`.${domain}`)) {
      throw new Error(`COOKIE_DOMAIN is not a domain ${name} is on: it takes ${takes}`);
    }
  }
  return domain;
}

/**
 * A preference's cookie, for document.cookie: readable by the page (it's no secret, and the page applies it before
 * paint), kept a year, on domain (cookieDomain, which the server hands the page) or the host alone, over HTTPS where
 * the page is.
 */
export function preferenceCookie(name: string, value: string, domain: string | undefined, secure: boolean): string {
  return [
    `${preferenceCookieName(name)}=${encodeURIComponent(value)}`,
    "Path=/",
    "Max-Age=31536000",
    "SameSite=Lax",
    ...(domain ? [`Domain=${domain}`] : []),
    ...(secure ? ["Secure"] : []),
  ].join("; ");
}

/**
 * The hint that someone is signed in on the app, for the sites to offer them the app rather than signing in: a cookie
 * on the install's shared domain (cookieDomain), as a preference is, so www and the docs can read it. It grants nothing. It's not
 * the session, which is the app's alone (host-only, HttpOnly) and the only thing that proves who someone is; it says
 * nothing of who they are; and nothing trusts it: anyone can set it, and at worst a site shows "Open app" to someone
 * the app then asks to sign in. The app keeps it in step with its session (web/app/proxy.ts).
 */
export const signedInHintName = preferenceCookieName("signed-in");

/** The hint's value: that's all it says. */
export const signedInHintValue = "1";

/**
 * Whether a request carries the hint, from its cookies (Next.js's cookies(), or anything with its get): how each site
 * reads it on its server, to choose its header's links (HeaderActions in @harbinger/ui). Only "1" counts.
 */
export function signedInHinted(cookies: { get(name: string): { value: string } | undefined }): boolean {
  return cookies.get(signedInHintName)?.value === signedInHintValue;
}

/**
 * The hint's attributes for the app at app (its address), kept maxAge seconds (0 ends it): readable by the site's
 * server, on domain (cookieDomain) or with none the app's host alone, over HTTPS where the app is.
 */
export function signedInHintCookie(app: string, maxAge: number, domain: string | undefined) {
  const url = new URL(app);
  return {
    httpOnly: false,
    secure: url.protocol === "https:",
    sameSite: "lax" as const,
    path: "/",
    maxAge,
    ...(domain ? { domain } : {}),
  };
}

/**
 * A link written to one of production's sites, pointed at the same page on this install's (here): content links to
 * production's addresses, and staging's pages lead to staging, never to production. A link to a site the install
 * doesn't have, and any other link, is unchanged.
 */
export function localizeUrl(href: string, here: SiteUrls): string {
  for (const site of ["app", "api", "mcp", "docs", "www"] as const) {
    const origin = productionUrls[site];
    const local = here[site];
    if (
      local &&
      (href === origin ||
        href.startsWith(origin + "/") ||
        href.startsWith(origin + "?") ||
        href.startsWith(origin + "#"))
    ) {
      return local + href.slice(origin.length);
    }
  }
  return href;
}

/**
 * One of production's addresses written in text, as a reader would type it: an origin (https://api.useharbinger.com)
 * or a bare host (useharbinger.com/acme), of www, the app, the API, the MCP server or the docs. Never part of a longer
 * name: an email address (support@useharbinger.com), another subdomain (www., acme.) or another domain
 * (useharbinger.community) is left alone.
 */
export const productionHost = /(?<![\w.@/-])(https:\/\/)?(?:(app|api|mcp|docs)\.)?useharbinger\.com(?![\w-]|\.\w)/g;

const bare = (origin: string) => origin.replace(/^https?:\/\//, "");

/**
 * Text naming production's addresses, naming this install's (here) instead, wherever it is, a sentence or a curl
 * command: on staging, api.useharbinger.dev; locally, http://localhost:8080. A bare host stays bare
 * (localhost:3000/acme). A site the install doesn't have keeps production's address, and production's text is
 * unchanged.
 */
export function localizeText(text: string, here: SiteUrls): string {
  return text.replace(productionHost, (match: string, scheme: string | undefined, sub: string | undefined) => {
    const origin = here[(sub ?? "www") as Site];
    if (!origin) return match;
    return scheme ? origin : bare(origin);
  });
}

/**
 * localizeText's inverse: text naming this install's addresses (here), naming production's instead, as the docs are
 * written, so what someone types where they are (api.useharbinger.dev, localhost:8080) finds what production's names.
 * An origin stays an origin, in its own scheme alone, and a bare host bare; locally, the API's /mcp is the MCP server.
 * Anything else, and production's text, is unchanged.
 */
export function productionText(text: string, here: SiteUrls): string {
  // Longest first, so the MCP server's localhost:8080/mcp is never read as the API's localhost:8080.
  const sites = (Object.keys(here) as Site[])
    .filter((site) => here[site] && here[site] !== productionUrls[site])
    .sort((a, b) => here[b]!.length - here[a]!.length);
  if (sites.length === 0) return text;
  const escape = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const alternatives = sites.map((site) => {
    const origin = here[site]!;
    return `(${escape(origin.slice(0, origin.indexOf("//") + 2))})?(${escape(bare(origin))})`;
  });
  const pattern = new RegExp(`(?<![\\w.@/-])(?:${alternatives.join("|")})(?![\\w-]|\\.\\w)`, "gi");
  return text.replace(pattern, (...groups: (string | undefined)[]) => {
    const found = groups.slice(1, 1 + 2 * sites.length);
    const i = found.findIndex((g, j) => j % 2 === 1 && g !== undefined);
    const site = sites[(i - 1) / 2];
    return found[i - 1] ? productionUrls[site] : bare(productionUrls[site]);
  });
}

/**
 * Where people's own files are kept (avatars, for now): the origin pictures are read from (USER_CONTENT_ORIGIN, the
 * bucket's public address) and the origin the browser uploads a file straight to (USER_CONTENT_UPLOAD_ORIGIN, its
 * S3 endpoint), each an origin alone, for the Content-Security-Policy to allow. www builds no URL from them: a
 * picture's URL is the API's, as it gives it. So moving the files to another domain is a change of these settings.
 *
 * Read at boot, both or neither, as the API reads its bucket: with neither, people's files are off (the API answers
 * 503 for them), and nothing is allowed; with one alone, or one that isn't an http(s) origin, it throws. Outside
 * local and test they must be HTTPS. Locally, unset, both are the RustFS that compose.yml runs.
 */
export function userContentOrigins(
  env: Record<string, string | undefined>,
): { content: string; upload: string } | null {
  const environment = loadEnvironment(env);
  let content = env.USER_CONTENT_ORIGIN;
  let upload = env.USER_CONTENT_UPLOAD_ORIGIN;
  if (!content && !upload) {
    if (environment !== "local") {
      return null;
    }
    content = upload = "http://127.0.0.1:9000";
  }
  if (!content || !upload) {
    throw new Error(
      `${content ? "USER_CONTENT_UPLOAD_ORIGIN" : "USER_CONTENT_ORIGIN"} is not set: set both or neither`,
    );
  }
  const secure = environment !== "local" && environment !== "test";
  return {
    content: originSetting("USER_CONTENT_ORIGIN", content, secure),
    upload: originSetting("USER_CONTENT_UPLOAD_ORIGIN", upload, secure),
  };
}

/** A setting that must be an origin (scheme, host and port, nothing after): returned as one. Its value is never
 * printed, as no setting's is.
 */
export function originSetting(name: string, value: string, secure: boolean): string {
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    throw new Error(`${name} is not a URL: it takes ${originTakes(secure)}`);
  }
  if (url.protocol !== "https:" && (secure || url.protocol !== "http:")) {
    throw new Error(`${name} is not ${secure ? "an https" : "an http(s)"} origin: it takes ${originTakes(secure)}`);
  }
  if ((url.pathname !== "/" && url.pathname !== "") || url.search || url.hash || url.username || url.password) {
    throw new Error(`${name} is more than an origin: it takes ${originTakes(secure)}`);
  }
  return url.origin;
}

/** What an origin setting takes, as its error says. */
function originTakes(secure: boolean): string {
  return `${secure ? "an https" : "an http(s)"} origin (a scheme, a host and a port, nothing after), such as https://example.com`;
}

/**
 * One of the server's own addresses, for a proxy's rewrite or redirect: path (with any query) on the origin the
 * request came in on, request.url as the server took it. A rewrite on that origin is served by Next in the same
 * request. Never request.nextUrl: Next's tidied copy writes a loopback host as localhost, so on a server listening at
 * 127.0.0.1 (HOSTNAME, --hostname) its origin isn't the server's, and Next proxies the rewrite over HTTP to localhost,
 * a second request that can fail on its own (a bare 500). The app's and the docs' next.config set
 * skipProxyUrlNormalize, which keeps request.url as the server took it.
 */
export function ownUrl(path: string, request: { url: string }): URL {
  return new URL(path, request.url);
}

/** The request header the proxy hands a request's nonce to the page in, for the inline scripts the page renders. */
export const nonceHeader = "x-nonce";

/** A fresh nonce for one response: 16 random bytes, base64. Never reused, so it can't be guessed from another page. */
export function createNonce(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  return btoa(String.fromCharCode(...bytes));
}

/**
 * Where Stripe.js comes from and talks to, which the app's payment pages load to take a payment method in Stripe's
 * own fields: its script, the frames its fields and card authentication are drawn in, and its API.
 */
export const stripeOrigins = {
  script: "https://js.stripe.com",
  frame: ["https://js.stripe.com", "https://hooks.stripe.com"],
  connect: "https://api.stripe.com",
} as const;

/**
 * The Content-Security-Policy for one response of a web app, everywhere. A script runs only if this response's nonce
 * is on it ('strict-dynamic' then trusts what that script loads, Next's chunks): an injected script, inline or not,
 * never runs. The page loads styles, fonts and images from its own site only, talks only to its own site (www to its
 * server actions, the docs to their search), posts forms only to itself, can't be framed and can't change its base
 * URL. Where it navigates isn't restricted: the authorization page sends the browser to an app's redirect URI by a
 * navigation of its own, since form-action would block a form's redirect to another origin. Every page is rendered per request, so each gets its own nonce, which Next reads from this header and puts on
 * its own scripts.
 *
 * Style elements need the nonce too; style attributes don't, as the HTML carries them: code blocks color each token
 * with one, and React writes `style` props as attributes. An attribute can only set a property on its own element,
 * never load anything or run script, so it's the one inline allowance.
 *
 * `next dev` alone (dev, and only locally) gets 'unsafe-eval', which React uses to rebuild server errors' stacks in
 * the browser, and inline style elements, which its error overlay and badge insert without the nonce. Outside local
 * and test, the browser is also told to fetch everything over HTTPS, but for a site served over plain HTTP (overHttp:
 * its address is a loopback one, such as an install tried on one machine), where that would break its own links.
 *
 * A map draws its tiles in a worker, MapLibre GL's, which the page loads from the site (worker-src 'self'): with
 * 'strict-dynamic' in script-src, 'self' wouldn't reach a worker otherwise. Its tiles come from the site too (/map).
 *
 * userContent, from userContentOrigins, adds where people's pictures are shown from (img-src) and where the browser
 * uploads a file to (connect-src), and nothing else.
 *
 * payments, for the app alone, lets in Stripe.js (stripeOrigins): a customer's card or bank details are typed into
 * Stripe's own fields, framed from its origin, and go from the browser to Stripe, never to Harbinger (PCI DSS SAQ A).
 */
export function contentSecurityPolicy(
  environment: Environment,
  nonce: string,
  dev = false,
  userContent: { content: string; upload: string } | null = null,
  overHttp = false,
  payments = false,
): string {
  if (!/^[A-Za-z0-9+/_-]+={0,2}$/.test(nonce)) {
    throw new Error("the nonce is not base64");
  }
  const devServer = dev && environment === "local";
  return [
    "default-src 'self'",
    // A browser that knows 'strict-dynamic' ignores a host beside it, and trusts Stripe.js as loaded by a nonced
    // script; an older one goes by the host.
    `script-src 'nonce-${nonce}' 'strict-dynamic'${devServer ? " 'unsafe-eval'" : ""}${payments ? ` ${stripeOrigins.script}` : ""}`,
    // A nonce would make the browser ignore 'unsafe-inline', so the dev server's styles go without one.
    `style-src 'self' ${devServer ? "'unsafe-inline'" : `'nonce-${nonce}'`}`,
    "style-src-attr 'unsafe-inline'",
    `img-src 'self' data: blob:${userContent ? ` ${userContent.content}` : ""}`,
    "font-src 'self'",
    `connect-src 'self'${userContent ? ` ${userContent.upload}` : ""}${payments ? ` ${stripeOrigins.connect}` : ""}`,
    ...(payments ? [`frame-src ${stripeOrigins.frame.join(" ")}`] : []),
    // A map's worker (MapLibre GL's), loaded from the site itself: never a blob's, or another site's.
    "worker-src 'self'",
    "object-src 'none'",
    "base-uri 'none'",
    "form-action 'self'",
    "frame-ancestors 'none'",
    ...(environment === "local" || environment === "test" || overHttp ? [] : ["upgrade-insecure-requests"]),
  ].join("; ");
}

/**
 * The header a request's ID travels in: the proxy issues one for every request, hands it to the page on the request,
 * and returns it on the response, as the API does with its own. Every log line written for the request carries it, so
 * a report quoting it finds them.
 */
export const requestIdHeader = "request-id";

/**
 * A new request ID, a UUIDv7: 48 bits of the time in milliseconds, then random bits, with the version and variant set.
 * Always new: one a caller sends is never trusted, since it would let them write into another request's logs.
 */
export function createRequestId(now: number = Date.now()): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  let time = now;
  for (let i = 5; i >= 0; i--) {
    bytes[i] = time % 256;
    time = Math.floor(time / 256);
  }
  bytes[6] = (bytes[6] & 0x0f) | 0x70;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}
