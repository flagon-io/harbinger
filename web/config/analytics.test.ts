import assert from "node:assert/strict";
import { test } from "node:test";

import {
  analyticsSettings,
  browserAnalytics,
  globalPrivacyControl,
  ingestHeaders,
  ingestTarget,
  sanitizeEvent,
  sanitizeUrl,
  trailingSlashRedirect,
} from "./analytics.ts";

const key = "phc_secretlooking0123";

test("POSTHOG_KEY is required outside local and test, and may say off", () => {
  for (const APP_ENV of ["staging", "production"]) {
    assert.throws(() => analyticsSettings({ APP_ENV }), new RegExp(`POSTHOG_KEY is not set in ${APP_ENV}`));
    assert.equal(analyticsSettings({ APP_ENV, POSTHOG_KEY: "off" }), null);
  }
  assert.equal(analyticsSettings({ APP_ENV: "local" }), null);
  assert.equal(analyticsSettings({ APP_ENV: "local", POSTHOG_KEY: "off" }), null);
});

test("test never sends anything, even with a key", () => {
  assert.equal(
    analyticsSettings({ APP_ENV: "test", POSTHOG_KEY: key, POSTHOG_HOST: "https://us.i.posthog.com" }),
    null,
  );
  assert.equal(browserAnalytics({ APP_ENV: "test", POSTHOG_KEY: key }, new Headers()), null);
});

test("a key needs a host, except locally, and the host's assets and app hosts follow it", () => {
  assert.throws(
    () => analyticsSettings({ APP_ENV: "staging", POSTHOG_KEY: key }),
    /POSTHOG_HOST is not set in staging/,
  );
  assert.deepEqual(analyticsSettings({ APP_ENV: "local", POSTHOG_KEY: key }), {
    key,
    host: "https://us.i.posthog.com",
    assetsHost: "https://us-assets.i.posthog.com",
    uiHost: "https://us.posthog.com",
  });
  assert.deepEqual(
    analyticsSettings({ APP_ENV: "production", POSTHOG_KEY: key, POSTHOG_HOST: "https://eu.i.posthog.com/" }),
    {
      key,
      host: "https://eu.i.posthog.com",
      assetsHost: "https://eu-assets.i.posthog.com",
      uiHost: "https://eu.posthog.com",
    },
  );
  // A self-hosted PostHog serves its scripts and its app itself.
  const own = analyticsSettings({
    APP_ENV: "production",
    POSTHOG_KEY: key,
    POSTHOG_HOST: "https://posthog.example.com",
  });
  assert.equal(own?.assetsHost, "https://posthog.example.com");
  assert.equal(own?.uiHost, "https://posthog.example.com");
});

test("a wrong setting is named, and its value never printed", () => {
  const bad = [
    { APP_ENV: "production", POSTHOG_KEY: "not a key!", POSTHOG_HOST: "https://us.i.posthog.com" },
    { APP_ENV: "production", POSTHOG_KEY: key, POSTHOG_HOST: "http://us.i.posthog.com" },
    { APP_ENV: "production", POSTHOG_KEY: key, POSTHOG_HOST: "https://us.i.posthog.com/path" },
  ];
  for (const env of bad) {
    assert.throws(
      () => analyticsSettings(env),
      (err: Error) => /POSTHOG_(KEY|HOST)/.test(err.message) && !err.message.includes(env.POSTHOG_KEY),
    );
  }
});

test("the browser is given the key, the app's host and the environment, never where events go", () => {
  assert.deepEqual(
    browserAnalytics({ APP_ENV: "staging", POSTHOG_KEY: key, POSTHOG_HOST: "https://us.i.posthog.com" }, new Headers()),
    {
      key,
      uiHost: "https://us.posthog.com",
      environment: "staging",
    },
  );
  assert.equal(browserAnalytics({ APP_ENV: "staging", POSTHOG_KEY: "off" }, new Headers()), null);
});

test("Global Privacy Control turns analytics off for the request that carries it", () => {
  const env = { APP_ENV: "production", POSTHOG_KEY: key, POSTHOG_HOST: "https://eu.i.posthog.com" };
  assert.equal(globalPrivacyControl(new Headers({ "Sec-GPC": "1" })), true);
  assert.equal(globalPrivacyControl(new Headers({ "Sec-GPC": " 1 " })), true);
  assert.equal(globalPrivacyControl(new Headers({ "Sec-GPC": "0" })), false);
  assert.equal(globalPrivacyControl(new Headers()), false);
  assert.equal(browserAnalytics(env, new Headers({ "Sec-GPC": "1" })), null, "the page never starts PostHog");
  assert.notEqual(browserAnalytics(env, new Headers()), null);
});

test("ingest is rewritten to PostHog, its scripts to the assets host, and nothing else is", () => {
  const settings = analyticsSettings({ APP_ENV: "local", POSTHOG_KEY: key })!;
  assert.equal(ingestTarget("/ingest/e/", "?ip=0&ver=1", settings)?.href, "https://us.i.posthog.com/e/?ip=0&ver=1");
  assert.equal(ingestTarget("/ingest/flags/", "", settings)?.href, "https://us.i.posthog.com/flags/");
  assert.equal(
    ingestTarget("/ingest/static/recorder.js", "?v=1", settings)?.href,
    "https://us-assets.i.posthog.com/static/recorder.js?v=1",
  );
  assert.equal(
    ingestTarget("/ingest/array/phc_x/config.js", "", settings)?.href,
    "https://us-assets.i.posthog.com/array/phc_x/config.js",
  );
  assert.equal(ingestTarget("/ingest", "", settings)?.href, "https://us.i.posthog.com/");
  for (const path of ["/", "/ingestion", "/pricing", "/x/ingest/e/"]) {
    assert.equal(ingestTarget(path, "", settings), null, path);
  }
});

test("what's sent on to PostHog carries no cookie, credential, address or origin secret", () => {
  const incoming = new Headers({
    cookie: "__Host-session=hbs_secret",
    authorization: "Bearer hbs_secret",
    "x-forwarded-for": "203.0.113.7",
    "x-real-ip": "203.0.113.7",
    "cf-connecting-ip": "203.0.113.7",
    "x-origin-secret": "the-proxy's-secret",
    "content-type": "application/json",
    "content-encoding": "gzip",
    "user-agent": "Mozilla/5.0",
    host: "useharbinger.com",
  });
  const headers = ingestHeaders(incoming, new URL("https://us.i.posthog.com/e/"));
  assert.deepEqual(Object.fromEntries(headers), {
    "content-encoding": "gzip",
    "content-type": "application/json",
    host: "us.i.posthog.com",
  });
});

test("a trailing slash redirects everywhere but under ingest", () => {
  assert.equal(trailingSlashRedirect("/pricing/"), "/pricing");
  assert.equal(trailingSlashRedirect("/a/b//"), "/a/b");
  assert.equal(trailingSlashRedirect("/"), null);
  assert.equal(trailingSlashRedirect("/pricing"), null);
  assert.equal(trailingSlashRedirect("/ingest/e/"), null);
});

test("a captured URL keeps only where the visit came from", () => {
  assert.equal(
    sanitizeUrl("https://useharbinger.com/login?code=123456&email=a%40b.c&return_to=%2Fx&utm_source=news#token"),
    "https://useharbinger.com/login?utm_source=news",
  );
  assert.equal(
    sanitizeUrl("https://useharbinger.com/?utm_source=news&token=abc&utm_campaign=launch"),
    "https://useharbinger.com/?utm_source=news&utm_campaign=launch",
  );
  assert.equal(sanitizeUrl("https://user:pass@example.com/a?b=c"), "https://example.com/a");
  assert.equal(sanitizeUrl("not a url"), undefined);
  assert.equal(sanitizeUrl(42), undefined);
});

test("every URL an event carries is sanitized, and it's tagged with its environment", () => {
  const event = sanitizeEvent(
    {
      event: "$pageview",
      properties: {
        $current_url: "https://useharbinger.dev/oauth/authorize?state=s&code_challenge=c",
        $referrer: "https://search.example/?q=my+email",
        $pathname: "/oauth/authorize?state=s",
        $search_engine_query: "my email",
        $prev_pageview_url: "garbage",
      },
      $set_once: { $initial_current_url: "https://useharbinger.dev/login?code=1" },
    },
    "staging",
  );
  assert.deepEqual(event.properties, {
    $current_url: "https://useharbinger.dev/oauth/authorize",
    $referrer: "https://search.example/",
    $pathname: "/oauth/authorize",
    environment: "staging",
  });
  assert.deepEqual(event.$set_once, { $initial_current_url: "https://useharbinger.dev/login" });
});
