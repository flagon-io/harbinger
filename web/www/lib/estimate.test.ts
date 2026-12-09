import assert from "node:assert/strict";
import { test } from "node:test";

import { estimate, formatAmount, inputs, presets, stopIndex, usd, withCap } from "./estimate.ts";
import { examples, exampleCost, meters, monthlyCost, platformFeeUsd } from "./pricing.ts";

const close = (actual: number, expected: number, message?: string) =>
  assert.ok(Math.abs(actual - expected) < 1e-9, message ?? `${actual} is not ${expected}`);

test("a workspace inside its free allowance pays nothing, not even the platform fee", () => {
  const usage = Object.fromEntries(meters.map((m) => [m.id, m.free]));
  const e = estimate(usage);
  assert.equal(e.free, true);
  assert.equal(e.platformFee, 0);
  assert.equal(e.total, 0);
  assert.equal(estimate({}).total, 0);
});

test("one unit past the allowance brings in the platform fee", () => {
  const e = estimate({ email: 1_001 });
  assert.equal(e.free, false);
  assert.equal(e.platformFee, platformFeeUsd);
  close(e.total, platformFeeUsd + 0.001);
});

test("a paying workspace's estimate is the page's monthly cost, so the examples come out the same", () => {
  for (const ex of examples) {
    close(estimate(ex.usage).total, monthlyCost(ex.usage), ex.name);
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
  close(e.total, platformFeeUsd + 85);
  assert.deepEqual(
    e.lines.map((l) => l.id),
    meters.map((m) => m.id),
  );
});

test("a cap is the most a month can cost, and passing it pauses the extras, never the platform fee", () => {
  const month = (total: number) => ({ total, platformFee: platformFeeUsd });
  assert.deepEqual(withCap(month(80), null), { bill: 80, paused: false });
  assert.deepEqual(withCap(month(80), 100), { bill: 80, paused: false });
  assert.deepEqual(withCap(month(80), 80), { bill: 80, paused: false });
  assert.deepEqual(withCap(month(400), 100), { bill: 100, paused: true });
  assert.deepEqual(withCap(month(400), 10), { bill: platformFeeUsd, paused: true });
  assert.deepEqual(withCap(estimate({}), 0), { bill: 0, paused: false });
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
