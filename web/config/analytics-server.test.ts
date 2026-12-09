import assert from "node:assert/strict";
import { test } from "node:test";

import { createServerAnalytics } from "./analytics-server.ts";

const on = { APP_ENV: "staging", POSTHOG_KEY: "phc_test", POSTHOG_HOST: "https://us.i.posthog.com" };

function fake() {
  const sent: unknown[][] = [];
  const loads: string[][] = [];
  const load = async (key: string, host: string) => {
    loads.push([key, host]);
    return {
      captureImmediate: async (message: unknown) => void sent.push(["capture", message]),
      captureExceptionImmediate: async (error: unknown, options: unknown) =>
        void sent.push(["exception", error, options]),
    };
  };
  return { sent, loads, load };
}

test("off, posthog-node is never loaded and nothing is sent", async () => {
  for (const env of [{ APP_ENV: "local" }, { APP_ENV: "production", POSTHOG_KEY: "off" }, { ...on, APP_ENV: "test" }]) {
    const { sent, loads, load } = fake();
    const analytics = createServerAnalytics(env, load);
    await analytics.capture("signed_in", "u1");
    await analytics.captureException(new Error("boom"), { request_id: "r1" });
    assert.deepEqual([loads, sent], [[], []]);
  }
});

test("on, it's loaded once, and every event says its environment", async () => {
  const { sent, loads, load } = fake();
  const analytics = createServerAnalytics(on, load);
  await analytics.capture("workspace_created", "u1", { workspace_id: "w1" });
  const err = new Error("boom");
  await analytics.captureException(err, { request_id: "r1", route: "/[workspace]" });
  assert.deepEqual(loads, [["phc_test", "https://us.i.posthog.com"]]);
  assert.deepEqual(sent, [
    [
      "capture",
      { event: "workspace_created", distinctId: "u1", properties: { workspace_id: "w1", environment: "staging" } },
    ],
    ["exception", err, { properties: { request_id: "r1", route: "/[workspace]", environment: "staging" } }],
  ]);
});

test("a failure to send never fails the request", async () => {
  const analytics = createServerAnalytics(on, async () => ({
    captureImmediate: async () => {
      throw new Error("offline");
    },
    captureExceptionImmediate: async () => {
      throw new Error("offline");
    },
  }));
  await analytics.capture("signed_in", "u1");
  await analytics.captureException(new Error("boom"));
});
