import assert from "node:assert/strict";
import { test } from "node:test";

import type { FreeMeter, LimitMonth, MeterMonth } from "./api.ts";
import {
  amount,
  capLabel,
  dollars,
  freeState,
  limitState,
  monthTitle,
  pausedOnFree,
  periodLabel,
} from "./billing-month.ts";

const requests: MeterMonth = {
  meter: "requests",
  name: "API and MCP requests",
  unit: "per million requests",
  counted: true,
  note: "",
  used: 300000,
  projected: 900000,
  allowance: 250000,
};
const records: MeterMonth = { ...requests, meter: "records", name: "Records", counted: false, used: 0, projected: 0 };
const under: FreeMeter = { meter: "requests", left: 200000, over: 0, paused: false, pauses_by_month_end: false };

test("money is dollars to the cent", () => {
  assert.equal(dollars(2500), "$25.00");
  assert.equal(dollars(13920), "$139.20");
  assert.equal(dollars(30), "$0.30");
  assert.equal(dollars(123456789), "$1,234,567.89");
});

test("each meter in its own measure", () => {
  assert.equal(amount("requests", 1234567), "1,234,567");
  assert.equal(amount("storage", 1.5), "1.5 GB");
  assert.equal(amount("ai", 0.5), "$0.50");
});

test("billing off says plainly that nothing is charged", () => {
  const off = monthTitle({ billing: "off" });
  assert.match(off.title, /^Billing is off: this is what this month would cost$/);
  assert.match(off.description, /^Nothing is charged\./);
  assert.equal(monthTitle({ billing: "on" }).title, "This month so far");
});

test("the period is its first and last days", () => {
  assert.equal(
    periodLabel({ period_start: "2026-12-01T00:00:00Z", period_end: "2027-01-01T00:00:00Z" }),
    "December 1 to December 31",
  );
});

test("on Free: what's left, what would reach the ceiling, what would pause, and what isn't counted", () => {
  assert.equal(freeState(requests, under), "200,000 left");
  assert.equal(
    freeState(requests, { ...under, pauses_by_month_end: true }),
    "Would reach the ceiling by the month's end",
  );
  assert.equal(
    freeState(requests, { ...under, left: 0, over: 50000, paused: true }),
    "Would pause: 50,000 past the ceiling",
  );
  assert.equal(freeState(records, under), "Not counted yet");
  const m = {
    meters: [requests, records],
    free: {
      meters: [
        { ...under, paused: true, over: 1 },
        { ...under, meter: "records", paused: true },
      ],
      limits: [],
    },
  };
  assert.deepEqual(pausedOnFree(m), ["API and MCP requests"]);
});

test("limits: the cap, and where the workspace stands, as enforcement checks it", () => {
  const members: LimitMonth = {
    id: "members",
    name: "Members",
    limit: 3,
    used: 3,
    room: false,
    enforced: true,
    note: "",
  };
  assert.equal(capLabel(members), "3");
  assert.equal(capLabel({ ...members, limit: null }), "Unlimited");
  assert.equal(limitState(members), "3 used: full, adding more would be refused");
  assert.equal(limitState({ ...members, used: 2, room: true }), "2 used");
  assert.equal(limitState({ ...members, used: null, room: null, enforced: false }), "Not enforced yet");
});
