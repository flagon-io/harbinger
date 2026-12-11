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
  dayBounds,
  dayIn,
  dayOrdinal,
  describeRule,
  durationLabel,
  formatClock,
  formatClockFrom,
  formatMoney,
  formatPrice,
  howOften,
  isDay,
  isZone,
  mapsHref,
  MAX_SIGNATURE,
  parseAmount,
  parseRule,
  recordedAt,
  sortStops,
  visitEventBody,
  visitOpen,
  visitStatusLabel,
  zonedInstant,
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

test("a day in a zone starts and ends at its own midnights, however long the day", () => {
  assert.deepEqual(dayBounds("2027-01-12", "America/New_York"), {
    from: "2027-01-12T05:00:00.000Z",
    until: "2027-01-13T05:00:00.000Z",
  });
  // The day the clocks go forward is 23 hours long; the day they go back, 25.
  assert.deepEqual(dayBounds("2027-03-14", "America/New_York"), {
    from: "2027-03-14T05:00:00.000Z",
    until: "2027-03-15T04:00:00.000Z",
  });
  assert.deepEqual(dayBounds("2027-11-07", "America/New_York"), {
    from: "2027-11-07T04:00:00.000Z",
    until: "2027-11-08T05:00:00.000Z",
  });
  assert.deepEqual(dayBounds("2027-06-01", "Asia/Kolkata"), {
    from: "2027-05-31T18:30:00.000Z",
    until: "2027-06-01T18:30:00.000Z",
  });
  // An hour that's skipped is the instant after the gap; one that's repeated, its first.
  assert.equal(
    new Date(zonedInstant("2027-03-14T02:30:00", "America/New_York")).toISOString(),
    "2027-03-14T07:30:00.000Z",
  );
  assert.equal(
    new Date(zonedInstant("2027-11-07T01:30:00", "America/New_York")).toISOString(),
    "2027-11-07T05:30:00.000Z",
  );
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
  assert.equal(formatClock("2027-01-12T09:00:00"), "9:00 AM");
  assert.equal(formatClock("2027-01-12T15:45:00"), "3:45 PM");
  const nine = { local: "2027-01-12T09:00:00", zone: "America/New_York" };
  assert.equal(formatClockFrom(nine, "America/New_York"), "9:00 AM");
  assert.equal(formatClockFrom(nine, "America/Denver"), "9:00 AM America/New York");
  assert.equal(durationLabel(2700), "45 min");
  assert.equal(durationLabel(3600), "1 h");
  assert.equal(durationLabel(5400), "1 h 30 min");
  assert.equal(agreementStatusLabel("paused"), "Paused");
  assert.equal(visitStatusLabel("in_progress"), "In progress");
  assert.equal(visitStatusLabel("someday"), "someday");
  assert.ok(visitOpen("scheduled") && visitOpen("in_progress"));
  assert.equal(visitOpen("completed"), false);
});

test("a day's stops go by route position, then by time", () => {
  const v = (id: string, route_position: number | null, scheduled_at: string) => ({ id, route_position, scheduled_at });
  const sorted = sortStops([
    v("d", null, "2027-01-12T13:00:00Z"),
    v("c", null, "2027-01-12T09:00:00Z"),
    v("b", 2, "2027-01-12T08:00:00Z"),
    v("a", 1, "2027-01-12T15:00:00Z"),
  ]);
  assert.deepEqual(
    sorted.map((s) => s.id),
    ["a", "b", "c", "d"],
  );
});

test("an address is written on a line, on an envelope, and opened in the device's maps app", () => {
  const a = { country: "US", lines: ["1418 Larkspur Lane"], locality: "Newark", region: "DE", postal_code: "19711" };
  assert.equal(addressLine(a), "1418 Larkspur Lane, Newark, DE 19711");
  assert.deepEqual(addressLines(a), ["1418 Larkspur Lane", "Newark, DE 19711", "United States"]);
  assert.equal(
    addressLine({ country: "FR", lines: ["10 Rue de Rivoli"], locality: "Paris" }),
    "10 Rue de Rivoli, Paris",
  );
  assert.equal(mapsHref(a, null), "geo:0,0?q=1418%20Larkspur%20Lane%2C%20Newark%2C%20DE%2019711%2C%20United%20States");
  assert.equal(mapsHref(a, { latitude: 39.68, longitude: -75.75 }), "geo:39.68,-75.75?q=39.68%2C-75.75");
  assert.equal(mapsHref(a, { latitude: 39.68, longitude: -75.75 }, true), "maps:?ll=39.68,-75.75&q=39.68%2C-75.75");
  assert.ok(mapsHref(a, null, true).startsWith("maps:?q=1418"));
});

const draft: AgreementDraft = {
  id: "agreement_01kc54x3swfmn9p7jcbnq7z2mv",
  customer_name: " Dana Whitfield ",
  country: "US",
  lines: ["1418 Larkspur Lane", " "],
  locality: "Newark",
  region: "DE",
  postal_code: "",
  latitude: "",
  longitude: "",
  service_name: "Quarterly exterior service",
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
  notes: "",
};

test("a draft makes the body the API takes, leaving out what wasn't given", () => {
  const res = agreementBody(draft);
  assert.ok(res.ok);
  assert.deepEqual(res.body, {
    id: "agreement_01kc54x3swfmn9p7jcbnq7z2mv",
    customer: { name: "Dana Whitfield" },
    address: { country: "US", lines: ["1418 Larkspur Lane"], locality: "Newark", region: "DE", postal_code: undefined },
    service: { name: "Quarterly exterior service", duration_seconds: 2700 },
    recurrence: {
      rule: "FREQ=MONTHLY;INTERVAL=3;BYDAY=2TU",
      starts: "2027-01-12T09:00:00",
      zone: "America/New_York",
      exclusions: [],
      additions: [],
    },
    price: { amount: 12000, currency: "USD", per: "P3M" },
  });
  assert.equal(
    JSON.stringify(res.body.address),
    '{"country":"US","lines":["1418 Larkspur Lane"],"locality":"Newark","region":"DE"}',
  );

  const full = agreementBody({
    ...draft,
    customer_id: "customer_01kc54x3swfmn9p7jcbnq7z2mv",
    latitude: "39.68",
    longitude: "-75.75",
    initial: true,
    initial_day: "2027-01-05",
    initial_time: "08:30",
    initial_price: "250",
    starts_on: "2027-01-01",
    ends_on: "2027-12-31",
    notes: " Gate code with the customer. ",
  });
  assert.ok(full.ok);
  assert.deepEqual(full.body.customer, { id: "customer_01kc54x3swfmn9p7jcbnq7z2mv", name: "Dana Whitfield" });
  assert.deepEqual(full.body.point, { latitude: 39.68, longitude: -75.75 });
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
    customer_name: "",
    lines: [""],
    duration_minutes: "0",
    repeat: { kind: "weekly", interval: 1, weekdays: [], months: [] },
    zone: "Nowhere/Special",
    price: "12.345",
    latitude: "95",
    longitude: "1",
    ends_on: "2026-01-01",
  });
  assert.equal(res.ok, false);
  assert.deepEqual(Object.keys(res.ok ? {} : res.errors).sort(), [
    "address.lines",
    "customer.name",
    "ends_on",
    "point.latitude",
    "price.amount",
    "recurrence",
    "recurrence.zone",
    "service.duration_seconds",
  ]);
});

const agreement: Agreement = {
  id: "agreement_01kc54x3swfmn9p7jcbnq7z2mv",
  customer: { id: null, name: "Dana Whitfield" },
  place_id: null,
  address: { country: "US", lines: ["1418 Larkspur Lane"], locality: "Newark", region: "DE" },
  point: null,
  service: { name: "Quarterly exterior service", duration_seconds: 2700 },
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
  status: "active",
  status_reason: null,
  paused_until: null,
  notes: "",
  version: 3,
  created_at: "2026-12-10T09:30:00Z",
  updated_at: "2026-12-10T09:30:00Z",
  deleted_at: null,
};

test("a change sends only what's different, so unchanged visits aren't made again", () => {
  const same = agreementBody(draft);
  assert.ok(same.ok);
  assert.deepEqual(agreementPatch(agreement, same.body), {});

  const changed = agreementBody({ ...draft, customer_name: "Dana W.", notes: "Dog", ends_on: "2027-12-31" });
  assert.ok(changed.ok);
  assert.deepEqual(agreementPatch(agreement, changed.body), {
    customer: { name: "Dana W." },
    ends_on: "2027-12-31",
    notes: "Dog",
  });

  const moved = agreementBody({ ...draft, first_time: "10:00", price: "130" });
  assert.ok(moved.ok);
  const patch = agreementPatch({ ...agreement, ends_on: "2027-12-31" }, moved.body);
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

test("what's recorded at a visit carries the device's time and, when it can tell, where it was", () => {
  const at = new Date("2027-01-12T14:50:00Z");
  assert.deepEqual(recordedAt(at), { at: "2027-01-12T14:50:00.000Z" });
  assert.deepEqual(recordedAt(at, { coords: { latitude: 39.68, longitude: -75.75, accuracy: 12.34 } }), {
    at: "2027-01-12T14:50:00.000Z",
    point: { latitude: 39.68, longitude: -75.75 },
    accuracy_meters: 12.3,
  });
  const recorded = recordedAt(at);
  const id = "visitevent_01kc54x3swfmn9p7jcbnq7z2mv";
  assert.deepEqual(visitEventBody({ id, kind: "started", recorded }), {
    ok: true,
    body: { id, kind: "started", recorded },
  });
  assert.deepEqual(visitEventBody({ id, kind: "skipped", recorded, note: " " }), {
    ok: false,
    field: "note",
    message: "Say why it's skipped.",
  });
  const png = "data:image/png;base64,iVBORw0KGgo=";
  assert.deepEqual(
    visitEventBody({ id, kind: "completed", recorded, note: "Done", signedBy: " Dana ", signature: png }),
    { ok: true, body: { id, kind: "completed", recorded, note: "Done", signed_by: "Dana", signature: png } },
  );
  assert.equal(visitEventBody({ id, kind: "completed", recorded, signature: png }).ok, false);
  assert.equal(visitEventBody({ id, kind: "note", recorded, note: "x", signature: png }).ok, false);
  assert.equal(
    visitEventBody({ id, kind: "completed", recorded, signedBy: "D", signature: "data:image/jpeg;base64,x" }).ok,
    false,
  );
  const huge = png + "A".repeat(MAX_SIGNATURE);
  assert.equal(visitEventBody({ id, kind: "completed", recorded, signedBy: "D", signature: huge }).ok, false);
});
