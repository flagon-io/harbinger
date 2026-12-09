import assert from "node:assert/strict";
import { test } from "node:test";

import { catalog, catalogLimit, catalogPlan } from "./pricing.ts";

test("the catalog has both plans, Free capped and pay as you go needing a card", () => {
  assert.deepEqual(
    catalog.plans.map((p) => p.id),
    ["free", "pay_as_you_go"],
  );
  assert.equal(catalogPlan("free").needs_card, false);
  assert.equal(catalogPlan("free").per_owner, 1);
  assert.equal(catalogPlan("pay_as_you_go").needs_card, true);
  assert.equal(catalogPlan("pay_as_you_go").minimum_usd, 25);
});

test("a limit is a number, or null for none", () => {
  assert.equal(catalogLimit("members", "free"), 3);
  assert.equal(catalogLimit("members", "pay_as_you_go"), null);
  assert.throws(() => catalogLimit("seats", "free"));
});

test("every meter's tiers rise, the last unbounded", () => {
  for (const m of catalog.meters) {
    assert.ok(m.tiers.length > 0, m.id);
    assert.equal(m.tiers.at(-1)?.upTo, null, m.id);
    let last = 0;
    for (const t of m.tiers.slice(0, -1)) {
      assert.ok(t.upTo !== null && t.upTo > last, m.id);
      last = t.upTo ?? last;
    }
  }
});
