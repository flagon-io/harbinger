import assert from "node:assert/strict";
import { test } from "node:test";

import {
  addDays,
  addMinutes,
  atMinutes,
  boardZoneLabel,
  convertLocal,
  dayRange,
  formatDate,
  formatMinutes,
  formatTime,
  hhmm,
  instantOf,
  isDate,
  isoInstant,
  isZone,
  localAt,
  localParts,
  minutesOf,
  minutesOfDay,
  todayIn,
  weekdayOf,
  zoneName,
} from "./zoned.ts";

test("a zone is named as people read it, and a board says whose it is", () => {
  assert.equal(zoneName("America/New_York"), "America/New York");
  assert.equal(boardZoneLabel("America/New_York", "Ana Ruiz"), "Times in America/New York, Ana Ruiz's time zone");
  assert.equal(boardZoneLabel("UTC"), "Times in UTC");
});

// Intl may put a narrow no-break space before AM and PM: compared with a plain one.
const plain = (s: string) => s.replace(/[  ]/g, " ");

test("a local time's parts are integers, and a date alone is its midnight", () => {
  assert.deepEqual(localParts("2027-01-05T09:30:15"), {
    year: 2027,
    month: 1,
    day: 5,
    hour: 9,
    minute: 30,
    second: 15,
  });
  assert.deepEqual(localParts("2027-01-05T09:30"), { year: 2027, month: 1, day: 5, hour: 9, minute: 30, second: 0 });
  assert.deepEqual(localParts("2027-01-05"), { year: 2027, month: 1, day: 5, hour: 0, minute: 0, second: 0 });
  assert.throws(() => localParts("tomorrow"), RangeError);
});

test("a date is one that exists", () => {
  assert.equal(isDate("2027-01-05"), true);
  assert.equal(isDate("2028-02-29"), true);
  assert.equal(isDate("2027-02-29"), false);
  assert.equal(isDate("2027-13-01"), false);
  assert.equal(isDate("2027-1-5"), false);
  assert.equal(isDate(""), false);
});

test("minutes and days are added on the wall clock, across days, months and years", () => {
  assert.equal(addMinutes("2027-01-05T09:00:00", 90), "2027-01-05T10:30:00");
  assert.equal(addMinutes("2027-01-05T23:30:00", 45), "2027-01-06T00:15:00");
  assert.equal(addMinutes("2027-01-01T00:10:00", -20), "2026-12-31T23:50:00");
  assert.equal(addDays("2027-02-28", 1), "2027-03-01");
  assert.equal(addDays("2027-01-01", -1), "2026-12-31");
  // A day is 24 hours of wall time, whatever the clocks do that night.
  assert.equal(addMinutes("2027-03-14T00:00:00", 1440), "2027-03-15T00:00:00");
});

test("a time of day is minutes into it, and back", () => {
  assert.equal(minutesOfDay("2027-01-05T09:30:00"), 570);
  assert.equal(minutesOfDay("2027-01-05T00:00:00"), 0);
  assert.equal(atMinutes("2027-01-05", 570), "2027-01-05T09:30:00");
  assert.equal(hhmm(570), "09:30");
  assert.equal(hhmm(1440), "24:00");
  assert.equal(minutesOf("09:30"), 570);
  assert.equal(minutesOf("24:00"), 1440);
  assert.equal(minutesOf("24:30"), undefined);
  assert.equal(minutesOf("9:30"), undefined);
  assert.equal(minutesOf("09:75"), undefined);
});

test("a date's weekday is 0 for Sunday", () => {
  assert.equal(weekdayOf("2027-01-03"), 0);
  assert.equal(weekdayOf("2027-01-05"), 2);
  assert.equal(weekdayOf("2027-01-09"), 6);
});

test("a local time is the instant it is in its zone, and an instant its local time", () => {
  assert.equal(isoInstant(instantOf("2027-01-05T09:00:00", "America/Denver")), "2027-01-05T16:00:00Z");
  assert.equal(isoInstant(instantOf("2027-07-05T09:00:00", "America/Denver")), "2027-07-05T15:00:00Z");
  assert.equal(isoInstant(instantOf("2027-07-05T09:00:00", "Asia/Kolkata")), "2027-07-05T03:30:00Z");
  assert.equal(isoInstant(instantOf("2027-07-05T09:00:00", "UTC")), "2027-07-05T09:00:00Z");
  assert.equal(localAt(Date.parse("2027-01-05T16:00:00Z"), "America/Denver"), "2027-01-05T09:00:00");
  assert.equal(localAt(Date.parse("2027-01-05T16:00:00Z"), "Europe/Berlin"), "2027-01-05T17:00:00");
  assert.equal(convertLocal("2027-01-05T09:00:00", "America/Denver", "America/New_York"), "2027-01-05T11:00:00");
  assert.equal(convertLocal("2027-01-05T09:00:00", "UTC", "UTC"), "2027-01-05T09:00:00");
});

test("a time the clocks skip lands after the change, and one they repeat is the first", () => {
  // Denver springs forward at 2:00 on 2027-03-14, and falls back at 2:00 on 2027-11-07.
  assert.equal(isoInstant(instantOf("2027-03-14T02:30:00", "America/Denver")), "2027-03-14T09:30:00Z");
  assert.equal(localAt(instantOf("2027-03-14T02:30:00", "America/Denver"), "America/Denver"), "2027-03-14T03:30:00");
  assert.equal(isoInstant(instantOf("2027-11-07T01:30:00", "America/Denver")), "2027-11-07T07:30:00Z");
});

test("a day's range is its midnight to the next, 23 or 25 hours on a night the clocks change", () => {
  assert.deepEqual(dayRange("2027-01-05", "America/Denver"), {
    from: "2027-01-05T07:00:00Z",
    to: "2027-01-06T07:00:00Z",
  });
  assert.deepEqual(dayRange("2027-03-14", "America/Denver"), {
    from: "2027-03-14T07:00:00Z",
    to: "2027-03-15T06:00:00Z",
  });
  assert.deepEqual(dayRange("2027-11-07", "America/Denver"), {
    from: "2027-11-07T06:00:00Z",
    to: "2027-11-08T07:00:00Z",
  });
  assert.deepEqual(dayRange("2027-03-28", "Europe/London"), {
    from: "2027-03-28T00:00:00Z",
    to: "2027-03-28T23:00:00Z",
  });
  assert.deepEqual(dayRange("2027-01-05", "Asia/Kolkata"), {
    from: "2027-01-04T18:30:00Z",
    to: "2027-01-05T18:30:00Z",
  });
});

test("today is the zone's date", () => {
  const at = Date.parse("2027-01-06T03:00:00Z");
  assert.equal(todayIn("America/Denver", at), "2027-01-05");
  assert.equal(todayIn("Europe/Berlin", at), "2027-01-06");
});

test("a zone is one Intl knows", () => {
  assert.equal(isZone("America/Denver"), true);
  assert.equal(isZone("UTC"), true);
  assert.equal(isZone("Mars/Olympus"), false);
  assert.equal(isZone(""), false);
});

test("times and dates read in the reader's locale", () => {
  assert.equal(plain(formatTime("2027-01-05T09:00:00", "en-US")), "9:00 AM");
  assert.equal(plain(formatTime("2027-01-05T17:30:00", "en-US")), "5:30 PM");
  assert.equal(formatTime("2027-01-05T17:30:00", "en-GB"), "17:30");
  assert.equal(plain(formatMinutes(540, "en-US")), "9:00 AM");
  assert.equal(formatDate("2027-01-05", "en-US"), "Tuesday, January 5, 2027");
});
