// A workspace's schedule: the resources it books (members who do the work, equipment, rooms), each with its working
// calendar, and the bookings on them, as the app shows them, lays them on a day's board and writes changes to them.
// Kept free of Next.js so node --test runs it as it is. The API checks everything (services/scheduling); the app only
// says what it would refuse before asking. Local times are strings in their zone, and their math is lib/zoned.ts's.

import { formatDuration } from "./catalog.ts";
import {
  addDays,
  convertLocal,
  formatTime,
  hhmm,
  isDate,
  isZone,
  localParts,
  minutesBetween,
  minutesOf,
  weekdayOf,
} from "./zoned.ts";

export { formatDuration };

/** The weekdays as the API keys a calendar's week, Sunday first, as Date counts them. */
export const WEEKDAYS = ["sun", "mon", "tue", "wed", "thu", "fri", "sat"] as const;

export type Weekday = (typeof WEEKDAYS)[number];

/** The weekdays as a week is read and edited: Monday first. */
export const WEEK = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"] as const satisfies readonly Weekday[];

/** Some hours of a day, local, as HH:MM: a to before from runs past midnight, and 24:00 is the day's end. */
export type Hours = { from: string; to: string };

/** A date with other hours than its weekday's: none to close it. */
export type CalendarException = { on: string; hours: Hours[]; reason?: string };

/** When a resource is open: weekly local hours in its zone, a day left out or empty closed, and dates otherwise. */
export type Calendar = {
  zone: string;
  weekly: Partial<Record<Weekday, Hours[]>>;
  exceptions: CalendarException[];
};

/** Something the workspace books: a member who does the work, or equipment or a room. */
export type Resource = {
  id: string;
  name: string;
  /** the member it is, for a person; null for equipment or a room */
  user_id: string | null;
  calendar: Calendar;
  /** whether it can be booked: an inactive one keeps its bookings, but isn't offered */
  active: boolean;
  /** how many times it's been written: sent back in If-Match, so a change made since isn't lost unseen */
  version: number;
  created_at: string;
  updated_at: string;
};

/** A local time and the IANA zone it's in, as the API writes one. */
export type LocalTime = { local: string; zone: string };

/** A booking of a resource, from its start to its end (the first moment after it), local in one zone. */
export type Booking = {
  id: string;
  resource_id: string;
  start_at: LocalTime;
  end_at: LocalTime;
  /** the instants it runs between, in UTC */
  period: { start_at: string; end_at: string };
  /** how long it is, in whole seconds */
  duration: number;
  title: string;
  /** what it's for in another app (a job), or null */
  subject: { object: string; id: string } | null;
  version: number;
  created_at: string;
  updated_at: string;
};

/** What a booking or a move is answered when it would overlap another of its resource's (409); the API's why follows. */
export const BOOKED = "That time's already booked";

/** The longest a booking may be, in minutes: 14 days, the API's limit. */
export const MAX_BOOKING_MINUTES = 14 * 24 * 60;

/** A weekday's name, short ("Mon") or long ("Monday"). */
export function weekdayLabel(day: Weekday, width: "short" | "long" = "short"): string {
  const names: Record<Weekday, string> = {
    sun: "Sunday",
    mon: "Monday",
    tue: "Tuesday",
    wed: "Wednesday",
    thu: "Thursday",
    fri: "Friday",
    sat: "Saturday",
  };
  return width === "long" ? names[day] : names[day].slice(0, 3);
}

/** The API's path for a workspace's resources, or one of them. */
export function resourcesPath(workspaceId: string, resourceId?: string): string {
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/resources`;
  return resourceId === undefined ? base : `${base}/${encodeURIComponent(resourceId)}`;
}

/** The API's path for a workspace's bookings, or one of them. */
export function bookingsPath(workspaceId: string, bookingId?: string): string {
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/bookings`;
  return bookingId === undefined ? base : `${base}/${encodeURIComponent(bookingId)}`;
}

/** A query string from its parameters, each only when it's there: "" for none. */
function queryOf(params: Record<string, string | undefined>): string {
  const q = new URLSearchParams();
  for (const [name, value] of Object.entries(params)) {
    if (value !== undefined && value !== "") {
      q.set(name, value);
    }
  }
  const s = q.toString();
  return s === "" ? "" : `?${s}`;
}

/** The query listing resources: those that can be booked or not, a page's size and its cursor. */
export function resourcesQuery(filter: { active?: boolean; limit?: number }, cursor?: string): string {
  return queryOf({
    active: filter.active === undefined ? undefined : String(filter.active),
    limit: filter.limit === undefined ? undefined : String(filter.limit),
    cursor,
  });
}

/** The query listing bookings meeting a range of instants, the API's largest page at a time. */
export function bookingsQuery(range: { from: string; to: string }, cursor?: string): string {
  return queryOf({ from: range.from, to: range.to, limit: "100", cursor });
}

/** A board's date from a page's query (?date=YYYY-MM-DD): undefined for none, or one that isn't a date. */
export function dateParam(value: string | string[] | undefined): string | undefined {
  return typeof value === "string" && isDate(value) ? value : undefined;
}

/** A date's weekday, as a calendar's week keys it. */
export function weekdayKey(date: string): Weekday {
  return WEEKDAYS[weekdayOf(date)];
}

/** A calendar's hours on a date: its exception's, when it has one, or its weekday's. */
export function hoursOn(calendar: Calendar, date: string): Hours[] {
  const exception = calendar.exceptions.find((e) => e.on === date);
  return exception ? exception.hours : (calendar.weekly[weekdayKey(date)] ?? []);
}

/** A span of a day, in minutes from its midnight: start inclusive, end exclusive. */
export type Band = { start: number; end: number };

/** Some hours as a span of their day: one that runs past midnight ends at 1440, its morning the next day's. */
function bandOf(h: Hours): Band | undefined {
  const from = minutesOf(h.from);
  const to = minutesOf(h.to);
  if (from === undefined || to === undefined || from === to) {
    return undefined;
  }
  return { start: from, end: to > from ? to : 1440 };
}

/** Bands in order, those that touch or overlap made one. */
function merged(bands: Band[]): Band[] {
  const out: Band[] = [];
  for (const b of [...bands].sort((x, y) => x.start - y.start)) {
    const last = out.at(-1);
    if (last && b.start <= last.end) {
      last.end = Math.max(last.end, b.end);
    } else {
      out.push({ ...b });
    }
  }
  return out;
}

/**
 * When a calendar is open on a date, in minutes from its midnight in the calendar's zone: its hours that day, and the
 * morning of the day before's that run past midnight, merged.
 */
export function openBands(calendar: Calendar, date: string): Band[] {
  const today = hoursOn(calendar, date).flatMap((h) => bandOf(h) ?? []);
  const spill = hoursOn(calendar, addDays(date, -1)).flatMap((h) => {
    const from = minutesOf(h.from);
    const to = minutesOf(h.to);
    return from !== undefined && to !== undefined && to < from && to > 0 ? [{ start: 0, end: to }] : [];
  });
  return merged([...spill, ...today]);
}

/**
 * A calendar's open bands on a date, on a board in another zone: each edge moved to the board's local time, as
 * minutes from the board's date's midnight, clipped to the day.
 */
export function openBandsIn(calendar: Calendar, date: string, zone: string): Band[] {
  if (calendar.zone === zone || !isZone(calendar.zone)) {
    return openBands(calendar, date);
  }
  // Its own day, and those either side, can each reach into the board's day.
  const bands = [-1, 0, 1].flatMap((d) => {
    const day = addDays(date, d);
    return openBands(calendar, day).map((b) => ({
      start: minutesBetween(date, convertLocal(atDayMinutes(day, b.start), calendar.zone, zone)),
      end: minutesBetween(date, convertLocal(atDayMinutes(day, b.end), calendar.zone, zone)),
    }));
  });
  return merged(
    bands.map((b) => ({ start: Math.max(0, b.start), end: Math.min(1440, b.end) })).filter((b) => b.end > b.start),
  );
}

/** A local time on day at minutes from its midnight: 1440 is the next day's. */
function atDayMinutes(day: string, minutes: number): string {
  return `${addDays(day, Math.floor(minutes / 1440))}T${hhmm(minutes % 1440)}:00`;
}

/**
 * A booking on a board's date in its zone: when it starts and ends, in minutes from the date's midnight (before 0 or
 * past 1440 where it reaches into another day), or undefined when it isn't on that day at all.
 */
export function bookingBand(booking: Booking, date: string, zone: string): Band | undefined {
  const start = minutesBetween(date, convertLocal(booking.start_at.local, booking.start_at.zone, zone));
  const end = minutesBetween(date, convertLocal(booking.end_at.local, booking.end_at.zone, zone));
  return end > 0 && start < 1440 ? { start, end } : undefined;
}

/**
 * The hours a board shows: 6:00 to 20:00, widened to the whole hours anything on it reaches, within the day.
 */
export function boardHours(bands: readonly Band[], first = 6, last = 20): { first: number; last: number } {
  let lo = first * 60;
  let hi = last * 60;
  for (const b of bands) {
    lo = Math.min(lo, Math.max(0, b.start));
    hi = Math.max(hi, Math.min(1440, b.end));
  }
  return { first: Math.floor(lo / 60), last: Math.ceil(hi / 60) };
}

/** A number of minutes rounded to the nearest step: 15 by default. */
export function snapMinutes(minutes: number, step = 15): number {
  return Math.round(minutes / step) * step;
}

/** Hours as a calendar's summary writes them: "8:00–17:00". */
export function formatHours(h: Hours): string {
  const short = (s: string) => s.replace(/^0(\d)/, "$1");
  return `${short(h.from)}–${short(h.to)}`;
}

/** A day's hours, every interval: "8:00–12:00, 13:00–17:00". */
function dayHours(hours: readonly Hours[]): string {
  return hours.map(formatHours).join(", ");
}

/**
 * A calendar's week in a line, Monday first, days in a row with the same hours together: "Mon–Fri 8:00–17:00 ·
 * Sat 9:00–12:00". Closed days are left out; a week closed throughout is "Closed every day".
 */
export function calendarSummary(calendar: Calendar): string {
  const groups: { days: Weekday[]; hours: string }[] = [];
  for (const day of WEEK) {
    const hours = calendar.weekly[day] ?? [];
    const text = hours.length > 0 ? dayHours(hours) : "";
    const last = groups.at(-1);
    if (last && last.hours === text) {
      last.days.push(day);
    } else {
      groups.push({ days: [day], hours: text });
    }
  }
  const open = groups.filter((g) => g.hours !== "");
  if (open.length === 0) {
    return "Closed every day";
  }
  return open
    .map((g) => {
      const first = weekdayLabel(g.days[0]);
      const last = weekdayLabel(g.days[g.days.length - 1]);
      const days = g.days.length === 1 ? first : g.days.length === 2 ? `${first}, ${last}` : `${first}–${last}`;
      return `${days} ${g.hours}`;
    })
    .join(" · ");
}

/** One day of a week's form: whether it's open, its first interval's hours, and any more it had, kept as they are. */
export type DayFields = { open: boolean; from: string; to: string; extra: Hours[] };

export type WeekFields = Record<Weekday, DayFields>;

/** A day open 8:00 to 17:00, as a new resource's weekdays are. */
const workday: DayFields = { open: true, from: "08:00", to: "17:00", extra: [] };

/** A new resource's week: Monday to Friday, 8:00 to 17:00. */
export function defaultWeek(): WeekFields {
  return Object.fromEntries(
    WEEKDAYS.map((d) => [d, d === "sat" || d === "sun" ? { ...workday, open: false, extra: [] } : { ...workday }]),
  ) as WeekFields;
}

/** A time input's value for HH:MM: 24:00, which it can't show, as 00:00, the same end of the day. */
function inputTime(value: string): string {
  return value === "24:00" ? "00:00" : value;
}

/** A calendar's week as its form starts: each day's first interval in its fields, the rest kept. */
export function weekFields(weekly: Calendar["weekly"]): WeekFields {
  return Object.fromEntries(
    WEEKDAYS.map((d) => {
      const [first, ...extra] = weekly[d] ?? [];
      return [
        d,
        first
          ? { open: true, from: first.from, to: inputTime(first.to), extra }
          : { open: false, from: workday.from, to: workday.to, extra: [] },
      ];
    }),
  ) as WeekFields;
}

/** What's wrong with a form's fields before asking the API, by the API's field names. */
export type FieldErrors = Record<string, string>;

/**
 * A week's form as the API's weekly hours: a closed day empty, an open one its hours then any more it had. An end of
 * 00:00 is the day's end (24:00). Or what's wrong, on the day's field.
 */
export function weeklyOf(week: WeekFields): { weekly: Record<Weekday, Hours[]> } | { errors: FieldErrors } {
  const weekly = {} as Record<Weekday, Hours[]>;
  const errors: FieldErrors = {};
  for (const d of WEEKDAYS) {
    const day = week[d];
    if (!day.open) {
      weekly[d] = [];
      continue;
    }
    const from = minutesOf(day.from);
    const to = minutesOf(day.to);
    if (from === undefined || from === 1440 || to === undefined) {
      errors[`calendar.weekly.${d}`] = "Enter when it opens and closes, as 08:00 and 17:00.";
      continue;
    }
    if (from === to % 1440) {
      errors[`calendar.weekly.${d}`] = "It opens and closes at the same time: close the day instead.";
      continue;
    }
    weekly[d] = [{ from: day.from, to: to === 0 ? "24:00" : day.to }, ...day.extra];
  }
  return Object.keys(errors).length > 0 ? { errors } : { weekly };
}

/** A calendar written the same way every time, so two that mean the same compare equal. */
function canonical(calendar: Calendar): string {
  const end = (to: string) => (to === "00:00" ? "24:00" : to);
  return JSON.stringify({
    zone: calendar.zone,
    weekly: WEEKDAYS.map((d) => (calendar.weekly[d] ?? []).map((h) => [h.from, end(h.to)])),
    exceptions: [...calendar.exceptions]
      .sort((a, b) => a.on.localeCompare(b.on))
      .map((e) => [e.on, e.hours.map((h) => [h.from, end(h.to)]), e.reason ?? ""]),
  });
}

/** Whether two calendars say the same. */
export function sameCalendar(a: Calendar, b: Calendar): boolean {
  return canonical(a) === canonical(b);
}

/** What a resource's form holds: its name, the member it is ("" for none), its zone and its week. */
export type ResourceFields = { name: string; user_id: string; zone: string; week: WeekFields };

/** A resource as its form starts. */
export function resourceFields(resource: Resource): ResourceFields {
  return {
    name: resource.name,
    user_id: resource.user_id ?? "",
    zone: resource.calendar.zone,
    week: weekFields(resource.calendar.weekly),
  };
}

/** The fields a form sent, by name, each trimmed: a day's open as {day}_open, its hours as {day}_from and {day}_to. */
export function resourceFieldsOf(form: { get(name: string): unknown }): ResourceFields {
  const get = (name: string) => {
    const value = form.get(name);
    return typeof value === "string" ? value.trim() : "";
  };
  return {
    name: get("name"),
    user_id: get("user_id"),
    zone: get("zone"),
    week: Object.fromEntries(
      WEEKDAYS.map((d): [Weekday, DayFields] => [
        d,
        { open: get(`${d}_open`) !== "", from: get(`${d}_from`), to: get(`${d}_to`), extra: [] },
      ]),
    ) as WeekFields,
  };
}

/** A form's zone, or what's wrong with it. */
function zoneOf(fields: ResourceFields): { zone: string } | { errors: FieldErrors } {
  return isZone(fields.zone) ? { zone: fields.zone } : { errors: { "calendar.zone": "Choose a time zone." } };
}

/**
 * The body adding a resource (POST /resources), or what's wrong with the form first. A member's resource with no name
 * typed takes the member's (memberName).
 */
export function newResourceBody(
  fields: ResourceFields,
  memberName?: string,
): { body: Record<string, unknown> } | { errors: FieldErrors } {
  const name = fields.name || (fields.user_id ? (memberName ?? "") : "");
  const zone = zoneOf(fields);
  const weekly = weeklyOf(fields.week);
  const errors: FieldErrors = {
    ...(name === "" ? { name: "Enter a name, or choose a member." } : {}),
    ...("errors" in zone ? zone.errors : {}),
    ...("errors" in weekly ? weekly.errors : {}),
  };
  if ("errors" in zone || "errors" in weekly || Object.keys(errors).length > 0) {
    return { errors };
  }
  return {
    body: {
      name,
      ...(fields.user_id ? { user_id: fields.user_id } : {}),
      calendar: { zone: zone.zone, weekly: weekly.weekly, exceptions: [] },
    },
  };
}

/**
 * The merge patch changing a resource to what its form holds (PATCH /resources/{id}): only what differs, the member
 * unlinked as null, and the whole calendar, its exceptions kept, when its zone or week changed. Empty when nothing did.
 */
export function resourcePatch(
  resource: Resource,
  fields: ResourceFields,
): { patch: Record<string, unknown> } | { errors: FieldErrors } {
  const zone = zoneOf(fields);
  const weekly = weeklyOf(fields.week);
  const errors: FieldErrors = {
    ...(fields.name === "" ? { name: "Enter a name." } : {}),
    ...("errors" in zone ? zone.errors : {}),
    ...("errors" in weekly ? weekly.errors : {}),
  };
  if ("errors" in zone || "errors" in weekly || Object.keys(errors).length > 0) {
    return { errors };
  }
  const patch: Record<string, unknown> = {};
  if (fields.name !== resource.name) {
    patch.name = fields.name;
  }
  if (fields.user_id !== (resource.user_id ?? "")) {
    patch.user_id = fields.user_id === "" ? null : fields.user_id;
  }
  const calendar: Calendar = { ...resource.calendar, zone: zone.zone, weekly: weekly.weekly };
  if (!sameCalendar(calendar, resource.calendar)) {
    patch.calendar = calendar;
  }
  return { patch };
}

/** A calendar with a date closed, for a reason, or what's wrong: a date that isn't one, or one it has already. */
export function withClosedDate(
  calendar: Calendar,
  on: string,
  reason: string,
): { calendar: Calendar } | { errors: FieldErrors } {
  if (!isDate(on)) {
    return { errors: { on: "Enter a date, as 2026-12-24." } };
  }
  if (calendar.exceptions.some((e) => e.on === on)) {
    return { errors: { on: "That date has its own hours already: remove them first." } };
  }
  const exception: CalendarException = { on, hours: [], ...(reason.trim() ? { reason: reason.trim() } : {}) };
  return {
    calendar: {
      ...calendar,
      exceptions: [...calendar.exceptions, exception].sort((a, b) => a.on.localeCompare(b.on)),
    },
  };
}

/** A calendar without its exception on a date: the date goes back to its weekday's hours. */
export function withoutException(calendar: Calendar, on: string): Calendar {
  return { ...calendar, exceptions: calendar.exceptions.filter((e) => e.on !== on) };
}

/** What a booking's form holds, as typed: its start as a datetime-local value, its length in minutes. */
export type BookingFields = { resource_id: string; start: string; duration: string; title: string };

/** The fields a booking's form sent, by name, each trimmed. */
export function bookingFieldsOf(form: { get(name: string): unknown }): BookingFields {
  const get = (name: string) => {
    const value = form.get(name);
    return typeof value === "string" ? value.trim() : "";
  };
  return { resource_id: get("resource_id"), start: get("start"), duration: get("duration"), title: get("title") };
}

/** A datetime-local value ("2027-01-05T09:00") as the API's local time, or undefined for one that isn't. */
function localOf(value: string): string | undefined {
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(?::\d{2})?$/.test(value) || !isDate(value.slice(0, 10))) {
    return undefined;
  }
  const p = localParts(value);
  return p.hour < 24 && p.minute < 60 ? `${value.slice(0, 16)}:00` : undefined;
}

/** A local time as a datetime-local input's value: "2027-01-05T09:00". */
export function inputLocal(local: string): string {
  return local.slice(0, 16);
}

/** The body booking time (POST /bookings) in zone, or what's wrong with the form first. */
export function newBookingBody(
  fields: BookingFields,
  zone: string,
): { body: Record<string, unknown> } | { errors: FieldErrors } {
  const errors: FieldErrors = {};
  const start = localOf(fields.start);
  if (start === undefined) {
    errors.start_at = "Enter when it starts.";
  }
  const minutes = Number(fields.duration);
  if (fields.duration === "" || !Number.isInteger(minutes) || minutes < 1 || minutes > MAX_BOOKING_MINUTES) {
    errors.duration = `Enter whole minutes, from 1 to ${MAX_BOOKING_MINUTES.toLocaleString("en-US")}.`;
  }
  if (fields.resource_id === "") {
    errors.resource_id = "Choose what to book.";
  }
  if (start === undefined || Object.keys(errors).length > 0) {
    return { errors };
  }
  return {
    body: {
      resource_id: fields.resource_id,
      start_at: { local: start, zone },
      duration: minutes * 60,
      ...(fields.title ? { title: fields.title } : {}),
    },
  };
}

/**
 * The merge patch moving a booking (PATCH /bookings/{id}): to another resource, to another start in its own zone
 * keeping its length, or both; only what differs. Empty when it's where it was; or what's wrong first.
 */
export function movePatch(
  booking: Booking,
  to: { resource_id: string; start: string },
): { patch: Record<string, unknown> } | { errors: FieldErrors } {
  const start = localOf(to.start);
  if (start === undefined) {
    return { errors: { start_at: "Enter when it starts." } };
  }
  const patch: Record<string, unknown> = {};
  if (to.resource_id !== "" && to.resource_id !== booking.resource_id) {
    patch.resource_id = to.resource_id;
  }
  if (start !== booking.start_at.local) {
    patch.start_at = { local: start, zone: booking.start_at.zone };
  }
  return { patch };
}

/** A booking's times, for people, in locale: "9:00 AM – 10:30 AM", its day's too when it ends on another. */
export function bookingTimes(booking: Booking, locale?: string): string {
  const start = formatTime(booking.start_at.local, locale);
  const end = formatTime(booking.end_at.local, locale);
  const days = minutesBetween(booking.start_at.local.slice(0, 10), booking.end_at.local.slice(0, 10)) / 1440;
  return days === 0 ? `${start} – ${end}` : `${start} – ${end} (+${days} d)`;
}

/** A booking's title, or what it is when it has none. */
export function bookingTitle(booking: Booking): string {
  return booking.title || "Booked";
}
