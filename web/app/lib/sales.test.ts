import assert from "node:assert/strict";
import { test } from "node:test";

import {
  DEFAULT_STAGES,
  type Deal,
  type Pipeline,
  amountInput,
  salesInstalled,
  byStage,
  categoryLabel,
  dealCount,
  formatDay,
  formatMoney,
  minorDigits,
  parseAmount,
  stageLabel,
  totals,
} from "./sales.ts";

const pipeline: Pipeline = {
  id: "pipeline_1",
  name: "Sales",
  stages: [...DEFAULT_STAGES],
  version: 1,
  created_at: "2026-12-10T09:00:00Z",
  updated_at: "2026-12-10T09:00:00Z",
  deleted_at: null,
};

function deal(id: string, stage: string, value: Deal["value"], pipelineId = pipeline.id): Deal {
  return {
    id,
    name: id,
    pipeline_id: pipelineId,
    stage,
    stage_category: "open",
    value,
    expected_close_on: null,
    customer_id: null,
    contact_ids: [],
    owner_id: null,
    description: null,
    version: 1,
    created_at: "2026-12-10T09:00:00Z",
    updated_at: "2026-12-10T09:00:00Z",
    deleted_at: null,
    created_by: null,
    updated_by: null,
  };
}

test("the first pipeline's stages run from lead to a close, won or lost, each key unique", () => {
  assert.deepEqual(
    DEFAULT_STAGES.map((s) => s.label),
    ["Lead", "Qualified", "Proposal", "Negotiation", "Won", "Lost"],
  );
  assert.equal(new Set(DEFAULT_STAGES.map((s) => s.key)).size, DEFAULT_STAGES.length);
  assert.equal(stageLabel(pipeline, "won"), "Won");
  assert.equal(stageLabel(pipeline, "gone"), "gone");
  assert.equal(stageLabel(undefined, "won"), "won");
});

test("money is shown from minor units in its currency's places", () => {
  assert.equal(minorDigits("USD"), 2);
  assert.equal(minorDigits("JPY"), 0);
  assert.equal(minorDigits("KWD"), 3);
  assert.equal(formatMoney({ amount: 1250050, currency: "USD" }), "$12,500.50");
  assert.equal(formatMoney({ amount: 1250050, currency: "USD" }, "en-US", true), "$12,501");
  assert.equal(formatMoney({ amount: 1999, currency: "JPY" }), "¥1,999");
  assert.equal(formatMoney({ amount: 1999, currency: "KWD" }).replace(/\s/g, " "), "KWD 1.999");
});

test("an amount as typed becomes minor units exactly, or says what's wrong", () => {
  assert.deepEqual(parseAmount("12,500.50", "USD"), { ok: true, value: 1250050 });
  assert.deepEqual(parseAmount("12500", "USD"), { ok: true, value: 1250000 });
  assert.deepEqual(parseAmount("0.1", "USD"), { ok: true, value: 10 });
  assert.deepEqual(parseAmount("19.99", "USD"), { ok: true, value: 1999 });
  assert.deepEqual(parseAmount("1999", "JPY"), { ok: true, value: 1999 });
  assert.deepEqual(parseAmount("1.999", "KWD"), { ok: true, value: 1999 });
  assert.equal(parseAmount("1.5", "JPY").ok, false);
  assert.equal(parseAmount("1.234", "USD").ok, false);
  assert.equal(parseAmount("-5", "USD").ok, false);
  assert.equal(parseAmount("five", "USD").ok, false);
  assert.equal(parseAmount("99999999999999999", "USD").ok, false);
});

test("an amount goes back into a field as typed", () => {
  assert.equal(amountInput({ amount: 1250050, currency: "USD" }), "12500.50");
  assert.equal(amountInput({ amount: 5, currency: "USD" }), "0.05");
  assert.equal(amountInput({ amount: 1999, currency: "JPY" }), "1999");
});

test("a board's columns are its stages in order, each with its deals; others' deals left out", () => {
  const columns = byStage(pipeline, [
    deal("a", "lead", null),
    deal("b", "won", null),
    deal("c", "lead", null),
    deal("d", "lead", null, "pipeline_2"),
    deal("e", "retired", null),
  ]);
  assert.deepEqual(
    [...columns.keys()],
    DEFAULT_STAGES.map((s) => s.key),
  );
  assert.deepEqual(
    columns.get("lead")?.map((d) => d.id),
    ["a", "c"],
  );
  assert.deepEqual(
    columns.get("won")?.map((d) => d.id),
    ["b"],
  );
});

test("totals are kept per currency, never added across them", () => {
  assert.deepEqual(
    totals([
      deal("a", "lead", { amount: 100, currency: "USD" }),
      deal("b", "lead", { amount: 500, currency: "EUR" }),
      deal("c", "lead", { amount: 250, currency: "USD" }),
      deal("d", "lead", null),
    ]),
    [
      { currency: "EUR", amount: 500 },
      { currency: "USD", amount: 350 },
    ],
  );
  assert.deepEqual(totals([]), []);
});

test("a day reads the same everywhere; counts and categories read as words", () => {
  assert.equal(formatDay("2027-01-15"), "Jan 15, 2027");
  assert.equal(formatDay("not a day"), "not a day");
  assert.equal(dealCount(0), "No deals");
  assert.equal(dealCount(1), "1 deal");
  assert.equal(dealCount(1200), "1,200 deals");
  assert.equal(categoryLabel("won"), "Won");
  assert.equal(categoryLabel("constructor"), "constructor");
});

test("every workspace has sales until installing apps is built", () => {
  assert.equal(salesInstalled({ id: "workspace_01kc54x3swfmn9p7jcbnq7z2mv" }), true);
});
