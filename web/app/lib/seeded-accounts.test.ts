import assert from "node:assert/strict";
import { test } from "node:test";

import { seededAccountsFor } from "./seeded-accounts.ts";

test("the seeded accounts are offered locally and on staging, never in production", () => {
  for (const environment of ["local", "staging"]) {
    const accounts = seededAccountsFor(environment);
    assert.ok(accounts.length >= 2, environment);
    for (const a of accounts) {
      assert.match(a.email, /@[a-z0-9.-]+\.test$/);
      assert.ok(a.password.length >= 15, a.email);
      assert.ok(a.name && a.kind && a.holds, a.email);
    }
  }
  for (const environment of ["production", "test", "", "prod"]) {
    assert.deepEqual(seededAccountsFor(environment), [], environment);
  }
});
