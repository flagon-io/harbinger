import assert from "node:assert/strict";
import { test } from "node:test";

import { examples, freeAllowance, markupLabel, markups, meters, platformFeeUsd } from "./pricing.ts";

test("every free allowance says how much, audit history and a taste of AI included", () => {
  for (const a of freeAllowance) {
    assert.ok(a.name.trim() && a.amount.trim(), a.name);
  }
  const names = freeAllowance.map((a) => a.name);
  assert.ok(names.includes("Audit log history"));
  assert.ok(names.includes("AI"));
});

test("a paid workspace pays a flat $25 platform fee, and the markups are the ones we print", () => {
  assert.equal(platformFeeUsd, 25);
  assert.equal(markups.platform, 2.5);
  assert.equal(markups.ai, 0.4);
  assert.equal(markupLabel("platform"), "2.5× our infrastructure cost");
  assert.equal(markupLabel("ai"), "Our cost plus 40%");
});

test("every meter has a unit, a markup and volume tiers ending open-ended", () => {
  for (const m of meters) {
    assert.ok(m.unit.trim(), `${m.name} has a unit`);
    assert.ok(Object.hasOwn(markups, m.markup), `${m.name}'s markup is one we print`);
    assert.ok(m.tiers.length > 0, `${m.name} has tiers`);
    m.tiers.forEach((tier, i) => {
      const last = i === m.tiers.length - 1;
      assert.equal(tier.upTo === null, last, `${m.name}: only the last tier is open-ended`);
      assert.ok(tier.rate.trim(), `${m.name}: every tier has a rate`);
    });
  }
});

test("AI is billed at its cost plus the AI markup", () => {
  const ai = meters.find((m) => m.name === "AI");
  assert.ok(ai);
  assert.equal(ai.markup, "ai");
  assert.equal(ai.tiers[0].rate, "$1.40");
});

test("the worked examples grow with the business, and each includes the platform fee", () => {
  const amounts = examples.map((e) => e.monthlyUsd);
  assert.deepEqual(amounts, [32, 75, 400]);
  for (const e of examples) {
    assert.ok(e.monthlyUsd >= platformFeeUsd, `${e.name} is at least the platform fee`);
  }
});
