// The browser's side of PostHog: product and web analytics, and exceptions (docs/engineering/observability.md).
// posthog-js is never in a page's first load: it's imported once the page is idle, after hydration, and what's asked of
// it before then waits in a short queue. When analytics are off, or the browser sends Global Privacy Control, it's
// never imported at all, and the queue is dropped.
import type { PostHog } from "posthog-js";

// Types alone from @harbinger/config/analytics: what runs from it (sanitizing URLs) comes with the configuration.
import type { BrowserAnalytics } from "@harbinger/config/analytics";

import type { AnalyticsOptions, analyticsConfig } from "@harbinger/ui/lib/analytics-config";

export type { AnalyticsOptions };

type Call = (posthog: PostHog) => void;

/** What's imported once the page is idle: posthog-js, and the configuration it's given. */
type Loaded = { posthog: PostHog; configure: typeof analyticsConfig };

async function loadPostHog(): Promise<Loaded> {
  const [{ default: posthog }, { analyticsConfig: configure }] = await Promise.all([
    import("posthog-js"),
    import("@harbinger/ui/lib/analytics-config"),
  ]);
  return { posthog, configure };
}

/**
 * Says whether a page should be counted as viewed: once per path, however many times the route renders or its query
 * changes, so a page is never counted twice.
 */
export function pageviewTracker(): (pathname: string) => boolean {
  let last: string | null = null;
  return (pathname) => {
    if (pathname === last) return false;
    last = pathname;
    return true;
  };
}

/** The most calls kept while PostHog loads: enough for a page's first moments, never a leak. */
const queueLimit = 50;

/**
 * Whether the browser sends Global Privacy Control (navigator.globalPrivacyControl): the visitor opts out, and nothing
 * of theirs is measured. The server checks the request's Sec-GPC header first (browserAnalytics); this stops a page the
 * server served with analytics on, for a browser that says so only to scripts.
 */
export function globalPrivacyControl(): boolean {
  return (
    typeof navigator !== "undefined" &&
    (navigator as Navigator & { globalPrivacyControl?: unknown }).globalPrivacyControl === true
  );
}

/**
 * One page's analytics: start once, with the settings the server gave or null when they're off; the rest whenever.
 * load is how posthog-js and its configuration are imported, idle when, and optedOut whether the browser sends Global
 * Privacy Control: the tests give their own.
 */
export function createAnalytics(
  load: () => Promise<Loaded> = loadPostHog,
  idle: (run: () => void) => void = whenIdle,
  optedOut: () => boolean = globalPrivacyControl,
) {
  let state: "waiting" | "loading" | "on" | "off" = "waiting";
  let client: PostHog | null = null;
  let queue: Call[] = [];
  // Who's signed in, when the page says so before PostHog loads. PostHog starts as them, rather than as someone new
  // it then merges into them: with nothing kept between page loads, merging on every load would pile up IDs.
  let signedIn: string | null = null;
  const counts = pageviewTracker();

  const call = (fn: Call) => {
    if (client) fn(client);
    else if (state !== "off" && queue.length < queueLimit) queue.push(fn);
  };

  return {
    /**
     * Starts PostHog once the page is idle, or, with null or Global Privacy Control, stops everything for good:
     * posthog-js is never imported.
     */
    start(settings: BrowserAnalytics | null, options: AnalyticsOptions) {
      if (state !== "waiting") return;
      if (!settings || optedOut()) {
        state = "off";
        queue = [];
        return;
      }
      state = "loading";
      idle(() => {
        load().then(
          ({ posthog, configure }) => {
            const config = configure(settings, options);
            if (signedIn) config.bootstrap = { distinctID: signedIn, isIdentifiedID: true };
            posthog.init(settings.key, config);
            posthog.register({ $geoip_disable: true });
            client = posthog;
            state = "on";
            for (const fn of queue) fn(posthog);
            queue = [];
          },
          () => {
            state = "off"; // blocked or offline: the page works the same without it
            queue = [];
          },
        );
      });
    },
    /** Counts a page as viewed, once per path, with the address it had when it was viewed. */
    trackPageview(pathname: string) {
      if (state === "off" || !counts(pathname)) return;
      const url = typeof window === "undefined" ? undefined : window.location.href;
      call((posthog) => posthog.capture("$pageview", url ? { $current_url: url } : {}));
    },
    /** One of the events we name, with its properties: IDs and choices, never anyone's personal data. */
    capture(event: string, properties: Record<string, string | number | boolean> = {}) {
      call((posthog) => posthog.capture(event, properties));
    },
    /** An error an error boundary caught, which no listener of PostHog's sees. */
    captureException(error: unknown) {
      call((posthog) => posthog.captureException(error));
    },
    /** The signed-in person, by their user ID: never their name or address. */
    identify(userId: string) {
      if (!client) {
        signedIn = userId;
        return;
      }
      if (client.get_distinct_id() !== userId) client.identify(userId);
    },
    /** Forgets who was signed in, as they sign out. */
    reset() {
      if (client) client.reset();
      else signedIn = null;
    },
  };
}

function whenIdle(run: () => void) {
  if (typeof window === "undefined") return;
  if ("requestIdleCallback" in window) window.requestIdleCallback(run, { timeout: 4000 });
  else setTimeout(run, 1500);
}

/** The page's analytics. */
export const analytics = createAnalytics();
