// The browser's analytics without a browser: posthog-js is never imported when they're off, waits for the page to be
// idle when they're on, and a page is counted once however often its route renders.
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
  a.start(null, { maskAllText: false });
  a.start(settings, { maskAllText: false }); // too late: off is for good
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
  a.start(settings, { maskAllText: false });
  a.trackPageview("/pricing");
  a.trackPageview("/pricing"); // the same page rendered again
  a.identify("0193b1d2-0000-7000-8000-000000000001");
  assert.equal(calls.length, 0, "nothing before the page is idle");
  idle!();
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.deepEqual(
    calls.map((c) => c[0]),
    ["init", "register", "capture"],
  );
  // Someone signed in before it loaded is who it starts as: no new visitor merged into them on every page load.
  assert.deepEqual((calls[0][2] as { bootstrap: unknown }).bootstrap, {
    distinctID: "0193b1d2-0000-7000-8000-000000000001",
    isIdentifiedID: true,
  });
  assert.deepEqual(calls[1], ["register", { $geoip_disable: true }]);
  a.identify("0193b1d2-0000-7000-8000-000000000001"); // already them: not again
  a.trackPageview("/docs");
  a.identify("0193b1d2-0000-7000-8000-000000000002"); // someone else, signed in since
  assert.deepEqual(
    calls.slice(3).map((c) => [c[0], c[1]]),
    [
      ["capture", "$pageview"],
      ["identify", "0193b1d2-0000-7000-8000-000000000002"],
    ],
  );
});

test("signed out before it loaded, it starts as no one", async () => {
  const { calls, posthog } = fakePostHog();
  const a = createAnalytics(
    async () => ({ posthog: posthog as never, configure: analyticsConfig }),
    (run) => run(),
  );
  a.identify("0193b1d2-0000-7000-8000-000000000001");
  a.reset();
  a.start(settings, { maskAllText: false });
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal((calls[0][2] as { bootstrap?: unknown }).bootstrap, undefined);
});

test("the configuration keeps nothing in the browser and masks what's private", () => {
  const config = analyticsConfig(settings, { maskAllText: false, nonce: "bm9uY2U=" });
  assert.equal(config.persistence, "memory");
  assert.equal(config.api_host, "/ingest");
  assert.equal(config.autocapture, false);
  assert.equal(config.capture_pageview, false, "pages are counted by trackPageview alone, never twice");
  assert.equal(config.person_profiles, "identified_only");
  assert.equal(config.reuseAnonymousId, true, "signing in never merges the page's anonymous visitor into the person");
  assert.equal(config.capture_exceptions, true);
  assert.deepEqual(config.session_recording, {
    maskAllInputs: true,
    maskTextSelector: "[data-private]",
    blockSelector: "[data-private] img",
  });
  assert.deepEqual(analyticsConfig(settings, { maskAllText: true }).session_recording, {
    maskAllInputs: true,
    maskTextSelector: "*",
    blockSelector: "img",
  });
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
