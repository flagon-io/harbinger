import assert from "node:assert/strict";
import { test } from "node:test";

import {
  examples,
  exampleCost,
  freeAllowance,
  markupLabel,
  markups,
  meterCost,
  meters,
  monthlyCost,
  platformFeeUsd,
  rateLabel,
} from "./pricing.ts";

const meter = (id: string) => {
  const m = meters.find((x) => x.id === id);
  assert.ok(m, id);
  return m;
};

test("every free allowance says how much, audit history and a taste of AI included", () => {
  for (const a of freeAllowance) {
    assert.ok(a.name.trim() && a.amount.trim(), a.name);
  }
});

test("the fee and markups are the ones we print", () => {
  assert.equal(platformFeeUsd, 25);
  assert.deepEqual(markups.platform, [2.5, 2, 1.6]);
  assert.equal(markups.passThrough, 0.4);
  assert.equal(markupLabel("platform"), "2.5× our cost, stepping down to 2× and 1.6× at volume");
  assert.equal(markupLabel("passThrough"), "Our cost plus 40%");
});

test("every meter's tiers end open-ended, get cheaper, and step at its volume", () => {
  for (const m of meters) {
    assert.ok(m.unit.trim(), `${m.id} has a unit`);
    m.tiers.forEach((tier, i) => {
      assert.equal(tier.upTo === null, i === m.tiers.length - 1, `${m.id}: only the last tier is open-ended`);
      assert.ok(tier.range.trim(), `${m.id}: every tier says its range`);
      if (i > 0) {
        assert.ok(tier.rate < m.tiers[i - 1].rate, `${m.id}: each tier is cheaper than the one before`);
        assert.ok(tier.upTo === null || tier.upTo > m.tiers[i - 1].upTo!, `${m.id}: tiers rise`);
      }
    });
  }
});

test("the rates are the published ones", () => {
  const rates = (id: string) => meter(id).tiers.map((t) => rateLabel(t.rate));
  assert.deepEqual(rates("requests"), ["$6.00", "$5.00", "$4.00"]);
  assert.deepEqual(rates("records"), ["$0.05", "$0.04", "$0.03"]);
  assert.deepEqual(rates("storage"), ["$0.05", "$0.04", "$0.03"]);
  assert.deepEqual(rates("runs"), ["$1.25", "$1.00", "$0.80"]);
  assert.deepEqual(rates("audit"), ["$1.00", "$0.80", "$0.60"]);
  assert.deepEqual(rates("email"), ["$1.00", "$0.80", "$0.65"]);
  assert.deepEqual(rates("ai"), ["$1.40"]);
  assert.equal(meter("email").markup, "passThrough");
  assert.equal(meter("ai").markup, "passThrough");
});

test("usage within the free allowance costs nothing", () => {
  for (const m of meters) {
    assert.equal(meterCost(m, m.free), 0, m.id);
  }
});

test("usage past the allowance is billed graduated, each tier at its own rate", () => {
  // 250k free, then 10M at $6 and 5M more at $5.
  assert.equal(meterCost(meter("requests"), 250_000 + 15_000_000), 10 * 6 + 5 * 5);
  // 1k free, then 100k at $1 and 50k at $0.80.
  assert.equal(meterCost(meter("email"), 1_000 + 150_000), 100 + 50 * 0.8);
  // $0.50 free, then cost plus 40%.
  assert.ok(Math.abs(meterCost(meter("ai"), 10.5) - 14) < 1e-9);
  assert.equal(monthlyCost({}), platformFeeUsd);
});

test("the worked examples come to about $32, $75 and $400", () => {
  assert.deepEqual(examples.map(exampleCost), [32, 75, 400]);
});
