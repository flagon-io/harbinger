import assert from "node:assert/strict";
import { test } from "node:test";

import {
  costLabel,
  costLine,
  grantedBy,
  grantKindLabel,
  grantState,
  logFilters,
  logQuery,
  planLabel,
  searchTargets,
  signInMethod,
  utcDay,
} from "./present.ts";

test("a grant says what it gives, who granted it, and where it stands", () => {
  assert.equal(grantKindLabel("unlimited"), "Unlimited");
  assert.equal(grantKindLabel("pay_as_you_go"), "Pay as you go, nothing billed");
  assert.equal(grantedBy({ granted_by_id: null }), "the command line");
  assert.equal(grantedBy({ granted_by_id: "user_01kc54x3swfmn9p7jcbnq7z2mv" }), "user_01kc54x3swfmn9p7jcbnq7z2mv");
  const now = new Date("2026-12-10T12:00:00Z");
  const grant = { standing: false, starts_at: "2026-01-01T00:00:00Z", ends_at: null, ended_at: null };
  assert.equal(grantState({ ...grant, standing: true }, now), "standing");
  assert.equal(grantState({ ...grant, ended_at: "2026-06-01T00:00:00Z" }, now), "ended");
  assert.equal(grantState({ ...grant, ends_at: "2026-06-01T00:00:00Z" }, now), "lapsed");
  assert.equal(grantState({ ...grant, starts_at: "2027-01-01T00:00:00Z" }, now), "scheduled");
});

test("a grant's end, as a date field shows it, is its day in UTC", () => {
  assert.equal(utcDay("2027-06-30T00:00:00Z"), "2027-06-30");
  assert.equal(utcDay("2027-06-30T23:30:00-02:00"), "2027-07-01");
  assert.equal(utcDay(null), "");
  assert.equal(utcDay("soon"), "");
});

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

test("AI cost reads in dollars, finer than a cent below a dollar, with what couldn't be costed", () => {
  assert.equal(costLabel(0), "$0.00");
  assert.equal(costLabel(2200), "$0.0022");
  assert.equal(costLabel(1_234_567_890), "$1,234.57");
  assert.equal(costLine({ calls: 1, cost_micros: 1_250_000, unpriced_calls: 0 }), "$1.25 · 1 call");
  assert.equal(
    costLine({ calls: 3, cost_micros: 0, unpriced_calls: 3 }),
    "$0.00 · 3 calls, 3 calls with no price, not counted",
  );
});
