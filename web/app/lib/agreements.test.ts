import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type Agreement,
  type AgreementDraft,
  type Repeat,
  addDays,
  addressLine,
  addressLines,
  agreementBody,
  agreementPatch,
  agreementStatusLabel,
  amountInput,
  buildRule,
  dayIn,
  dayOrdinal,
  describeRule,
  durationLabel,
  formatLocal,
  formatMoney,
  formatPrice,
  howOften,
  isDay,
  isZone,
  OCCURRENCE_STATUSES,
  occurrenceOwed,
  occurrenceStatusLabel,
  parseAmount,
  parseRule,
  reasonLabel,
} from "./agreements.ts";

test("money is shown from minor units in its currency, and typed back to them exactly", () => {
  assert.equal(formatMoney({ amount: 4500, currency: "USD" }), "$45.00");
  assert.equal(formatMoney({ amount: 4500, currency: "JPY" }), "¥4,500");
  assert.match(formatMoney({ amount: 12345, currency: "KWD" }), /^KWD\s12\.345$/);
  assert.equal(formatPrice({ amount: 12000, currency: "USD", per: "P1M" }), "$120.00 a month");
  assert.equal(formatPrice({ amount: 4500, currency: "USD", per: "visit" }), "$45.00 a visit");
  assert.deepEqual(parseAmount("1,250.5", "USD"), { ok: true, value: 125050 });
  assert.deepEqual(parseAmount("45", "USD"), { ok: true, value: 4500 });
  assert.deepEqual(parseAmount("0.1", "USD"), { ok: true, value: 10 });
  assert.equal(parseAmount("4.505", "USD").ok, false);
  assert.equal(parseAmount("4.5", "JPY").ok, false);
  assert.equal(parseAmount("-4", "USD").ok, false);
  assert.equal(parseAmount("forty", "USD").ok, false);
  assert.equal(amountInput({ amount: 5, currency: "USD" }), "0.05");
  assert.equal(amountInput({ amount: 4500, currency: "JPY" }), "4500");
});

test("the picker's choices make the rules the API expands, and read back as the same choice", () => {
  const cases: [Repeat, string][] = [
    [{ kind: "weekly", interval: 1, weekdays: ["MO"], months: [] }, "FREQ=WEEKLY;BYDAY=MO"],
    [{ kind: "weekly", interval: 2, weekdays: ["TH", "MO"], months: [] }, "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH"],
    [
      { kind: "weekly", interval: 1, weekdays: ["TU"], months: [3, 4, 5, 6, 7, 8, 9, 10] },
      "FREQ=WEEKLY;BYDAY=TU;BYMONTH=3,4,5,6,7,8,9,10",
    ],
    [
      { kind: "monthly", interval: 3, on: { by: "weekday", nth: 2, weekday: "TU" }, months: [] },
      "FREQ=MONTHLY;INTERVAL=3;BYDAY=2TU",
    ],
    [
      { kind: "monthly", interval: 1, on: { by: "weekday", nth: -1, weekday: "FR" }, months: [] },
      "FREQ=MONTHLY;BYDAY=-1FR",
    ],
    [{ kind: "monthly", interval: 1, on: { by: "day", day: 15 }, months: [] }, "FREQ=MONTHLY;BYMONTHDAY=15"],
  ];
  for (const [repeat, rule] of cases) {
    assert.equal(buildRule(repeat), rule);
    assert.deepEqual(parseRule(rule), {
      ...repeat,
      ...(repeat.kind === "weekly" ? { weekdays: [...repeat.weekdays].sort((a, b) => order(a) - order(b)) } : {}),
    });
  }
  // Every month is no month at all.
  assert.equal(
    buildRule({ kind: "weekly", interval: 1, weekdays: ["MO"], months: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12] }),
    "FREQ=WEEKLY;BYDAY=MO",
  );
  assert.equal(buildRule({ kind: "custom", rule: " RRULE:FREQ=DAILY;INTERVAL=10 " }), "FREQ=DAILY;INTERVAL=10");
  for (const rule of ["FREQ=DAILY", "FREQ=WEEKLY;BYDAY=MO;COUNT=4", "FREQ=MONTHLY;BYDAY=MO,TU", "nonsense", ""]) {
    assert.equal(parseRule(rule).kind, "custom", rule);
  }
});

function order(day: string) {
  return ["MO", "TU", "WE", "TH", "FR", "SA", "SU"].indexOf(day);
}

test("a rule reads in plain words for the common cases, and as itself otherwise", () => {
  const cases: [string, string][] = [
    ["FREQ=WEEKLY;BYDAY=MO", "Every week on Monday"],
    ["FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH", "Every 2 weeks on Monday and Thursday"],
    ["FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR", "Every weekday"],
    ["FREQ=DAILY;BYDAY=MO,TU,WE,TH,FR", "Every weekday"],
    ["FREQ=DAILY", "Every day"],
    ["FREQ=DAILY;INTERVAL=3", "Every 3 days"],
    ["FREQ=MONTHLY", "Every month"],
    ["FREQ=MONTHLY;INTERVAL=3;BYDAY=2TU", "Every 3 months on the second Tuesday"],
    ["FREQ=MONTHLY;BYDAY=-1FR", "Every month on the last Friday"],
    ["FREQ=MONTHLY;BYMONTHDAY=1", "Every month on the 1st"],
    ["FREQ=MONTHLY;BYMONTHDAY=22", "Every month on the 22nd"],
    ["FREQ=MONTHLY;BYMONTHDAY=-1", "Every month on the last day"],
    ["FREQ=WEEKLY;BYDAY=TU;BYMONTH=3,4,5,6,7,8,9,10", "Every week on Tuesday, March to October"],
    ["FREQ=MONTHLY;BYMONTHDAY=1;BYMONTH=1,4,7,10", "Every month on the 1st, January, April, July and October"],
    ["FREQ=YEARLY", "Every year"],
    ["FREQ=YEARLY;BYMONTH=4;BYMONTHDAY=15", "Every year on April 15"],
    ["FREQ=WEEKLY;BYDAY=MO;COUNT=6", "Every week on Monday, 6 times"],
    ["FREQ=WEEKLY;BYDAY=MO;UNTIL=20271231T000000Z", "Every week on Monday, until Dec 31, 2027"],
    ["RRULE:freq=weekly;byday=fr", "Every week on Friday"],
  ];
  for (const [rule, words] of cases) {
    assert.equal(describeRule(rule), words, rule);
  }
  for (const rule of ["FREQ=HOURLY", "FREQ=MONTHLY;BYSETPOS=-1;BYDAY=MO,TU", "FREQ=WEEKLY;BYDAY=XX", "garbage"]) {
    assert.equal(describeRule(rule), null, rule);
    assert.equal(howOften(rule), rule);
  }
  assert.equal(dayOrdinal(11), "11th");
  assert.equal(dayOrdinal(23), "23rd");
});

test("the day it is in a zone, and the days around it", () => {
  assert.equal(dayIn("Pacific/Auckland", Date.parse("2027-01-12T20:00:00Z")), "2027-01-13");
  assert.equal(dayIn("America/Los_Angeles", Date.parse("2027-01-12T05:00:00Z")), "2027-01-11");
  assert.equal(addDays("2027-02-28", 1), "2027-03-01");
  assert.equal(addDays("2027-01-01", -1), "2026-12-31");
  assert.ok(isDay("2028-02-29"));
  assert.equal(isDay("2027-02-29"), false);
  assert.ok(isZone("America/Denver"));
  assert.equal(isZone("Mars/Olympus"), false);
  assert.equal(isZone(""), false);
});

test("times and lengths read as people say them", () => {
  assert.equal(formatLocal("2027-01-12T15:45:00"), "Jan 12, 2027, 3:45 PM");
  assert.equal(durationLabel(2700), "45 min");
  assert.equal(durationLabel(3600), "1 h");
  assert.equal(durationLabel(5400), "1 h 30 min");
  assert.equal(agreementStatusLabel("paused"), "Paused");
});

test("an occurrence's status and why its visit ended undone read as words", () => {
  assert.deepEqual(OCCURRENCE_STATUSES.map(occurrenceStatusLabel), [
    "Upcoming",
    "Open",
    "Booked",
    "Completed",
    "Skipped",
    "Missed",
    "Cancelled",
  ]);
  assert.equal(occurrenceStatusLabel("someday"), "someday");
  assert.deepEqual(OCCURRENCE_STATUSES.filter(occurrenceOwed), ["upcoming", "open", "booked"]);
  assert.equal(reasonLabel("not_home"), "Nobody was there");
  assert.equal(reasonLabel("lost_keys"), "lost_keys");
});

test("an address is written on a line and on an envelope", () => {
  const a = { country: "US", lines: ["1418 Larkspur Lane"], locality: "Newark", region: "DE", postal_code: "19711" };
  assert.equal(addressLine(a), "1418 Larkspur Lane, Newark, DE 19711");
  assert.deepEqual(addressLines(a), ["1418 Larkspur Lane", "Newark, DE 19711", "United States"]);
  assert.equal(
    addressLine({ country: "FR", lines: ["10 Rue de Rivoli"], locality: "Paris" }),
    "10 Rue de Rivoli, Paris",
  );
});

const customer = "customer_01kc54x3swfmn9p7jcbnq7z2mv";
const place = "place_01kc54x3swfmn9p7jcbnq7z2mv";
const service = "item_01kc54x3swfmn9p7jcbnq7z2mv";

const draft: AgreementDraft = {
  id: "agreement_01kc54x3swfmn9p7jcbnq7z2mv",
  customer_id: customer,
  place_id: place,
  service_id: service,
  duration_minutes: "45",
  repeat: { kind: "monthly", interval: 3, on: { by: "weekday", nth: 2, weekday: "TU" }, months: [] },
  first_day: "2027-01-12",
  first_time: "09:00",
  zone: "America/New_York",
  price: "120",
  currency: "USD",
  per: "P3M",
  initial: false,
  initial_day: "",
  initial_time: "",
  initial_price: "",
  starts_on: "",
  ends_on: "",
  job_horizon_days: "28",
  arrival_window_minutes: "",
  notes: "",
};

test("a draft makes the body the API takes, leaving out what wasn't given", () => {
  const res = agreementBody(draft);
  assert.ok(res.ok);
  assert.deepEqual(res.body, {
    id: "agreement_01kc54x3swfmn9p7jcbnq7z2mv",
    customer: { id: customer },
    place_id: place,
    service: { id: service, duration_seconds: 2700 },
    recurrence: {
      rule: "FREQ=MONTHLY;INTERVAL=3;BYDAY=2TU",
      starts: "2027-01-12T09:00:00",
      zone: "America/New_York",
      exclusions: [],
      additions: [],
    },
    price: { amount: 12000, currency: "USD", per: "P3M" },
    job_horizon_days: 28,
  });

  // A visit length left empty is the service's own.
  const own = agreementBody({ ...draft, duration_minutes: " " });
  assert.ok(own.ok);
  assert.deepEqual(own.body.service, { id: service });

  const full = agreementBody({
    ...draft,
    initial: true,
    initial_day: "2027-01-05",
    initial_time: "08:30",
    initial_price: "250",
    starts_on: "2027-01-01",
    ends_on: "2027-12-31",
    job_horizon_days: "42",
    arrival_window_minutes: "240",
    notes: " Gate code with the customer. ",
  });
  assert.ok(full.ok);
  assert.equal(full.body.job_horizon_days, 42);
  assert.equal(full.body.arrival_window_seconds, 14_400);
  assert.deepEqual(full.body.initial, {
    at: { local: "2027-01-05T08:30:00", zone: "America/New_York" },
    price: { amount: 25000, currency: "USD" },
  });
  assert.equal(full.body.starts_on, "2027-01-01");
  assert.equal(full.body.ends_on, "2027-12-31");
  assert.equal(full.body.notes, "Gate code with the customer.");
});

test("a draft's problems are named by the fields the API would name", () => {
  const res = agreementBody({
    ...draft,
    customer_id: "",
    service_id: "",
    duration_minutes: "0",
    repeat: { kind: "weekly", interval: 1, weekdays: [], months: [] },
    zone: "Nowhere/Special",
    price: "12.345",
    ends_on: "2026-01-01",
    job_horizon_days: "90",
    arrival_window_minutes: "5",
  });
  assert.equal(res.ok, false);
  assert.deepEqual(Object.keys(res.ok ? {} : res.errors).sort(), [
    "arrival_window_seconds",
    "customer.id",
    "ends_on",
    "job_horizon_days",
    "price.amount",
    "recurrence",
    "recurrence.zone",
    "service.duration_seconds",
    "service.id",
  ]);
  // A customer chosen needs one of its places.
  const placeless = agreementBody({ ...draft, place_id: "" });
  assert.deepEqual(placeless.ok ? [] : Object.keys(placeless.errors), ["place_id"]);
});

const agreement: Agreement = {
  id: "agreement_01kc54x3swfmn9p7jcbnq7z2mv",
  customer: { id: customer, name: "Dana Whitfield" },
  place_id: place,
  address: { country: "US", lines: ["1418 Larkspur Lane"], locality: "Newark", region: "DE" },
  point: null,
  service: { id: service, name: "Quarterly exterior service", duration_seconds: 2700 },
  recurrence: {
    rule: "FREQ=MONTHLY;INTERVAL=3;BYDAY=2TU",
    starts: "2027-01-12T09:00:00",
    zone: "America/New_York",
    exclusions: ["2027-04-13T09:00:00"],
    additions: [],
  },
  initial: null,
  price: { amount: 12000, currency: "USD", per: "P3M" },
  starts_on: "2027-01-12",
  ends_on: null,
  horizon_days: 90,
  job_horizon_days: 28,
  arrival_window_seconds: null,
  status: "active",
  status_reason: null,
  paused_until: null,
  notes: "",
  version: 3,
  created_at: "2026-12-10T09:30:00Z",
  updated_at: "2026-12-10T09:30:00Z",
  deleted_at: null,
};

test("a change sends only what's different, so unchanged occurrences aren't made again", () => {
  const same = agreementBody(draft);
  assert.ok(same.ok);
  assert.deepEqual(agreementPatch(agreement, same.body), {});
  // A visit length left empty with the same service changes nothing.
  const own = agreementBody({ ...draft, duration_minutes: "" });
  assert.ok(own.ok);
  assert.deepEqual(agreementPatch(agreement, own.body), {});

  const changed = agreementBody({
    ...draft,
    notes: "Dog",
    ends_on: "2027-12-31",
    job_horizon_days: "14",
    arrival_window_minutes: "120",
  });
  assert.ok(changed.ok);
  assert.deepEqual(agreementPatch(agreement, changed.body), {
    ends_on: "2027-12-31",
    job_horizon_days: 14,
    arrival_window_seconds: 7200,
    notes: "Dog",
  });
  // A window cleared is null.
  assert.deepEqual(agreementPatch({ ...agreement, arrival_window_seconds: 7200 }, same.body), {
    arrival_window_seconds: null,
  });

  // Another customer goes with one of its places; another place alone; another service, or another length.
  const otherCustomer = "customer_01kc54x3swfmn9p7jcbnq7z2mw";
  const otherPlace = "place_01kc54x3swfmn9p7jcbnq7z2mw";
  const moved = agreementBody({ ...draft, customer_id: otherCustomer, place_id: otherPlace });
  assert.ok(moved.ok);
  assert.deepEqual(agreementPatch(agreement, moved.body), {
    customer: { id: otherCustomer },
    place_id: otherPlace,
  });
  const placed = agreementBody({ ...draft, place_id: otherPlace });
  assert.ok(placed.ok);
  assert.deepEqual(agreementPatch(agreement, placed.body), { place_id: otherPlace });
  const longer = agreementBody({ ...draft, duration_minutes: "60" });
  assert.ok(longer.ok);
  assert.deepEqual(agreementPatch(agreement, longer.body), { service: { id: service, duration_seconds: 3600 } });

  const later = agreementBody({ ...draft, first_time: "10:00", price: "130" });
  assert.ok(later.ok);
  const patch = agreementPatch({ ...agreement, ends_on: "2027-12-31" }, later.body);
  assert.deepEqual(patch.recurrence, {
    rule: "FREQ=MONTHLY;INTERVAL=3;BYDAY=2TU",
    starts: "2027-01-12T10:00:00",
    zone: "America/New_York",
    exclusions: ["2027-04-13T09:00:00"],
    additions: [],
  });
  assert.deepEqual(patch.price, { amount: 13000, currency: "USD", per: "P3M" });
  assert.equal(patch.ends_on, null);
});
