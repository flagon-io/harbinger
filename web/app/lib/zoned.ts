// Local times in an IANA zone, without Temporal: a local time is a string, "2027-01-05T09:00:00" (the API's
// localtime), and its math is done on its parts as integers, as if the wall clock were UTC, so a day is always 24 hours
// of wall time whatever the zone does. Only turning a local time into an instant, or an instant into a local time,
// asks Intl for the zone's offset then, which is what makes a day's range right across a change of clocks. Kept free
// of Next.js so node --test runs it as it is.

/** A local time's parts, as integers: month 1 to 12. */
export type LocalParts = { year: number; month: number; day: number; hour: number; minute: number; second: number };

const LOCAL = /^(\d{4})-(\d{2})-(\d{2})(?:T(\d{2}):(\d{2})(?::(\d{2}))?)?$/;

/** A local time's parts, from "2027-01-05T09:00:00", "2027-01-05T09:00" or a date alone ("2027-01-05", midnight). */
export function localParts(local: string): LocalParts {
  const m = LOCAL.exec(local);
  if (!m) {
    throw new RangeError(`${local} isn't a local time, as 2027-01-05T09:00:00`);
  }
  return {
    year: Number(m[1]),
    month: Number(m[2]),
    day: Number(m[3]),
    hour: Number(m[4] ?? 0),
    minute: Number(m[5] ?? 0),
    second: Number(m[6] ?? 0),
  };
}

/** Whether s is a calendar date, as 2027-01-05, that exists. */
export function isDate(s: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(s)) {
    return false;
  }
  const { year, month, day } = localParts(s);
  const d = new Date(Date.UTC(year, month - 1, day));
  return d.getUTCFullYear() === year && d.getUTCMonth() === month - 1 && d.getUTCDate() === day;
}

const pad = (n: number, width = 2) => String(n).padStart(width, "0");

/** The wall clock's milliseconds, read as UTC: what local math adds to. */
function wallMs(p: LocalParts): number {
  return Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute, p.second);
}

/** A wall clock in milliseconds, read as UTC, as a local time: "2027-01-05T09:00:00". */
function fromWallMs(ms: number): string {
  const d = new Date(ms);
  return (
    `${pad(d.getUTCFullYear(), 4)}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())}` +
    `T${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())}`
  );
}

/** A local time, written as the API writes it: "2027-01-05T09:00:00". */
export function formatLocal(p: LocalParts): string {
  return fromWallMs(wallMs(p));
}

/** A local time n minutes on (or back, for a negative n), on the wall clock. */
export function addMinutes(local: string, n: number): string {
  return fromWallMs(wallMs(localParts(local)) + n * 60_000);
}

/** A date n days on (or back): "2027-01-05" and 1 is "2027-01-06". */
export function addDays(date: string, n: number): string {
  return addMinutes(date, n * 1440).slice(0, 10);
}

/** How many minutes into its day a local time is: 9:30 is 570. */
export function minutesOfDay(local: string): number {
  const p = localParts(local);
  return p.hour * 60 + p.minute;
}

/** A local time on date at a number of minutes into it: ("2027-01-05", 570) is "2027-01-05T09:30:00". */
export function atMinutes(date: string, minutes: number): string {
  return addMinutes(date, minutes);
}

/** A number of minutes into a day as HH:MM: 570 is "09:30", 1440 is "24:00". */
export function hhmm(minutes: number): string {
  return `${pad(Math.floor(minutes / 60))}:${pad(minutes % 60)}`;
}

/** HH:MM as minutes into the day: "09:30" is 570, "24:00" is 1440; undefined for anything else. */
export function minutesOf(hhmmValue: string): number | undefined {
  const m = /^(\d{2}):(\d{2})$/.exec(hhmmValue);
  if (!m) {
    return undefined;
  }
  const minutes = Number(m[1]) * 60 + Number(m[2]);
  return Number(m[2]) < 60 && minutes <= 1440 ? minutes : undefined;
}

/** How many minutes from one local time to another, on the wall clock: negative when to is before from. */
export function minutesBetween(from: string, to: string): number {
  return Math.round((wallMs(localParts(to)) - wallMs(localParts(from))) / 60_000);
}

/** The day of the week of a date, 0 for Sunday to 6 for Saturday. */
export function weekdayOf(date: string): number {
  const { year, month, day } = localParts(date);
  return new Date(Date.UTC(year, month - 1, day)).getUTCDay();
}

const partsFormats = new Map<string, Intl.DateTimeFormat>();

/** A zone's formatter for an instant's wall clock, made once per zone. */
function partsFormat(zone: string): Intl.DateTimeFormat {
  let f = partsFormats.get(zone);
  if (!f) {
    f = new Intl.DateTimeFormat("en-US", {
      timeZone: zone,
      hourCycle: "h23",
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
    });
    partsFormats.set(zone, f);
  }
  return f;
}

/** The wall clock in zone at an instant (milliseconds since the epoch). */
function wallAt(ms: number, zone: string): LocalParts {
  const get = (parts: Intl.DateTimeFormatPart[], type: string) =>
    Number(parts.find((p) => p.type === type)?.value ?? 0);
  const parts = partsFormat(zone).formatToParts(new Date(ms));
  return {
    year: get(parts, "year"),
    month: get(parts, "month"),
    day: get(parts, "day"),
    hour: get(parts, "hour") % 24,
    minute: get(parts, "minute"),
    second: get(parts, "second"),
  };
}

/** How far zone is ahead of UTC at an instant, in milliseconds: Denver in January is -7 hours. */
function offsetAt(ms: number, zone: string): number {
  const whole = Math.floor(ms / 1000) * 1000;
  return wallMs(wallAt(whole, zone)) - whole;
}

/**
 * The instant a local time is in zone, in milliseconds since the epoch. A local time a change of clocks skips (2:30
 * on a spring-forward night) is read with the offset before it, so it lands an hour on, as the API reads it; one that
 * happens twice (1:30 on a fall-back night) is the first.
 */
export function instantOf(local: string, zone: string): number {
  const wall = wallMs(localParts(local));
  const before = offsetAt(wall - 86_400_000, zone);
  const after = offsetAt(wall + 86_400_000, zone);
  // The earlier offset first: a time that happens twice is its first.
  for (const offset of before >= after ? [before, after] : [after, before]) {
    const t = wall - offset;
    if (wallMs(wallAt(t, zone)) === wall) {
      return t;
    }
  }
  // Skipped: read with the offset before the change.
  return wall - before;
}

/** An instant as RFC 3339 in UTC, to the second: "2027-01-05T16:00:00Z". */
export function isoInstant(ms: number): string {
  return new Date(ms).toISOString().replace(/\.\d{3}Z$/, "Z");
}

/** The local time an instant is in zone: "2027-01-05T09:00:00". */
export function localAt(ms: number, zone: string): string {
  return formatLocal(wallAt(ms, zone));
}

/** A local time in one zone as the same instant's local time in another. */
export function convertLocal(local: string, from: string, to: string): string {
  return from === to ? local : localAt(instantOf(local, from), to);
}

/**
 * A date's range in zone, as the instants it starts and ends (its next day's start), RFC 3339 in UTC: what the API's
 * from and to take. A day a change of clocks shortens is 23 hours, one it lengthens 25.
 */
export function dayRange(date: string, zone: string): { from: string; to: string } {
  return { from: isoInstant(instantOf(date, zone)), to: isoInstant(instantOf(addDays(date, 1), zone)) };
}

/** Today's date in zone, at an instant (now, by default). */
export function todayIn(zone: string, now: number = Date.now()): string {
  return localAt(now, zone).slice(0, 10);
}

/** Whether zone is an IANA zone this runtime knows. */
export function isZone(zone: string): boolean {
  try {
    new Intl.DateTimeFormat("en-US", { timeZone: zone });
    return zone !== "";
  } catch {
    return false;
  }
}

/** A local time's time of day, for people, in locale: "9:00 AM" in en-US, "09:00" in en-GB. */
export function formatTime(local: string, locale?: string): string {
  return new Intl.DateTimeFormat(locale, { hour: "numeric", minute: "2-digit", timeZone: "UTC" }).format(
    wallMs(localParts(local)),
  );
}

/** A number of minutes into a day, for people, in locale: 540 is "9:00 AM" in en-US. */
export function formatMinutes(minutes: number, locale?: string): string {
  return formatTime(atMinutes("2000-01-01", minutes), locale);
}

/** A date, for people, in locale: "Tuesday, January 5, 2027" in en-US. */
export function formatDate(date: string, locale?: string): string {
  return new Intl.DateTimeFormat(locale, {
    weekday: "long",
    year: "numeric",
    month: "long",
    day: "numeric",
    timeZone: "UTC",
  }).format(wallMs(localParts(date)));
}

/** A zone as people read it: "America/New York". */
export function zoneName(zone: string): string {
  return zone.replaceAll("_", " ");
}

/**
 * Which zone a day board's times are in, and why: a board runs on its first resource's calendar, so it says whose
 * that is ("Times in America/New York, Ana Ruiz's time zone"), and nobody looking from another zone is misled.
 */
export function boardZoneLabel(zone: string, whose?: string): string {
  return whose ? `Times in ${zoneName(zone)}, ${whose}'s time zone` : `Times in ${zoneName(zone)}`;
}
