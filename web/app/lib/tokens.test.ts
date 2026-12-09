import assert from "node:assert/strict";
import { test } from "node:test";

import { DAY } from "./when.ts";
import { expiresAt, expiryOf, lastUsed, scopeAreas, tokenScopes, type Scope } from "./tokens.ts";

const now = Date.parse("2026-12-08T12:00:00Z");

const catalog: Scope[] = [
  { name: "user:read", description: "Read your account.", credentials: ["session", "personal_access_token"] },
  { name: "sessions:manage", description: "Sessions only.", credentials: ["session"] },
  { name: "workspaces:read", description: "Read workspaces.", credentials: ["session", "personal_access_token"] },
  { name: "workspaces:write", description: "Make workspaces.", credentials: ["session", "personal_access_token"] },
];

test("a token is offered only the scopes a token may hold, in the catalog's order", () => {
  assert.deepEqual(
    tokenScopes(catalog).map((s) => s.name),
    ["user:read", "workspaces:read", "workspaces:write"],
  );
});

test("scopes are grouped by the part of their name before the first colon", () => {
  assert.deepEqual(
    scopeAreas(tokenScopes(catalog)).map(({ area, scopes }) => [area, scopes.map((s) => s.name)]),
    [
      ["user", ["user:read"]],
      ["workspaces", ["workspaces:read", "workspaces:write"]],
    ],
  );
});

test("when a token was last used is coarse, and a token never used says so", () => {
  assert.equal(lastUsed(null, now), "Never used");
  assert.equal(lastUsed(new Date(now - 3 * DAY).toISOString(), now), "Last used within the last week");
});

test("a token's expiry is flagged when it has none, has passed, or is within a week", () => {
  const at = (ms: number) => new Date(now + ms).toISOString();
  assert.deepEqual(expiryOf(null, now), { state: "never" });
  assert.deepEqual(expiryOf(at(-1), now), { state: "expired" });
  assert.deepEqual(expiryOf(at(0), now), { state: "expired" });
  assert.deepEqual(expiryOf(at(3_600_000), now), { state: "soon", days: 1 });
  assert.deepEqual(expiryOf(at(7 * DAY), now), { state: "soon", days: 7 });
  assert.deepEqual(expiryOf(at(7 * DAY + 1), now), { state: "later" });
});

test("an expiration chosen is the moment it lands on, none is null, and anything else is refused", () => {
  assert.equal(expiresAt("30", now), "2027-01-07T12:00:00.000Z");
  assert.equal(expiresAt("365", now), "2027-12-08T12:00:00.000Z");
  assert.equal(expiresAt("never", now), null);
  assert.equal(expiresAt("400", now), undefined);
  assert.equal(expiresAt("", now), undefined);
});
