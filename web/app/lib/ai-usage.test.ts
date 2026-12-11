import assert from "node:assert/strict";
import { test } from "node:test";

import { type AIUsageTotals, callsLabel, costLabel, costLine, tokensLabel, usagePeriodLabel } from "./ai-usage.ts";

const totals = (over: Partial<AIUsageTotals> = {}): AIUsageTotals => ({
  calls: 0,
  input_tokens: 0,
  output_tokens: 0,
  cache_read_tokens: 0,
  cache_write_tokens: 0,
  cost_micros: 0,
  unpriced_calls: 0,
  ...over,
});

test("model cost reads in dollars, finer than a cent below a dollar", () => {
  assert.equal(costLabel(0), "$0.00");
  assert.equal(costLabel(1_250_000), "$1.25");
  assert.equal(costLabel(1_234_567_890), "$1,234.57");
  assert.equal(costLabel(2200), "$0.0022");
  assert.equal(costLabel(50_000), "$0.05");
  assert.equal(costLabel(-2200), "-$0.0022");
});

test("calls and tokens are counted, grouped", () => {
  assert.equal(callsLabel(1), "1 call");
  assert.equal(callsLabel(1200), "1,200 calls");
  assert.equal(tokensLabel(totals({ input_tokens: 120000, output_tokens: 9000 })), "120,000 in, 9,000 out");
  assert.equal(
    tokensLabel(totals({ input_tokens: 1, output_tokens: 2, cache_read_tokens: 300, cache_write_tokens: 40 })),
    "1 in, 2 out, 340 through the cache",
  );
});

test("a part of the month says what it cost, and what couldn't be costed", () => {
  assert.equal(costLine(totals({ calls: 3, cost_micros: 2200 })), "$0.0022 · 3 calls");
  assert.equal(
    costLine(totals({ calls: 3, cost_micros: 2200, unpriced_calls: 1 })),
    "$0.0022 · 3 calls, 1 call on a model with no price, not counted",
  );
});

test("the month's dates, in UTC", () => {
  assert.equal(
    usagePeriodLabel({ period_start: "2026-12-01T00:00:00Z", period_end: "2027-01-01T00:00:00Z" }),
    "December 1 to December 31",
  );
});
