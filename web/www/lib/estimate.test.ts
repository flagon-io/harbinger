import assert from "node:assert/strict";
import { test } from "node:test";

import { capText, estimate, formatAmount, inputs, parseCap, presets, stopIndex, usd, withCap } from "./estimate.ts";
import {
  defaultSpendCapUsd,
  examples,
  exampleCost,
  meters,
  monthlyCost,
  monthlyMinimumUsd,
  usageCost,
} from "./pricing.ts";

const close = (actual: number, expected: number, message?: string) =>
  assert.ok(Math.abs(actual - expected) < 1e-9, message ?? `${actual} is not ${expected}`);

test("a workspace inside its free allowance is on Free, and its month is $0", () => {
  const usage = Object.fromEntries(meters.map((m) => [m.id, m.free]));
  for (const e of [estimate(usage), estimate({})]) {
    assert.equal(e.plan, "free");
    assert.equal(e.minimum, 0);
    assert.equal(e.unusedCredit, 0);
    assert.equal(e.total, 0);
  }
});

test("one unit past the allowance needs pay as you go, and the month is the minimum, nearly all of it unused credit", () => {
  const e = estimate({ email: 1_001 });
  assert.equal(e.plan, "payg");
  assert.equal(e.minimum, monthlyMinimumUsd);
  close(e.usage, 0.001);
  close(e.unusedCredit, monthlyMinimumUsd - 0.001);
  assert.equal(e.total, monthlyMinimumUsd);
});

test("the minimum is usage credit: $10 of usage costs $25, and $80 costs $80, never the two added up", () => {
  // 1k emails free, then $1 per thousand.
  const ten = estimate({ email: 11_000 });
  close(ten.usage, 10);
  close(ten.unusedCredit, 15);
  assert.equal(ten.total, 25);
  const eighty = estimate({ email: 81_000 });
  close(eighty.usage, 80);
  assert.equal(eighty.unusedCredit, 0);
  close(eighty.total, 80);
});

test("a paying workspace's estimate is the page's monthly cost, so the examples come out the same", () => {
  for (const ex of examples) {
    close(estimate(ex.usage).total, monthlyCost(ex.usage), ex.name);
    close(estimate(ex.usage).usage, usageCost(ex.usage), ex.name);
    assert.equal(Math.round(estimate(ex.usage).total), exampleCost(ex), ex.name);
  }
});

test("each line is its meter's graduated cost, and the step-downs' saving is against the first rate", () => {
  // 250k requests free, then 10M at $6 and 5M at $5: $85, against $90 at the first rate.
  const e = estimate({ requests: 250_000 + 15_000_000 });
  const line = e.lines.find((l) => l.id === "requests");
  assert.ok(line);
  close(line.cost, 85);
  close(line.atBaseRate, 90);
  close(e.volumeSavings, 5);
  close(e.total, 85);
  assert.deepEqual(
    e.lines.map((l) => l.id),
    meters.map((m) => m.id),
  );
});

test("volume steps save only what they take off the month: under the minimum they change nothing", () => {
  // Storage past 1 TB: 1,000 GB at $0.05 and 100 GB at $0.04 is $54, against $55 at the first rate: $1 off.
  close(estimate({ storage: 1 + 1_100 }).volumeSavings, 1);
  // Records at volume, but the whole month under $25: the steps can't take anything off a minimum.
  const small = estimate({ records: 25_000 + 1_100_000 });
  assert.ok(small.lines.some((l) => l.atBaseRate > l.cost));
  assert.equal(small.total, monthlyMinimumUsd);
  assert.equal(small.volumeSavings, 0);
});

test("a cap is the most a month can cost, and passing it pauses the extras", () => {
  const month = (usage: number) => ({ usage, minimum: monthlyMinimumUsd, total: Math.max(monthlyMinimumUsd, usage) });
  assert.deepEqual(withCap(month(80), null), { bill: 80, paused: false, cap: null });
  assert.deepEqual(withCap(month(80), 100), { bill: 80, paused: false, cap: 100 });
  assert.deepEqual(withCap(month(80), 80), { bill: 80, paused: false, cap: 80 });
  assert.deepEqual(withCap(month(400), 100), { bill: 100, paused: true, cap: 100 });
  assert.deepEqual(withCap(month(10), 30), { bill: 25, paused: false, cap: 30 });
});

test("a cap can't go below the minimum: one set under it counts as the minimum", () => {
  const month = (usage: number) => ({ usage, minimum: monthlyMinimumUsd, total: Math.max(monthlyMinimumUsd, usage) });
  assert.deepEqual(withCap(month(400), 10), { bill: monthlyMinimumUsd, paused: true, cap: monthlyMinimumUsd });
  assert.deepEqual(withCap(month(10), 0), { bill: monthlyMinimumUsd, paused: false, cap: monthlyMinimumUsd });
});

test("the estimator starts at pay as you go's default cap, and past it reads the cap", () => {
  assert.equal(presets[0].cap, defaultSpendCapUsd);
  assert.equal(parseCap(capText(presets[0].cap)), defaultSpendCapUsd);
  // $150 of email past the allowance, under the default cap: $100, paused there.
  assert.deepEqual(withCap(estimate({ email: 151_000 }), defaultSpendCapUsd), {
    bill: defaultSpendCapUsd,
    paused: true,
    cap: defaultSpendCapUsd,
  });
});

test("clearing the cap field lifts the cap", () => {
  assert.equal(parseCap(""), null);
  assert.equal(parseCap("  "), null);
  assert.equal(parseCap("abc"), null);
  assert.equal(parseCap("250"), 250);
  assert.equal(parseCap("-5"), 0);
  assert.equal(capText(null), "");
});

test("each example comes with a cap that keeps its month the one the docs quote, never paused", () => {
  for (const ex of examples) {
    const preset = presets.find((p) => p.name === ex.name);
    assert.ok(preset, ex.name);
    const { bill, paused } = withCap(estimate(preset.usage), preset.cap);
    assert.equal(paused, false, ex.name);
    assert.equal(Math.round(bill), exampleCost(ex), ex.name);
    // Under the default cap, the example keeps it; past it, the example has lifted it.
    assert.equal(preset.cap, monthlyCost(ex.usage) > defaultSpendCapUsd ? null : defaultSpendCapUsd, ex.name);
  }
  assert.equal(presets.find((p) => p.name === "A large company")?.cap, null);
});

test("Free bills nothing, so a cap changes nothing", () => {
  assert.deepEqual(withCap(estimate({}), 0), { bill: 0, paused: false, cap: 0 });
  assert.deepEqual(withCap(estimate({}), 50), { bill: 0, paused: false, cap: 50 });
});

test("every slider is a meter, starts at nothing, rises, and has a stop at its free allowance", () => {
  for (const input of inputs) {
    const meter = meters.find((m) => m.id === input.id);
    assert.ok(meter, input.id);
    assert.equal(input.stops[0], 0, input.id);
    input.stops.forEach((stop, i) => i > 0 && assert.ok(stop > input.stops[i - 1], `${input.id} rises`));
    if (meter.free > 0) assert.ok(input.stops.includes(meter.free), `${input.id} stops at its allowance`);
  }
});

test("every meter the examples use has a slider, so a preset shows all of its bill", () => {
  for (const preset of presets) {
    for (const id of Object.keys(preset.usage)) {
      assert.ok(
        inputs.some((i) => i.id === id),
        `${preset.name}: ${id}`,
      );
    }
  }
});

test("the estimator starts free, then offers the page's examples", () => {
  assert.equal(estimate(presets[0].usage).total, 0);
  assert.deepEqual(
    presets.slice(1).map((p) => p.name),
    examples.map((e) => e.name),
  );
});

test("a slider sits at the highest stop at or under its amount", () => {
  const requests = inputs.find((i) => i.id === "requests");
  assert.ok(requests);
  assert.equal(stopIndex(requests, 0), 0);
  assert.equal(stopIndex(requests, 250_000), requests.stops.indexOf(250_000));
  assert.equal(stopIndex(requests, 4_750_000), requests.stops.indexOf(2_500_000));
  assert.equal(stopIndex(requests, 10 ** 12), requests.stops.length - 1);
});

test("amounts read the way the page writes them", () => {
  assert.equal(formatAmount("count", 0), "0");
  assert.equal(formatAmount("count", 500), "500");
  assert.equal(formatAmount("count", 25_000), "25k");
  assert.equal(formatAmount("count", 4_750_000), "4.75M");
  assert.equal(formatAmount("count", 1_000_000_000), "1B");
  assert.equal(formatAmount("gigabytes", 10), "10 GB");
  assert.equal(formatAmount("gigabytes", 2_500), "2.5 TB");
  assert.equal(formatAmount("dollars", 0.5), "$0.50");
  assert.equal(usd(31.56, true), "$31.56");
  assert.equal(usd(31.56), "$32");
  assert.equal(usd(1234), "$1,234");
});
