import assert from "node:assert/strict";
import { test } from "node:test";

import { installStatus, resourceLinks } from "./resource-links.ts";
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
  assert.equal(await installStatus(), "unknown");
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
