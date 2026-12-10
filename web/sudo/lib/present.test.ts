import assert from "node:assert/strict";
import { test } from "node:test";

import { logFilters, logQuery, planLabel, searchTargets, signInMethod } from "./present.ts";

test("a search asks for people and workspaces both, but an ID asks only of its own kind", () => {
  assert.deepEqual(searchTargets("  ada@example.com "), { q: "ada@example.com", people: true, workspaces: true });
  assert.deepEqual(searchTargets("acme"), { q: "acme", people: true, workspaces: true });
  assert.deepEqual(searchTargets("user_01kc54x3swfmn9p7jcbnq7z2mv"), {
    q: "user_01kc54x3swfmn9p7jcbnq7z2mv",
    people: true,
    workspaces: false,
  });
  assert.deepEqual(searchTargets("workspace_01kc54x3swfmn9p7jcbnq7z2mv"), {
    q: "workspace_01kc54x3swfmn9p7jcbnq7z2mv",
    people: false,
    workspaces: true,
  });
  assert.deepEqual(searchTargets("team_01kc54x3swfmn9p7jcbnq7z2mv").people, false);
  assert.deepEqual(searchTargets("   "), { q: "", people: false, workspaces: false });
});

test("a plan is said in words, and none where the install doesn't bill", () => {
  assert.equal(planLabel(undefined), "Unlimited: this install doesn't bill");
  assert.equal(planLabel("free"), "Free");
  assert.equal(planLabel({ id: "pay_as_you_go", status: "pending" }), "Pay as you go, pending");
  assert.equal(
    planLabel({ id: "free", status: "active", complimentary: "unlimited" }),
    "Free, complimentary, unlimited",
  );
});

test("a session's sign-in is said in words, and one the console doesn't know as the API names it", () => {
  assert.equal(signInMethod("passkey"), "Passkey");
  assert.equal(signInMethod("magic_link"), "magic link");
});

test("the operator log's filters: an action and whole days, both ends included, anything else left out", () => {
  const f = logFilters({ action: "operator.person", since: "2026-12-01", until: "2026-12-09", cursor: "abc" });
  assert.deepEqual(f, { action: "operator.person", since: "2026-12-01", until: "2026-12-09", cursor: "abc" });
  assert.equal(
    logQuery(f),
    "action=operator.person&since=2026-12-01T00%3A00%3A00Z&until=2026-12-10T00%3A00%3A00Z&cursor=abc&limit=50",
  );
  const bad = logFilters({ action: "DROP TABLE", since: "2026-02-30", until: ["nope"] });
  assert.deepEqual(bad, { action: "", since: "", until: "", cursor: "" });
  assert.equal(logQuery(bad), "limit=50");
});
