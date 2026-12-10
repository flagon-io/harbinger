import assert from "node:assert/strict";
import { test } from "node:test";

import { installStatus, resourceLinks, summaryFormats, summaryLevel } from "./resource-links.ts";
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

const format = (shape: string) => {
  const found = summaryFormats.find((f) => f.shape === shape);
  assert.ok(found, `no format for ${shape}`);
  return found.level;
};

test("a list of checks: all up operational, any down an outage, else any degraded degraded", () => {
  const level = format("a list of checks");
  const checks = (...states: string[]) => states.map((status, i) => ({ name: `check ${i}`, status, uptime: "100%" }));
  assert.equal(level(checks("up", "up")), "operational");
  assert.equal(level(checks("up", "degraded")), "degraded");
  assert.equal(level(checks("degraded", "down", "up")), "outage");
  assert.equal(level(checks("UP", " Up ")), "operational", "in any case");
  // Its shape, saying something it doesn't: unknown, never another shape's reading.
  assert.equal(level(checks("up", "sideways")), "unknown");
  assert.equal(level([{ status: "fine" }]), "unknown");
  // Not its shape at all.
  for (const other of [[], [{}], [{ status: 1 }], [{ status: "up" }, "up"], ["up"], { status: "up" }, "up", null]) {
    assert.equal(level(other), null, JSON.stringify(other));
  }
});

test("a page status with an indicator: none operational, minor degraded, major and critical an outage", () => {
  const level = format("a page status with an indicator");
  const page = { id: "p", name: "Example", url: "https://status.example.com", updated_at: "2026-12-09T00:00:00Z" };
  const body = (indicator: unknown) => ({ page, status: { indicator, description: "All Systems Operational" } });
  assert.equal(level(body("none")), "operational");
  assert.equal(level(body("minor")), "degraded");
  assert.equal(level(body("major")), "outage");
  assert.equal(level(body("critical")), "outage");
  assert.equal(level({ status: { indicator: "None" } }), "operational", "without a page, and in any case");
  assert.equal(level(body("maintenance")), "unknown");
  assert.equal(level(body("constructor")), "unknown", "only its own words");
  for (const other of [body(1), body(null), { status: {} }, { status: "none" }, { indicator: "none" }, [], null]) {
    assert.equal(level(other), null, JSON.stringify(other));
  }
});

test("a page with an overall state: UP operational, HASISSUES and UNDERMAINTENANCE degraded, in any case", () => {
  const level = format("a page with an overall state");
  const body = (status: unknown) => ({ page: { name: "Example", url: "https://status.example.com", status } });
  assert.equal(level(body("UP")), "operational");
  assert.equal(level(body("HASISSUES")), "degraded");
  assert.equal(level(body("UNDERMAINTENANCE")), "degraded");
  assert.equal(level(body("up")), "operational");
  assert.equal(level(body("HasIssues")), "degraded");
  assert.equal(level(body("DOWN")), "unknown");
  for (const other of [body(true), body(undefined), { page: "UP" }, { page: [] }, { status: "UP" }, [], null]) {
    assert.equal(level(other), null, JSON.stringify(other));
  }
});

test("a single overall status: up or operational, degraded, down or outage, in any case", () => {
  const level = format("a single overall status");
  assert.equal(level({ status: "up" }), "operational");
  assert.equal(level({ status: "Operational" }), "operational");
  assert.equal(level({ status: "DEGRADED" }), "degraded");
  assert.equal(level({ status: "down" }), "outage");
  assert.equal(level({ status: "outage" }), "outage");
  assert.equal(level({ status: "fine" }), "unknown");
  assert.equal(level({ status: "toString" }), "unknown", "only its own words");
  for (const other of [{ status: 1 }, { status: { indicator: "none" } }, { state: "up" }, "up", ["up"], null]) {
    assert.equal(level(other), null, JSON.stringify(other));
  }
});

test("a summary is read by the first shape that recognizes it, and is unknown when none does", () => {
  assert.deepEqual(
    summaryFormats.map((f) => f.shape),
    ["a list of checks", "a page status with an indicator", "a page with an overall state", "a single overall status"],
  );
  assert.equal(summaryLevel([{ status: "up" }, { status: "down" }]), "outage");
  assert.equal(summaryLevel({ status: { indicator: "minor" } }), "degraded");
  assert.equal(summaryLevel({ page: { status: "HASISSUES" } }), "degraded");
  assert.equal(summaryLevel({ status: "down" }), "outage");
  // An indicator is read before a page's state beside it, and a page's state before a single status beside it.
  assert.equal(summaryLevel({ status: { indicator: "major" }, page: { status: "UP" } }), "outage");
  assert.equal(summaryLevel({ page: { status: "UP" }, status: "down" }), "operational");
  // A shape that recognizes the body but not what it says is unknown: the shapes after it aren't asked.
  assert.equal(summaryLevel({ status: { indicator: "sideways" }, page: { status: "UP" } }), "unknown");
  for (const nonsense of [[], {}, null, "up", 1, [{}], { page: {} }, { status: null }, { state: "up" }]) {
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
