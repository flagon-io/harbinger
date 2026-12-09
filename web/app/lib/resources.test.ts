import assert from "node:assert/strict";
import { test } from "node:test";

import { installStatus, resourceLinks, summaryLevel } from "./resource-links.ts";
import { resourceRows, statusLevels } from "./resources.ts";

const production = {
  APP_ENV: "production",
  DOCS_PUBLIC_URL: "https://docs.example.com",
};

test("an install with no status page and no help shows the docs alone, and with no docs, nothing", () => {
  const links = resourceLinks(production);
  assert.deepEqual(links, { docs: "https://docs.example.com", status: null, support: null });
  assert.deepEqual(
    resourceRows(links).map((r) => r.id),
    ["docs"],
  );
  assert.deepEqual(resourceRows(resourceLinks({ ...production, DOCS_PUBLIC_URL: "none" })), []);
});

test("each resource the install sets is a row, in order: the docs, the status page, help", () => {
  const links = resourceLinks({
    ...production,
    STATUS_PAGE_URL: "https://status.example.com",
    SUPPORT_URL: "https://example.com/help",
  });
  assert.deepEqual(
    resourceRows(links).map((r) => [r.id, r.href]),
    [
      ["docs", "https://docs.example.com"],
      ["status", "https://status.example.com"],
      ["support", "https://example.com/help"],
    ],
  );
});

test("a resource set wrong stops the app, naming the setting", () => {
  assert.throws(
    () => resourceLinks({ ...production, STATUS_PAGE_URL: "status.example.com" }),
    /^Error: STATUS_PAGE_URL/,
  );
  assert.throws(() => resourceLinks({ ...production, SUPPORT_URL: "help@example.com" }), /^Error: SUPPORT_URL/);
});

test("every row says where it leaves for; help by email says so", () => {
  const rows = resourceRows({
    docs: "https://docs.example.com",
    status: "https://status.example.com",
    support: "mailto:help@example.com",
  });
  assert.deepEqual(
    rows.map((r) => r.description),
    ["Docs, on the docs site", "Status, on the status page", "Help, by email"],
  );
  const site = resourceRows({ docs: null, status: null, support: "https://example.com/help" });
  assert.equal(site[0]?.description, "Help, on the support site");
});

test("the status row claims nothing while the status is unknown, and says a known one", async () => {
  const links = { docs: null, status: "https://status.example.com", support: null };
  assert.equal(await installStatus({ APP_ENV: "test" }), "unknown");
  for (const level of statusLevels) {
    const [row] = resourceRows(links, level);
    assert.equal(row?.label, "Status");
    if (level === "unknown") {
      assert.equal(row?.description, "Status, on the status page");
    } else {
      assert.match(row?.description ?? "", /^Status: .+, on the status page$/);
    }
  }
});

test("a status page's summary is one level: all up operational, any down an outage, else any degraded degraded", () => {
  const checks = (...states: string[]) => states.map((status, i) => ({ name: `check ${i}`, status }));
  assert.equal(summaryLevel(checks("up", "up")), "operational");
  assert.equal(summaryLevel(checks("up", "degraded")), "degraded");
  assert.equal(summaryLevel(checks("degraded", "down", "up")), "outage");
  for (const nonsense of [[], {}, null, "up", [{}], [{ status: "fine" }], checks("up", "sideways")]) {
    assert.equal(summaryLevel(nonsense), "unknown", JSON.stringify(nonsense));
  }
});

test("the install's status is read from its summary on the server, kept a minute, and unknown when it can't be", async () => {
  const env = { APP_ENV: "test", STATUS_SUMMARY_URL: "https://status.example.com/summary.json" };
  let asked = 0;
  let answer: () => Promise<Response> = async () => Response.json([{ status: "up" }, { status: "down" }]);
  const fetcher = (async (url: string | URL | Request, init?: RequestInit) => {
    asked++;
    assert.equal(String(url), env.STATUS_SUMMARY_URL);
    assert.ok(init?.signal, "a read that hangs is given up on");
    return answer();
  }) as typeof fetch;

  assert.equal(await installStatus(env, fetcher, 0), "outage");
  answer = async () => Response.json([{ status: "up" }]);
  assert.equal(await installStatus(env, fetcher, 59_999), "outage", "kept for a minute");
  assert.equal(asked, 1);
  assert.equal(await installStatus(env, fetcher, 60_000), "operational", "asked again after it");
  assert.equal(asked, 2);

  answer = async () => new Response("no", { status: 503 });
  assert.equal(await installStatus(env, fetcher, 120_000), "unknown", "an error page");
  answer = async () => new Response("not json");
  assert.equal(await installStatus(env, fetcher, 180_000), "unknown", "a body that isn't JSON");
  answer = async () => {
    throw new Error("unreachable");
  };
  assert.equal(await installStatus(env, fetcher, 240_000), "unknown", "no answer");

  const unset = (async () => {
    throw new Error("nothing is asked without a summary");
  }) as typeof fetch;
  assert.equal(await installStatus({ APP_ENV: "test" }, unset), "unknown");
});
