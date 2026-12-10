// Product analytics, error tracking and session replay, sent to PostHog: where the settings come from, how the
// browser's events reach it through our own origin, and what is taken out of them first. Plain functions, so the apps'
// proxies, their servers and the browser share them, and node --test runs them as they are
// (docs/engineering/observability.md).

import { type Environment, loadEnvironment, originSetting } from "./index.ts";

/** The path on each app's own origin the browser sends its events to, which the proxy passes on to PostHog. */
export const ingestPath = "/ingest";

/** Where an app sends its events, from POSTHOG_KEY and POSTHOG_HOST. */
export type AnalyticsSettings = {
  /** The project's key: public and write-only, safe in a page, but still never printed. */
  key: string;
  /** Where events go (https://us.i.posthog.com). */
  host: string;
  /** Where PostHog's own scripts are served from: its assets host on its cloud, the host itself elsewhere. */
  assetsHost: string;
  /** PostHog's app, which links in its toolbar point to. */
  uiHost: string;
};

/** PostHog's US cloud: the local default, and what the deployed environments set. */
export const defaultHost = "https://us.i.posthog.com";

/**
 * Reads POSTHOG_KEY and POSTHOG_HOST. Outside local and test, POSTHOG_KEY is required: a project's key, or "off" to
 * send nothing, so analytics are never off because someone forgot to set it, and a self-hoster turns them off by
 * saying so. POSTHOG_HOST is required with a key, except locally, where it's PostHog's US cloud. Locally, unset is
 * off; in test, it's always off, so no test sends anything anywhere. Null when off. Throws on anything else, naming
 * the setting, never its value.
 */
export function analyticsSettings(env: Record<string, string | undefined>): AnalyticsSettings | null {
  const environment = loadEnvironment(env);
  const key = env.POSTHOG_KEY;
  if (environment === "test" || key === "off") {
    return null;
  }
  if (!key) {
    if (environment === "local") {
      return null;
    }
    throw new Error(`POSTHOG_KEY is not set in ${environment}: a project's key, or "off"`);
  }
  if (!/^[A-Za-z0-9_-]+$/.test(key)) {
    throw new Error("POSTHOG_KEY is not a project's key");
  }
  const raw = env.POSTHOG_HOST || (environment === "local" ? defaultHost : undefined);
  if (!raw) {
    throw new Error(`POSTHOG_HOST is not set in ${environment}: where events go, such as ${defaultHost}`);
  }
  const host = originSetting("POSTHOG_HOST", raw, environment !== "local");
  const cloud = /^https:\/\/(us|eu)\.i\.posthog\.com$/.exec(host);
  return {
    key,
    host,
    assetsHost: cloud ? `https://${cloud[1]}-assets.i.posthog.com` : host,
    uiHost: cloud ? `https://${cloud[1]}.posthog.com` : host,
  };
}

/** What the browser is handed to start with: the key and where links go, never the host (it sends to ingestPath). */
export type BrowserAnalytics = { key: string; uiHost: string; environment: Environment };

/** A request's headers, as Next's headers() and a Request both give them. */
type RequestHeaders = { get(name: string): string | null };

/**
 * Whether a request carries Global Privacy Control (Sec-GPC: 1), the visitor's browser saying they opt out: then
 * nothing of theirs is measured, not by the page, not by the server, and not through ingestPath.
 */
export function globalPrivacyControl(headers: RequestHeaders): boolean {
  return headers.get("sec-gpc")?.trim() === "1";
}

/**
 * The browser's settings for one request, or null when analytics are off, or when the request carries Global Privacy
 * Control: then PostHog never starts on the page at all.
 */
export function browserAnalytics(
  env: Record<string, string | undefined>,
  request: RequestHeaders,
): BrowserAnalytics | null {
  const settings = analyticsSettings(env);
  if (!settings || globalPrivacyControl(request)) {
    return null;
  }
  return { key: settings.key, uiHost: settings.uiHost, environment: loadEnvironment(env) };
}

/**
 * Where a request to ingestPath goes: the rest of its path and its query on PostHog's host, or its assets host for
 * PostHog's scripts (/static/, /array/). Null for any other path.
 */
export function ingestTarget(pathname: string, search: string, settings: AnalyticsSettings): URL | null {
  if (pathname !== ingestPath && !pathname.startsWith(ingestPath + "/")) {
    return null;
  }
  const rest = pathname.slice(ingestPath.length) || "/";
  const origin = /^\/(static|array)\//.test(rest) ? settings.assetsHost : settings.host;
  return new URL(rest + search, origin);
}

// The only headers passed on to PostHog. Nothing else leaves: not the session's cookie, not an authorization, and not
// the visitor's address, in whatever header a proxy named it (origin.ts), so PostHog never learns where anyone is, and
// not the origin secret the proxy in front adds.
const ingestHeaderNames = ["accept", "accept-encoding", "content-encoding", "content-length", "content-type"];

/** The headers a request to ingestPath is sent on with: the few that describe its body, and the target's host. */
export function ingestHeaders(incoming: Headers, target: URL): Headers {
  const headers = new Headers();
  for (const name of ingestHeaderNames) {
    const value = incoming.get(name);
    if (value !== null) headers.set(name, value);
  }
  headers.set("host", target.host);
  return headers;
}

/**
 * Whether a path ending in a slash is redirected to the path without it, as Next.js does by default. The apps turn
 * Next's own redirect off (skipTrailingSlashRedirect), since PostHog's endpoints end in one (/e/, /flags/), and a
 * redirect would send every event the long way, to a path PostHog doesn't name; their proxies redirect every other path
 * instead. Returns the path to go to, or null.
 */
export function trailingSlashRedirect(pathname: string): string | null {
  if (pathname === "/" || !pathname.endsWith("/") || pathname.startsWith(ingestPath + "/")) {
    return null;
  }
  return pathname.replace(/\/+$/, "") || "/";
}

// The query parameters a captured URL keeps: where a visit came from. Every other is dropped, since a query can carry
// a code, a token, an address or a return path.
const keptParams = ["utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content"];

/** A URL as it's captured: its query cut down to keptParams, and no fragment. Anything that isn't a URL is dropped. */
export function sanitizeUrl(value: unknown): string | undefined {
  if (typeof value !== "string" || value === "") {
    return undefined;
  }
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    return undefined;
  }
  const kept = new URLSearchParams();
  for (const name of keptParams) {
    const v = url.searchParams.get(name);
    if (v !== null) kept.set(name, v);
  }
  url.search = kept.size > 0 ? kept.toString() : "";
  url.hash = "";
  url.username = url.password = "";
  return url.toString();
}

// The properties holding a URL, on an event and on the person it sets.
const urlProperties = ["$current_url", "$referrer", "$initial_current_url", "$initial_referrer", "$prev_pageview_url"];

type Properties = Record<string, unknown>;
type CapturedEvent = { event: string; properties?: Properties; $set?: Properties; $set_once?: Properties };

/**
 * What every browser event goes through before it's sent (PostHog's before_send): each URL it carries cut down by
 * sanitizeUrl, its search terms dropped, and its environment added, so one project holds staging's and production's
 * apart. Changes the event in place and returns it.
 */
export function sanitizeEvent<E extends CapturedEvent>(event: E, environment: Environment): E {
  for (const props of [event.properties, event.$set, event.$set_once]) {
    if (!props) continue;
    for (const name of urlProperties) {
      if (name in props) {
        const clean = sanitizeUrl(props[name]);
        if (clean === undefined) delete props[name];
        else props[name] = clean;
      }
    }
    delete props.$search_engine_query;
  }
  if (event.properties) {
    if (typeof event.properties.$pathname === "string") {
      event.properties.$pathname = event.properties.$pathname.split(/[?#]/)[0];
    }
    event.properties.environment = environment;
  }
  return event;
}
