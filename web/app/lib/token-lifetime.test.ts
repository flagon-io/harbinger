import assert from "node:assert/strict";
import { test } from "node:test";

import { EXPIRATIONS, expirationsWithin, expiresAt, startingExpiration, unreached } from "./tokens.ts";
import { DEFAULT_WORKSPACE_TOKEN_EXPIRATION, lifetimeDays, lifetimePolicy } from "./workspace-tokens.ts";

const now = Date.parse("2026-12-08T12:00:00Z");

// A workspace's maximum token lifetime leaves its tokens' form the choices within it, its own length last when it
// isn't one of them, and never "No expiration"; with none, every choice.
test("a workspace's token form offers only what its lifetime allows", () => {
  assert.deepEqual(expirationsWithin(null), [...EXPIRATIONS]);
  assert.deepEqual(
    expirationsWithin(45).map((e) => e.value),
    ["7", "30", "45"],
  );
  assert.deepEqual(
    expirationsWithin(90).map((e) => e.value),
    ["7", "30", "60", "90"],
  );
  assert.deepEqual(
    expirationsWithin(1).map((e) => e.label),
    ["1 day"],
  );
  assert.ok(!expirationsWithin(366).some((e) => e.days === null));
});

test("a token form starts at its usual choice, or the longest the lifetime allows", () => {
  assert.equal(startingExpiration(expirationsWithin(null), DEFAULT_WORKSPACE_TOKEN_EXPIRATION), "90");
  assert.equal(startingExpiration(expirationsWithin(45), DEFAULT_WORKSPACE_TOKEN_EXPIRATION), "45");
  assert.equal(startingExpiration(expirationsWithin(366), DEFAULT_WORKSPACE_TOKEN_EXPIRATION), "90");
});

test("any whole number of days up to 366 is an expiration", () => {
  assert.equal(expiresAt("45", now), "2027-01-22T12:00:00.000Z");
  assert.equal(expiresAt("366", now), "2027-12-09T12:00:00.000Z");
  for (const bad of ["0", "367", "07", "1.5", "-1", "never ", "abc"]) {
    assert.equal(expiresAt(bad, now), undefined, bad);
  }
});

// A personal token reaches every workspace of its person's, but one past a workspace's lifetime doesn't reach that one.
test("a personal token's form names the workspaces it wouldn't reach", () => {
  const workspaces = [
    { name: "Acme", max_token_lifetime_days: 30 },
    { name: "Globex", max_token_lifetime_days: null },
    { name: "Initech", max_token_lifetime_days: 90 },
  ];
  assert.deepEqual(
    unreached(workspaces, "30").map((w) => w.name),
    [],
  );
  assert.deepEqual(
    unreached(workspaces, "60").map((w) => w.name),
    ["Acme"],
  );
  assert.deepEqual(
    unreached(workspaces, "never").map((w) => w.name),
    ["Acme", "Initech"],
  );
});

test("a maximum token lifetime is typed as whole days, 1 to 366", () => {
  assert.equal(lifetimeDays("90"), 90);
  assert.equal(lifetimeDays(" 366 "), 366);
  for (const bad of ["0", "367", "1.5", "", "ninety"]) {
    assert.equal(lifetimeDays(bad), undefined, bad);
  }
  assert.match(lifetimePolicy(30), /within 30 days/);
  assert.match(lifetimePolicy(1), /within 1 day:/);
});
