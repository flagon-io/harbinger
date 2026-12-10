// The browser's analytics without a browser: posthog-js is never imported when they're off or the browser sends Global
// Privacy Control, waits for the page to be idle when they're on, and a page is counted once however often its route
// renders. web/a11y/tests/privacy.spec.ts checks the same in a browser, against PostHog itself.
import assert from "node:assert/strict";
import { test } from "node:test";

import { analyticsConfig } from "./analytics-config.ts";
import { createAnalytics, pageviewTracker } from "./analytics.ts";

const settings = { key: "phc_test", uiHost: "https://us.posthog.com", environment: "staging" as const };

// A stand-in for posthog-js, recording what it's asked.
function fakePostHog() {
  const calls: unknown[][] = [];
  let id = "anonymous";
  const posthog = {
    init: (key: string, config: { bootstrap?: { distinctID?: string } }) => {
      id = config.bootstrap?.distinctID ?? id;
      calls.push(["init", key, config]);
    },
    register: (...args: unknown[]) => calls.push(["register", ...args]),
    capture: (...args: unknown[]) => calls.push(["capture", ...args]),
    captureException: (...args: unknown[]) => calls.push(["captureException", ...args]),
    get_distinct_id: () => id,
    identify: (next: string) => {
      id = next;
      calls.push(["identify", next]);
    },
    reset: () => calls.push(["reset"]),
  };
  return { calls, posthog };
}

test("off, posthog-js is never imported and nothing waits for it", async () => {
  let loads = 0;
  const a = createAnalytics(
    async () => {
      loads++;
      throw new Error("imported");
    },
    (run) => run(),
  );
  a.trackPageview("/");
  a.captureException(new Error("x"));
  a.start(null, {});
  a.start(settings, {}); // too late: off is for good
  a.capture("signed_in");
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal(loads, 0);
});

test("on, it loads only once the page is idle, then sends what was asked before", async () => {
  const { calls, posthog } = fakePostHog();
  let idle: (() => void) | undefined;
  const a = createAnalytics(
    async () => ({ posthog: posthog as never, configure: analyticsConfig }),
    (run) => {
      idle = run;
    },
  );
  a.start(settings, {});
  a.trackPageview("/pricing");
  a.trackPageview("/pricing"); // the same page rendered again
  a.identify("user_01jerx4000e008000000000001");
  assert.equal(calls.length, 0, "nothing before the page is idle");
  idle!();
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.deepEqual(
    calls.map((c) => c[0]),
    ["init", "register", "capture"],
  );
  // Someone signed in before it loaded is who it starts as: no new visitor merged into them on every page load.
  assert.deepEqual((calls[0][2] as { bootstrap: unknown }).bootstrap, {
    distinctID: "user_01jerx4000e008000000000001",
    isIdentifiedID: true,
  });
  assert.deepEqual(calls[1], ["register", { $geoip_disable: true }]);
  a.identify("user_01jerx4000e008000000000001"); // already them: not again
  a.trackPageview("/docs");
  a.identify("user_01jerx4000e008000000000002"); // someone else, signed in since
  assert.deepEqual(
    calls.slice(3).map((c) => [c[0], c[1]]),
    [
      ["capture", "$pageview"],
      ["identify", "user_01jerx4000e008000000000002"],
    ],
  );
});

test("signed out before it loaded, it starts as no one", async () => {
  const { calls, posthog } = fakePostHog();
  const a = createAnalytics(
    async () => ({ posthog: posthog as never, configure: analyticsConfig }),
    (run) => run(),
  );
  a.identify("user_01jerx4000e008000000000001");
  a.reset();
  a.start(settings, {});
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal((calls[0][2] as { bootstrap?: unknown }).bootstrap, undefined);
});

test("Global Privacy Control stops it for good: posthog-js is never imported", async () => {
  let loads = 0;
  const a = createAnalytics(
    async () => {
      loads++;
      throw new Error("imported");
    },
    (run) => run(),
    () => true,
  );
  a.trackPageview("/");
  a.start(settings, {});
  a.identify("user_01jerx4000e008000000000001");
  a.capture("signed_in");
  a.captureException(new Error("x"));
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal(loads, 0);
});

test("the configuration stores nothing on the device and records no one", () => {
  const config = analyticsConfig(settings, { nonce: "bm9uY2U=" });
  assert.equal(config.persistence, "memory", "no cookie, no local or session storage");
  assert.equal(config.api_host, "/ingest");
  assert.equal(config.autocapture, false);
  assert.equal(config.rageclick, false);
  assert.equal(config.capture_dead_clicks, false);
  assert.equal(config.enable_heatmaps, false);
  assert.equal(config.capture_performance, false);
  assert.equal(config.capture_pageview, false, "pages are counted by trackPageview alone, never twice");
  assert.equal(config.person_profiles, "identified_only");
  assert.equal(config.reuseAnonymousId, true, "signing in never merges the page's anonymous visitor into the person");
  assert.equal(config.capture_exceptions, true);
  // Nothing that keeps state in the browser, and nothing the project's settings could turn on.
  assert.equal(config.advanced_disable_flags, true);
  assert.equal(config.disable_session_recording, true);
  assert.equal(config.disable_surveys, true);
  assert.equal(config.disable_product_tours, true);
  assert.equal(config.disable_conversations, true);
  assert.equal(config.disable_web_experiments, true);
  // Were replay ever turned on, it would mask everything.
  assert.deepEqual(config.session_recording, { maskAllInputs: true, maskTextSelector: "*", blockSelector: "img" });
  const script = { nonce: "" } as HTMLScriptElement;
  assert.equal(config.prepare_external_dependency_script!(script)?.nonce, "bm9uY2U=");
  const event = config.before_send as (e: unknown) => { properties: Record<string, unknown> };
  assert.deepEqual(
    event({ event: "$pageview", properties: { $current_url: "https://useharbinger.dev/login?code=1" } }).properties,
    { $current_url: "https://useharbinger.dev/login", environment: "staging" },
  );
});

test("a page is counted once however often its route renders", () => {
  const counts = pageviewTracker();
  const seen = ["/", "/", "/pricing", "/pricing", "/pricing", "/", "/docs"].filter(counts);
  assert.deepEqual(seen, ["/", "/pricing", "/", "/docs"]);
});
