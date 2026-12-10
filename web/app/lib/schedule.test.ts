import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type Booking,
  bookingBand,
  bookingFieldsOf,
  bookingsPath,
  bookingsQuery,
  bookingTimes,
  bookingTitle,
  boardHours,
  type Calendar,
  calendarSummary,
  dateParam,
  defaultWeek,
  formatHours,
  hoursOn,
  movePatch,
  newBookingBody,
  newResourceBody,
  openBands,
  openBandsIn,
  type Resource,
  resourceFields,
  resourceFieldsOf,
  resourcePatch,
  resourcesPath,
  resourcesQuery,
  sameCalendar,
  snapMinutes,
  weekdayKey,
  weekdayLabel,
  weekFields,
  weeklyOf,
  withClosedDate,
  withoutException,
} from "./schedule.ts";

// Intl may put a narrow no-break space before AM and PM: compared with a plain one.
const plain = (s: string) => s.replace(/[  ]/g, " ");

const nineToFive = [{ from: "08:00", to: "17:00" }];

const calendar: Calendar = {
  zone: "America/Denver",
  weekly: { mon: nineToFive, tue: nineToFive, wed: nineToFive, thu: nineToFive, fri: nineToFive, sat: [] },
  exceptions: [{ on: "2026-12-24", hours: [], reason: "Christmas Eve" }],
};

const resource: Resource = {
  id: "resource_01kc54x3swfmn9p7jcbnq7z2mv",
  name: "Morgan Hale",
  user_id: "user_01kc54x3swfmn9p7jcbnq7z2mv",
  calendar,
  active: true,
  version: 2,
  created_at: "2026-12-08T09:30:00Z",
  updated_at: "2026-12-08T09:30:00Z",
};

const booking: Booking = {
  id: "booking_01kc54x3swfmn9p7jcbnq7z2mv",
  resource_id: resource.id,
  start_at: { local: "2027-01-05T09:00:00", zone: "America/Denver" },
  end_at: { local: "2027-01-05T10:30:00", zone: "America/Denver" },
  period: { start_at: "2027-01-05T16:00:00Z", end_at: "2027-01-05T17:30:00Z" },
  duration: 5400,
  title: "Furnace tune-up",
  subject: null,
  version: 1,
  created_at: "2026-12-08T09:30:00Z",
  updated_at: "2026-12-08T09:30:00Z",
};

test("paths and queries are the API's, each parameter only when it's there", () => {
  assert.equal(resourcesPath("workspace_1"), "/workspaces/workspace_1/resources");
  assert.equal(resourcesPath("workspace_1", "resource_2"), "/workspaces/workspace_1/resources/resource_2");
  assert.equal(bookingsPath("workspace_1", "booking_2"), "/workspaces/workspace_1/bookings/booking_2");
  assert.equal(resourcesQuery({}), "");
  assert.equal(resourcesQuery({ active: true, limit: 100 }, "abc"), "?active=true&limit=100&cursor=abc");
  assert.equal(
    bookingsQuery({ from: "2027-01-05T07:00:00Z", to: "2027-01-06T07:00:00Z" }),
    "?from=2027-01-05T07%3A00%3A00Z&to=2027-01-06T07%3A00%3A00Z&limit=100",
  );
});

test("a board's date is one that exists, or none", () => {
  assert.equal(dateParam("2027-01-05"), "2027-01-05");
  assert.equal(dateParam("2027-02-30"), undefined);
  assert.equal(dateParam(["2027-01-05"]), undefined);
  assert.equal(dateParam(undefined), undefined);
});

test("a weekday is named and keyed", () => {
  assert.equal(weekdayLabel("mon"), "Mon");
  assert.equal(weekdayLabel("thu", "long"), "Thursday");
  assert.equal(weekdayKey("2027-01-05"), "tue");
  assert.equal(weekdayKey("2027-01-03"), "sun");
});

test("a date's hours are its exception's, or its weekday's", () => {
  assert.deepEqual(hoursOn(calendar, "2027-01-05"), nineToFive);
  assert.deepEqual(hoursOn(calendar, "2027-01-03"), []);
  assert.deepEqual(hoursOn(calendar, "2026-12-24"), []);
});

test("open bands are minutes into the day, overnight hours spilling into the next morning", () => {
  assert.deepEqual(openBands(calendar, "2027-01-05"), [{ start: 480, end: 1020 }]);
  assert.deepEqual(openBands(calendar, "2026-12-24"), []);
  const nights: Calendar = {
    zone: "UTC",
    weekly: { mon: [{ from: "22:00", to: "06:00" }], tue: [{ from: "12:00", to: "24:00" }] },
    exceptions: [],
  };
  // Monday 2027-01-04 runs into Tuesday's morning.
  assert.deepEqual(openBands(nights, "2027-01-04"), [{ start: 1320, end: 1440 }]);
  assert.deepEqual(openBands(nights, "2027-01-05"), [
    { start: 0, end: 360 },
    { start: 720, end: 1440 },
  ]);
  const split: Calendar = {
    zone: "UTC",
    weekly: {
      wed: [
        { from: "13:00", to: "17:00" },
        { from: "08:00", to: "13:00" },
      ],
    },
    exceptions: [],
  };
  assert.deepEqual(openBands(split, "2027-01-06"), [{ start: 480, end: 1020 }]);
});

test("open bands on a board in another zone move with the clock", () => {
  assert.deepEqual(openBandsIn(calendar, "2027-01-05", "America/Denver"), [{ start: 480, end: 1020 }]);
  // Denver's 8:00 to 17:00 is New York's 10:00 to 19:00.
  assert.deepEqual(openBandsIn(calendar, "2027-01-05", "America/New_York"), [{ start: 600, end: 1140 }]);
});

test("a booking is placed on a board's day in its zone, or not at all", () => {
  assert.deepEqual(bookingBand(booking, "2027-01-05", "America/Denver"), { start: 540, end: 630 });
  assert.deepEqual(bookingBand(booking, "2027-01-05", "America/New_York"), { start: 660, end: 750 });
  assert.equal(bookingBand(booking, "2027-01-06", "America/Denver"), undefined);
  const late = { ...booking, end_at: { local: "2027-01-06T01:00:00", zone: "America/Denver" } };
  assert.deepEqual(bookingBand(late, "2027-01-06", "America/Denver"), { start: -900, end: 60 });
});

test("a board shows 6:00 to 20:00, widened to what's on it", () => {
  assert.deepEqual(boardHours([]), { first: 6, last: 20 });
  assert.deepEqual(boardHours([{ start: 480, end: 1020 }]), { first: 6, last: 20 });
  assert.deepEqual(
    boardHours([
      { start: 330, end: 400 },
      { start: 1200, end: 1230 },
    ]),
    { first: 5, last: 21 },
  );
  assert.deepEqual(boardHours([{ start: -900, end: 1600 }]), { first: 0, last: 24 });
});

test("minutes snap to the nearest quarter hour", () => {
  assert.equal(snapMinutes(547), 540);
  assert.equal(snapMinutes(548), 555);
  assert.equal(snapMinutes(61, 30), 60);
});

test("a calendar reads as its week in a line", () => {
  assert.equal(formatHours({ from: "08:00", to: "17:00" }), "8:00–17:00");
  assert.equal(calendarSummary(calendar), "Mon–Fri 8:00–17:00");
  assert.equal(
    calendarSummary({
      zone: "UTC",
      weekly: {
        mon: nineToFive,
        tue: nineToFive,
        sat: [{ from: "09:00", to: "12:00" }],
        sun: [{ from: "09:00", to: "12:00" }],
      },
      exceptions: [],
    }),
    "Mon, Tue 8:00–17:00 · Sat, Sun 9:00–12:00",
  );
  assert.equal(
    calendarSummary({
      zone: "UTC",
      weekly: {
        wed: [
          { from: "08:00", to: "12:00" },
          { from: "13:00", to: "17:00" },
        ],
      },
      exceptions: [],
    }),
    "Wed 8:00–12:00, 13:00–17:00",
  );
  assert.equal(calendarSummary({ zone: "UTC", weekly: {}, exceptions: [] }), "Closed every day");
});

test("a week's form keeps a day's extra hours, and writes the day's end as 24:00", () => {
  const week = weekFields({
    mon: [
      { from: "08:00", to: "12:00" },
      { from: "13:00", to: "17:00" },
    ],
    tue: [{ from: "18:00", to: "24:00" }],
  });
  assert.deepEqual(week.mon, { open: true, from: "08:00", to: "12:00", extra: [{ from: "13:00", to: "17:00" }] });
  assert.deepEqual(week.tue, { open: true, from: "18:00", to: "00:00", extra: [] });
  assert.equal(week.sun.open, false);
  const back = weeklyOf(week);
  assert.ok("weekly" in back);
  assert.deepEqual(back.weekly.mon, [
    { from: "08:00", to: "12:00" },
    { from: "13:00", to: "17:00" },
  ]);
  assert.deepEqual(back.weekly.tue, [{ from: "18:00", to: "24:00" }]);
  assert.deepEqual(back.weekly.sun, []);
});

test("a week's form refuses a day that opens and closes at once, or has no hours", () => {
  const week = defaultWeek();
  assert.equal(week.mon.open, true);
  assert.equal(week.sat.open, false);
  week.mon = { open: true, from: "09:00", to: "09:00", extra: [] };
  week.tue = { open: true, from: "", to: "17:00", extra: [] };
  week.wed = { open: true, from: "00:00", to: "00:00", extra: [] };
  const out = weeklyOf(week);
  assert.ok("errors" in out);
  assert.deepEqual(Object.keys(out.errors).sort(), [
    "calendar.weekly.mon",
    "calendar.weekly.tue",
    "calendar.weekly.wed",
  ]);
});

test("calendars that mean the same compare equal", () => {
  assert.equal(sameCalendar(calendar, { ...calendar, weekly: { ...calendar.weekly, sun: [] } }), true);
  assert.equal(
    sameCalendar(
      { zone: "UTC", weekly: { mon: [{ from: "08:00", to: "24:00" }] }, exceptions: [] },
      { zone: "UTC", weekly: { mon: [{ from: "08:00", to: "00:00" }] }, exceptions: [] },
    ),
    true,
  );
  assert.equal(sameCalendar(calendar, { ...calendar, zone: "UTC" }), false);
});

test("a new resource's body is its name, member and calendar, or what's wrong first", () => {
  const form = new Map<string, string>([
    ["name", "  "],
    ["user_id", resource.user_id!],
    ["zone", "America/Denver"],
    ["mon_open", "on"],
    ["mon_from", "08:00"],
    ["mon_to", "17:00"],
  ]);
  const fields = resourceFieldsOf(form);
  assert.equal(fields.week.mon.open, true);
  assert.equal(fields.week.tue.open, false);
  assert.deepEqual(newResourceBody(fields, "Morgan Hale"), {
    body: {
      name: "Morgan Hale",
      user_id: resource.user_id,
      calendar: {
        zone: "America/Denver",
        weekly: { sun: [], mon: nineToFive, tue: [], wed: [], thu: [], fri: [], sat: [] },
        exceptions: [],
      },
    },
  });
  const equipment = newResourceBody({ ...fields, user_id: "", name: "Lift 2" });
  assert.ok("body" in equipment);
  assert.equal(equipment.body.name, "Lift 2");
  assert.equal("user_id" in equipment.body, false);
  assert.deepEqual(newResourceBody({ ...fields, user_id: "", zone: "Mars/Olympus" }), {
    errors: { name: "Enter a name, or choose a member.", "calendar.zone": "Choose a time zone." },
  });
});

test("a resource's patch is what changed, its calendar whole with its exceptions", () => {
  const fields = resourceFields(resource);
  assert.deepEqual(resourcePatch(resource, fields), { patch: {} });
  assert.deepEqual(resourcePatch(resource, { ...fields, name: "Morgan H.", user_id: "" }), {
    patch: { name: "Morgan H.", user_id: null },
  });
  const later = resourcePatch(resource, { ...fields, week: { ...fields.week, sat: { ...fields.week.mon } } });
  assert.ok("patch" in later);
  const sent = later.patch.calendar as Calendar;
  assert.deepEqual(sent.weekly.sat, nineToFive);
  assert.deepEqual(sent.exceptions, calendar.exceptions);
  assert.ok("errors" in resourcePatch(resource, { ...fields, name: "" }));
});

test("a date is closed once, and opened again", () => {
  const closed = withClosedDate(calendar, "2026-12-31", " New Year's Eve ");
  assert.ok("calendar" in closed);
  assert.deepEqual(
    closed.calendar.exceptions.map((e) => [e.on, e.reason]),
    [
      ["2026-12-24", "Christmas Eve"],
      ["2026-12-31", "New Year's Eve"],
    ],
  );
  assert.ok("errors" in withClosedDate(calendar, "2026-12-24", ""));
  assert.ok("errors" in withClosedDate(calendar, "someday", ""));
  const plainClose = withClosedDate(calendar, "2027-01-01", "");
  assert.ok("calendar" in plainClose);
  assert.deepEqual(plainClose.calendar.exceptions.at(-1), { on: "2027-01-01", hours: [] });
  assert.deepEqual(withoutException(calendar, "2026-12-24").exceptions, []);
});

test("a booking's body is local in the board's zone, its length in seconds", () => {
  const form = new Map([
    ["resource_id", resource.id],
    ["start", "2027-01-05T09:00"],
    ["duration", "90"],
    ["title", " Tune-up "],
  ]);
  assert.deepEqual(newBookingBody(bookingFieldsOf(form), "America/Denver"), {
    body: {
      resource_id: resource.id,
      start_at: { local: "2027-01-05T09:00:00", zone: "America/Denver" },
      duration: 5400,
      title: "Tune-up",
    },
  });
  const blank = newBookingBody({ resource_id: "", start: "soon", duration: "0", title: "" }, "UTC");
  assert.ok("errors" in blank);
  assert.deepEqual(Object.keys(blank.errors).sort(), ["duration", "resource_id", "start_at"]);
});

test("a move sends only what changed, its start in the booking's own zone", () => {
  assert.deepEqual(movePatch(booking, { resource_id: booking.resource_id, start: "2027-01-05T09:00" }), { patch: {} });
  assert.deepEqual(movePatch(booking, { resource_id: "resource_other", start: "2027-01-07T14:15" }), {
    patch: { resource_id: "resource_other", start_at: { local: "2027-01-07T14:15:00", zone: "America/Denver" } },
  });
  assert.ok("errors" in movePatch(booking, { resource_id: "", start: "" }));
});

test("a booking reads as its times and title", () => {
  assert.equal(plain(bookingTimes(booking, "en-US")), "9:00 AM – 10:30 AM");
  const late = { ...booking, end_at: { local: "2027-01-06T01:00:00", zone: "America/Denver" } };
  assert.equal(plain(bookingTimes(late, "en-US")), "9:00 AM – 1:00 AM (+1 d)");
  assert.equal(bookingTitle(booking), "Furnace tune-up");
  assert.equal(bookingTitle({ ...booking, title: "" }), "Booked");
});
