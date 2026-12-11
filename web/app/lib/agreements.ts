// A workspace's service agreements and the visits they make, as the app shows them and builds what it sends (the
// Agreements app, services/agreements): the types the API answers, money from minor units, a recurrence in plain
// words and the rule a form builds, a day's bounds in a time zone, and the bodies of what's recorded at a visit. Kept
// free of Next.js and React so node --test runs it as it is.

/** An address in its country's shape: its country, its lines, and the levels the country has. */
export type Address = {
  /** ISO 3166-1 alpha-2 */
  country: string;
  lines: string[];
  locality?: string;
  region?: string;
  postal_code?: string;
};

/** A point on the earth, WGS 84. */
export type Point = { longitude: number; latitude: number };

/** A wall-clock time in an IANA zone: a planned thing's time. */
export type LocalTime = { local: string; zone: string };

/** An amount of money in its currency's minor units: 4500 USD is $45.00. */
export type Amount = { amount: number; currency: string };

/** What an agreement's price is the price of: each visit, or a calendar period however many visits it has. */
export type PricePer = "visit" | "P1M" | "P3M" | "P6M" | "P1Y";

export type Price = Amount & { per: PricePer };

/** A recurrence: an RFC 5545 rule anchored at a local time in a zone. */
export type Recurrence = {
  rule: string;
  starts: string;
  zone: string;
  exclusions: string[];
  additions: string[];
};

export type AgreementStatus = "active" | "paused" | "cancelled";

/** An agreement as the API answers it. */
export type Agreement = {
  id: string;
  customer: { id: string | null; name: string };
  place_id: string | null;
  address: Address;
  point: Point | null;
  service: { name: string; duration_seconds: number };
  recurrence: Recurrence;
  initial: { at: LocalTime; price: Amount } | null;
  price: Price;
  starts_on: string;
  ends_on: string | null;
  horizon_days: number;
  status: AgreementStatus;
  status_reason: string | null;
  paused_until: string | null;
  notes: string;
  version: number;
  created_at: string;
  updated_at: string;
  deleted_at: string | null;
};

export type VisitStatus = "scheduled" | "in_progress" | "completed" | "skipped" | "cancelled";

/** A visit an agreement made, as the API answers it. */
export type Visit = {
  id: string;
  agreement_id: string;
  occurrence: string;
  kind: "initial" | "recurring";
  scheduled: LocalTime;
  scheduled_at: string;
  duration_seconds: number;
  service_name: string;
  customer_name: string;
  address: Address;
  point: Point | null;
  price: Amount | null;
  status: VisitStatus;
  technician_id: string | null;
  route_position: number | null;
  started_at: string | null;
  completed_at: string | null;
  version: number;
  created_at: string;
  updated_at: string;
  deleted_at: string | null;
};

/** When and where a person in the field did something, by their device. */
export type Recorded = { at: string; point?: Point; accuracy_meters?: number };

export type VisitEventKind = "started" | "completed" | "skipped" | "note";

/** Something recorded at a visit, as the API answers it. */
export type VisitEvent = {
  id: string;
  visit_id: string;
  kind: VisitEventKind;
  recorded: Recorded;
  received_at: string;
  actor_id: string | null;
  note: string;
  signed_by?: string;
  signature?: string;
};

/** Something that happened to an agreement. */
export type HistoryEntry = {
  kind: "created" | "changed" | "paused" | "resumed" | "cancelled";
  reason: string | null;
  actor_id: string | null;
  at: string;
};

// ---- Words ----

export const AGREEMENT_STATUSES: readonly AgreementStatus[] = ["active", "paused", "cancelled"];

const AGREEMENT_STATUS_LABEL: Record<string, string> = { active: "Active", paused: "Paused", cancelled: "Cancelled" };

/** An agreement's status in words; one the app doesn't know as the API wrote it. */
export function agreementStatusLabel(status: string): string {
  return Object.hasOwn(AGREEMENT_STATUS_LABEL, status) ? AGREEMENT_STATUS_LABEL[status] : status;
}

const VISIT_STATUS_LABEL: Record<string, string> = {
  scheduled: "Scheduled",
  in_progress: "In progress",
  completed: "Completed",
  skipped: "Skipped",
  cancelled: "Cancelled",
};

/** A visit's status in words. */
export function visitStatusLabel(status: string): string {
  return Object.hasOwn(VISIT_STATUS_LABEL, status) ? VISIT_STATUS_LABEL[status] : status;
}

const HISTORY_LABEL: Record<string, string> = {
  created: "Made",
  changed: "Changed",
  paused: "Paused",
  resumed: "Resumed",
  cancelled: "Cancelled",
};

/** What happened to an agreement, in a word. */
export function historyLabel(kind: string): string {
  return Object.hasOwn(HISTORY_LABEL, kind) ? HISTORY_LABEL[kind] : kind;
}

/** Whether a visit is still to be done: not yet completed, skipped or cancelled. */
export function visitOpen(status: string): boolean {
  return status === "scheduled" || status === "in_progress";
}

// ---- Money ----

/** How many places a currency's minor unit has: 2 for USD, 0 for JPY, 3 for KWD. */
export function minorDigits(currency: string): number {
  try {
    return new Intl.NumberFormat("en", { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2;
  } catch {
    return 2;
  }
}

/** An amount in minor units, in its currency for the reader's locale: 4500 USD is "$45.00". */
export function formatMoney(value: Amount, locale = "en-US"): string {
  const digits = minorDigits(value.currency);
  const major = value.amount / 10 ** digits;
  try {
    return new Intl.NumberFormat(locale, { style: "currency", currency: value.currency }).format(major);
  } catch {
    return `${major.toFixed(digits)} ${value.currency}`;
  }
}

/**
 * An amount as typed ("1,250.50", "45"), in minor units of its currency, exactly, without floating point; or why
 * not, in words. Commas and spaces between digits are dropped; more places than the currency has are refused.
 */
export function parseAmount(
  input: string,
  currency: string,
): { ok: true; value: number } | { ok: false; message: string } {
  const s = input.trim().replace(/[,\s]/g, "");
  const digits = minorDigits(currency);
  const m = /^(\d+)(?:\.(\d*))?$/.exec(s);
  if (!m) {
    return { ok: false, message: "Enter an amount in numbers, such as 45 or 1,250.00." };
  }
  const fraction = m[2] ?? "";
  if (fraction.length > digits) {
    return {
      ok: false,
      message:
        digits === 0
          ? `${currency} has no smaller unit: enter a whole amount.`
          : `${currency} has ${digits} decimal places at most.`,
    };
  }
  const minor = BigInt(m[1]) * BigInt(10) ** BigInt(digits) + BigInt(fraction.padEnd(digits, "0") || "0");
  if (minor > BigInt(Number.MAX_SAFE_INTEGER)) {
    return { ok: false, message: "That's more than an amount can be." };
  }
  return { ok: true, value: Number(minor) };
}

/** An amount in minor units as a form's field shows it, in major units: 4500 USD is "45.00". */
export function amountInput(value: Amount): string {
  const digits = minorDigits(value.currency);
  if (digits === 0) {
    return String(value.amount);
  }
  const s = String(value.amount).padStart(digits + 1, "0");
  return `${s.slice(0, -digits)}.${s.slice(-digits)}`;
}

/** What a price can be the price of, in the order a menu lists them. */
export const PRICE_PERS: readonly { value: PricePer; label: string }[] = [
  { value: "visit", label: "Each visit" },
  { value: "P1M", label: "Each month" },
  { value: "P3M", label: "Each quarter" },
  { value: "P6M", label: "Each half year" },
  { value: "P1Y", label: "Each year" },
];

const PER_WORDS: Record<string, string> = {
  visit: "a visit",
  P1M: "a month",
  P3M: "a quarter",
  P6M: "every six months",
  P1Y: "a year",
};

/** A price as people read it: "$45.00 a visit", "$120.00 a month". */
export function formatPrice(price: Price, locale = "en-US"): string {
  const per = Object.hasOwn(PER_WORDS, price.per) ? PER_WORDS[price.per] : price.per;
  return `${formatMoney(price, locale)} ${per}`;
}

/** Every currency the runtime knows, ISO 4217, for a select: its code and its name. */
export function currencies(): { code: string; name: string }[] {
  const names = new Intl.DisplayNames(["en"], { type: "currency" });
  return Intl.supportedValuesOf("currency").map((code) => ({ code, name: names.of(code) ?? code }));
}

// ---- Recurrence ----

/** The days of the week as RFC 5545 names them, Monday first. */
export const WEEKDAYS = ["MO", "TU", "WE", "TH", "FR", "SA", "SU"] as const;
export type Weekday = (typeof WEEKDAYS)[number];

const WEEKDAY_NAME: Record<Weekday, string> = {
  MO: "Monday",
  TU: "Tuesday",
  WE: "Wednesday",
  TH: "Thursday",
  FR: "Friday",
  SA: "Saturday",
  SU: "Sunday",
};

/** A weekday's name: "Monday". */
export function weekdayName(day: Weekday): string {
  return WEEKDAY_NAME[day];
}

/** The months' names, January first: BYMONTH's 1 is MONTHS[0]. */
export const MONTHS = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
] as const;

const ORDINAL_WORD: Record<string, string> = { "1": "first", "2": "second", "3": "third", "4": "fourth", "-1": "last" };

/** Which of a month's weekdays: the first to the fourth, or the last. */
export const NTHS = [1, 2, 3, 4, -1] as const;
export type Nth = (typeof NTHS)[number];

/** An nth in words: "second", "last". */
export function nthWord(n: Nth): string {
  return ORDINAL_WORD[String(n)];
}

/** A day of the month as an ordinal: "1st", "22nd", "last day". */
export function dayOrdinal(day: number): string {
  if (day === -1) {
    return "last day";
  }
  const teen = day % 100 >= 11 && day % 100 <= 13;
  const suffix = teen ? "th" : (({ 1: "st", 2: "nd", 3: "rd" } as Record<number, string>)[day % 10] ?? "th");
  return `${day}${suffix}`;
}

/** "a, b and c". */
export function listWords(words: readonly string[]): string {
  if (words.length <= 1) {
    return words.join("");
  }
  return `${words.slice(0, -1).join(", ")} and ${words.at(-1)}`;
}

/**
 * How often, as the create form's picker says it: every so many weeks on chosen weekdays; every so many months on the
 * nth weekday or a day of the month; either, only in chosen months of the year (a season). Anything else is a rule
 * written out (custom).
 */
export type Repeat =
  | { kind: "weekly"; interval: number; weekdays: Weekday[]; months: number[] }
  | {
      kind: "monthly";
      interval: number;
      on: { by: "weekday"; nth: Nth; weekday: Weekday } | { by: "day"; day: number };
      months: number[];
    }
  | { kind: "custom"; rule: string };

const sortWeekdays = (days: readonly Weekday[]) => WEEKDAYS.filter((d) => days.includes(d));
const sortMonths = (months: readonly number[]) =>
  [...new Set(months)].filter((m) => m >= 1 && m <= 12).sort((a, b) => a - b);

/** The RRULE (without DTSTART: the anchor is the recurrence's own) that a picker's choice makes. */
export function buildRule(repeat: Repeat): string {
  if (repeat.kind === "custom") {
    return repeat.rule.trim().replace(/^RRULE:/i, "");
  }
  const interval = Math.max(1, Math.floor(repeat.interval));
  const parts = [`FREQ=${repeat.kind === "weekly" ? "WEEKLY" : "MONTHLY"}`];
  if (interval > 1) {
    parts.push(`INTERVAL=${interval}`);
  }
  if (repeat.kind === "weekly") {
    const days = sortWeekdays(repeat.weekdays);
    if (days.length > 0) {
      parts.push(`BYDAY=${days.join(",")}`);
    }
  } else if (repeat.on.by === "weekday") {
    parts.push(`BYDAY=${repeat.on.nth}${repeat.on.weekday}`);
  } else {
    parts.push(`BYMONTHDAY=${repeat.on.day}`);
  }
  const months = sortMonths(repeat.months);
  if (months.length > 0 && months.length < 12) {
    parts.push(`BYMONTH=${months.join(",")}`);
  }
  return parts.join(";");
}

/** A rule's parts, by name, upper case; null for one that isn't NAME=VALUE pairs. */
function ruleParts(rule: string): Map<string, string> | null {
  const text = rule.trim().replace(/^RRULE:/i, "");
  if (text === "") {
    return null;
  }
  const parts = new Map<string, string>();
  for (const part of text.split(";")) {
    const m = /^([A-Za-z]+)=([^=;]+)$/.exec(part.trim());
    if (!m || parts.has(m[1].toUpperCase())) {
      return null;
    }
    parts.set(m[1].toUpperCase(), m[2].toUpperCase());
  }
  return parts;
}

const isWeekday = (s: string): s is Weekday => (WEEKDAYS as readonly string[]).includes(s);

function intervalOf(parts: Map<string, string>): number | null {
  const s = parts.get("INTERVAL") ?? "1";
  return /^[1-9]\d{0,2}$/.test(s) ? Number(s) : null;
}

function monthsOf(parts: Map<string, string>): number[] | null {
  const s = parts.get("BYMONTH");
  if (s === undefined) {
    return [];
  }
  const months = s.split(",").map(Number);
  return months.every((m) => Number.isInteger(m) && m >= 1 && m <= 12) ? sortMonths(months) : null;
}

/**
 * The picker's choice a rule is, to show it again (changing an agreement); custom for one the picker can't say,
 * kept as it is.
 */
export function parseRule(rule: string): Repeat {
  const custom: Repeat = { kind: "custom", rule: rule.trim() };
  const parts = ruleParts(rule);
  if (!parts) {
    return custom;
  }
  const known = new Set(["FREQ", "INTERVAL", "BYDAY", "BYMONTHDAY", "BYMONTH", "WKST"]);
  if ([...parts.keys()].some((k) => !known.has(k))) {
    return custom;
  }
  const interval = intervalOf(parts);
  const months = monthsOf(parts);
  if (interval === null || months === null) {
    return custom;
  }
  const freq = parts.get("FREQ");
  const byday = parts.get("BYDAY");
  if (freq === "WEEKLY" && !parts.has("BYMONTHDAY")) {
    const days = byday === undefined ? [] : byday.split(",");
    if (!days.every(isWeekday)) {
      return custom;
    }
    return { kind: "weekly", interval, weekdays: sortWeekdays(days), months };
  }
  if (freq === "MONTHLY") {
    const monthday = parts.get("BYMONTHDAY");
    if (byday !== undefined && monthday === undefined) {
      const m = /^(-1|[1-4])(MO|TU|WE|TH|FR|SA|SU)$/.exec(byday);
      if (!m) {
        return custom;
      }
      return {
        kind: "monthly",
        interval,
        on: { by: "weekday", nth: Number(m[1]) as Nth, weekday: m[2] as Weekday },
        months,
      };
    }
    if (monthday !== undefined && byday === undefined && /^(-1|[1-9]|[12]\d|3[01])$/.test(monthday)) {
      return { kind: "monthly", interval, on: { by: "day", day: Number(monthday) }, months };
    }
  }
  return custom;
}

/** Months in words: a run of them as a span ("March to October"), otherwise each ("January, April and July"). */
function monthWords(months: readonly number[]): string {
  const sorted = sortMonths(months);
  const run = sorted.length >= 3 && sorted.every((m, i) => i === 0 || m === sorted[i - 1] + 1);
  if (run) {
    return `${MONTHS[sorted[0] - 1]} to ${MONTHS[sorted.at(-1)! - 1]}`;
  }
  return listWords(sorted.map((m) => MONTHS[m - 1]));
}

const plural = (n: number, one: string, many = `${one}s`) => (n === 1 ? one : `${n} ${many}`);

/**
 * A rule in plain words, for the common cases: every N days, weeks, months or years, weekdays, chosen days of the
 * week, the nth weekday or a day of the month, only in some months, so many times or until a day. Null for a rule
 * with parts it doesn't say (show the rule itself).
 */
export function describeRule(rule: string): string | null {
  const parts = ruleParts(rule);
  if (!parts) {
    return null;
  }
  const known = new Set(["FREQ", "INTERVAL", "BYDAY", "BYMONTHDAY", "BYMONTH", "COUNT", "UNTIL", "WKST"]);
  if ([...parts.keys()].some((k) => !known.has(k))) {
    return null;
  }
  const interval = intervalOf(parts);
  const months = monthsOf(parts);
  if (interval === null || months === null) {
    return null;
  }
  const freq = parts.get("FREQ");
  const byday = parts.get("BYDAY");
  const monthday = parts.get("BYMONTHDAY");
  let words: string;
  const weekdays = byday?.split(",");
  const workweek = weekdays !== undefined && weekdays.join(",") === "MO,TU,WE,TH,FR";
  switch (freq) {
    case "DAILY":
      if (monthday !== undefined) return null;
      if (weekdays && !workweek) return null;
      words = workweek && interval === 1 ? "Every weekday" : `Every ${plural(interval, "day")}`;
      break;
    case "WEEKLY": {
      if (monthday !== undefined) return null;
      if (weekdays && !weekdays.every(isWeekday)) return null;
      if (workweek && interval === 1) {
        words = "Every weekday";
        break;
      }
      words = `Every ${plural(interval, "week")}`;
      if (weekdays) words += ` on ${listWords(sortWeekdays(weekdays as Weekday[]).map(weekdayName))}`;
      break;
    }
    case "MONTHLY": {
      words = `Every ${plural(interval, "month")}`;
      if (byday !== undefined && monthday !== undefined) return null;
      if (byday !== undefined) {
        const m = /^(-1|[1-4])(MO|TU|WE|TH|FR|SA|SU)$/.exec(byday);
        if (!m) return null;
        words += ` on the ${nthWord(Number(m[1]) as Nth)} ${weekdayName(m[2] as Weekday)}`;
      } else if (monthday !== undefined) {
        if (!/^(-1|[1-9]|[12]\d|3[01])$/.test(monthday)) return null;
        words += ` on the ${dayOrdinal(Number(monthday))}`;
      }
      break;
    }
    case "YEARLY":
      if (byday !== undefined) return null;
      words = `Every ${plural(interval, "year")}`;
      if (monthday !== undefined) {
        if (!/^([1-9]|[12]\d|3[01])$/.test(monthday) || months.length !== 1) return null;
        return finish(`${words} on ${MONTHS[months[0] - 1]} ${monthday}`, parts);
      }
      break;
    default:
      return null;
  }
  if (months.length > 0 && months.length < 12) {
    words += `, ${freq === "YEARLY" ? "in " : ""}${monthWords(months)}`;
  }
  return finish(words, parts);
}

function finish(words: string, parts: Map<string, string>): string | null {
  const count = parts.get("COUNT");
  const until = parts.get("UNTIL");
  if (count !== undefined) {
    if (!/^[1-9]\d*$/.test(count)) return null;
    return `${words}, ${count === "1" ? "once" : `${count} times`}`;
  }
  if (until !== undefined) {
    const m = /^(\d{4})(\d{2})(\d{2})/.exec(until);
    if (!m) return null;
    return `${words}, until ${formatDay(`${m[1]}-${m[2]}-${m[3]}`)}`;
  }
  return words;
}

/** How often, as a list shows it: the rule in words, or the rule itself when it can't be said. */
export function howOften(rule: string): string {
  return describeRule(rule) ?? rule;
}

// ---- Days, times and zones ----

/** A day with no zone ("2027-01-15") as people read it: "Jan 15, 2027". The same day everywhere. */
export function formatDay(day: string, locale = "en-US"): string {
  const d = new Date(`${day}T00:00:00Z`);
  return Number.isNaN(d.getTime()) ? day : d.toLocaleDateString(locale, { dateStyle: "medium", timeZone: "UTC" });
}

/** A day with its weekday, for a day's heading: "Tuesday, January 12, 2027". */
export function formatLongDay(day: string, locale = "en-US"): string {
  const d = new Date(`${day}T00:00:00Z`);
  return Number.isNaN(d.getTime()) ? day : d.toLocaleDateString(locale, { dateStyle: "full", timeZone: "UTC" });
}

/** A local time's wall clock ("2027-01-12T09:00:00") as people read it: "9:00 AM". */
export function formatClock(local: string, locale = "en-US"): string {
  const d = new Date(`${local}Z`);
  return Number.isNaN(d.getTime())
    ? local
    : d.toLocaleTimeString(locale, { hour: "numeric", minute: "2-digit", timeZone: "UTC" });
}

/**
 * A visit's time on its own wall clock, where it happens, naming that zone when it isn't the one the day is read in:
 * "9:00 AM", or "9:00 AM America/New York" seen from Denver.
 */
export function formatClockFrom(time: LocalTime, viewer: string, locale = "en-US"): string {
  const clock = formatClock(time.local, locale);
  return time.zone === viewer ? clock : `${clock} ${time.zone.replaceAll("_", " ")}`;
}

/** A local time as a date and a time: "Jan 12, 2027, 9:00 AM". */
export function formatLocal(local: string, locale = "en-US"): string {
  const d = new Date(`${local}Z`);
  return Number.isNaN(d.getTime())
    ? local
    : d.toLocaleString(locale, { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" });
}

/** How long, in words: "45 min", "1 h", "1 h 30 min". */
export function durationLabel(seconds: number): string {
  const minutes = Math.round(seconds / 60);
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  if (h === 0) return `${m} min`;
  return m === 0 ? `${h} h` : `${h} h ${m} min`;
}

/** Whether zone is an IANA zone the runtime knows. */
export function isZone(zone: string): boolean {
  if (zone === "" || zone === "Local") return false;
  try {
    new Intl.DateTimeFormat("en-US", { timeZone: zone });
    return true;
  } catch {
    return false;
  }
}

/** The wall clock in zone at an instant, as its fields. */
function wallAt(ms: number, zone: string): { y: number; mo: number; d: number; h: number; mi: number; s: number } {
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone: zone,
    hourCycle: "h23",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  }).formatToParts(new Date(ms));
  const get = (type: string) => Number(parts.find((p) => p.type === type)?.value ?? 0);
  return { y: get("year"), mo: get("month"), d: get("day"), h: get("hour") % 24, mi: get("minute"), s: get("second") };
}

/** How far zone's clock is ahead of UTC at an instant, in milliseconds. */
function offsetAt(ms: number, zone: string): number {
  const w = wallAt(ms, zone);
  return Date.UTC(w.y, w.mo - 1, w.d, w.h, w.mi, w.s) - Math.floor(ms / 1000) * 1000;
}

/**
 * The instant a wall-clock time in zone is ("2027-03-14T00:00:00" in America/New_York), in milliseconds. In a gap
 * the clocks skip, the instant just after it; in an hour they repeat, the first.
 */
export function zonedInstant(local: string, zone: string): number {
  const m = /^(\d{4})-(\d{2})-(\d{2})(?:T(\d{2}):(\d{2})(?::(\d{2}))?)?$/.exec(local);
  if (!m) {
    throw new Error(`not a local time: ${local}`);
  }
  const guess = Date.UTC(+m[1], +m[2] - 1, +m[3], +(m[4] ?? 0), +(m[5] ?? 0), +(m[6] ?? 0));
  const first = guess - offsetAt(guess, zone);
  const second = guess - offsetAt(first, zone);
  const third = guess - offsetAt(second, zone);
  const real = [first, second, third].filter((t) => t + offsetAt(t, zone) === guess);
  return real.length > 0 ? Math.min(...real) : Math.max(first, second, third);
}

/** The day it is in zone at an instant: "2027-01-12". */
export function dayIn(zone: string, ms: number = Date.now()): string {
  const w = wallAt(ms, zone);
  return `${w.y}-${String(w.mo).padStart(2, "0")}-${String(w.d).padStart(2, "0")}`;
}

/** The day so many days after (or before) another: "2027-01-12" plus 1 is "2027-01-13". */
export function addDays(day: string, days: number): string {
  const d = new Date(`${day}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + days);
  return d.toISOString().slice(0, 10);
}

/** Whether s is a day, "2027-01-12", that's on the calendar. */
export function isDay(s: string): boolean {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(s)) return false;
  const d = new Date(`${s}T00:00:00Z`);
  return !Number.isNaN(d.getTime()) && d.toISOString().slice(0, 10) === s;
}

/** A day in zone as the instants it starts and ends at, half-open, as GET /visits takes them (from, until). */
export function dayBounds(day: string, zone: string): { from: string; until: string } {
  return {
    from: new Date(zonedInstant(`${day}T00:00:00`, zone)).toISOString(),
    until: new Date(zonedInstant(`${addDays(day, 1)}T00:00:00`, zone)).toISOString(),
  };
}

/** A day's stops in the order they're done: by route position (those without one last), then by time. */
export function sortStops<V extends Pick<Visit, "route_position" | "scheduled_at" | "id">>(visits: readonly V[]): V[] {
  return [...visits].sort((a, b) => {
    const pa = a.route_position ?? Number.MAX_SAFE_INTEGER;
    const pb = b.route_position ?? Number.MAX_SAFE_INTEGER;
    if (pa !== pb) return pa - pb;
    if (a.scheduled_at !== b.scheduled_at) return a.scheduled_at < b.scheduled_at ? -1 : 1;
    return a.id < b.id ? -1 : a.id > b.id ? 1 : 0;
  });
}

// ---- Addresses ----

const regions = new Intl.DisplayNames(["en"], { type: "region" });

/** A country's name in English, from its code; the code itself when it isn't one. */
export function countryName(code: string): string {
  try {
    return regions.of(code) ?? code;
  } catch {
    return code;
  }
}

// Every country and territory ISO 3166-1 gives a code, for the address form's country.
const COUNTRY_CODES =
  "AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI VN VU WF WS YE YT ZA ZM ZW".split(
    " ",
  );

/** Every country, by name, for a select. */
export const COUNTRIES: readonly { code: string; name: string }[] = COUNTRY_CODES.map((code) => ({
  code,
  name: countryName(code),
})).sort((a, b) => a.name.localeCompare(b.name, "en"));

/** The most lines an agreement's address keeps. */
export const MAX_ADDRESS_LINES = 4;

/** An address on one line, without its country: what a list's row and a stop show. */
export function addressLine(a: Address): string {
  const tail = [a.region, a.postal_code].filter(Boolean).join(" ");
  return [...a.lines.filter((l) => l.trim() !== ""), a.locality, tail].filter(Boolean).join(", ");
}

/** An address as it's written on an envelope, a line each, its country last. */
export function addressLines(a: Address): string[] {
  const place = [a.locality, [a.region, a.postal_code].filter(Boolean).join(" ")].filter(Boolean).join(", ");
  return [...a.lines.filter((l) => l.trim() !== ""), ...(place ? [place] : []), countryName(a.country)];
}

/**
 * Where to open an address in the device's maps app: a geo: URI (RFC 5870), which phones hand to theirs, at its
 * point when it's known, searching for the address when it isn't; on Apple's devices, which don't take geo:, their
 * maps: scheme.
 */
export function mapsHref(address: Address, point: Point | null, apple = false): string {
  const q = encodeURIComponent(point ? `${point.latitude},${point.longitude}` : addressLines(address).join(", "));
  if (apple) {
    return point ? `maps:?ll=${point.latitude},${point.longitude}&q=${q}` : `maps:?q=${q}`;
  }
  return point ? `geo:${point.latitude},${point.longitude}?q=${q}` : `geo:0,0?q=${q}`;
}

// ---- What's sent ----

/** A text field as the API takes it: trimmed, and undefined (left out) when it's empty. */
export function optionalText(value: unknown): string | undefined {
  const s = typeof value === "string" ? value.trim() : "";
  return s === "" ? undefined : s;
}

/** What the create form holds, as typed: the strings its fields have, and the picker's choice. */
export type AgreementDraft = {
  id: string;
  customer_id?: string;
  customer_name: string;
  country: string;
  lines: string[];
  locality: string;
  region: string;
  postal_code: string;
  latitude: string;
  longitude: string;
  service_name: string;
  duration_minutes: string;
  repeat: Repeat;
  first_day: string;
  first_time: string;
  zone: string;
  price: string;
  currency: string;
  per: PricePer;
  initial: boolean;
  initial_day: string;
  initial_time: string;
  initial_price: string;
  starts_on: string;
  ends_on: string;
  notes: string;
};

/** The body of POST /agreements, as the API takes it. */
export type AgreementBody = {
  id: string;
  customer: { id?: string; name: string };
  address: Address;
  point?: Point;
  service: { name: string; duration_seconds: number };
  recurrence: Recurrence;
  initial?: { at: LocalTime; price: Amount };
  price: Price;
  starts_on?: string;
  ends_on?: string;
  notes?: string;
};

/**
 * The body a draft makes, or each field's problem by the name the API gives it (customer.name, recurrence), so a
 * problem the browser can see is said before anything is sent, where the API would say it too.
 */
export function agreementBody(
  d: AgreementDraft,
): { ok: true; body: AgreementBody } | { ok: false; errors: Record<string, string> } {
  const errors: Record<string, string> = {};
  const name = d.customer_name.trim();
  if (name === "") errors["customer.name"] = "Say who the agreement is for.";
  const lines = d.lines.map((l) => l.trim()).filter((l) => l !== "");
  if (lines.length === 0) errors["address.lines"] = "Give the street line first.";
  if (!/^[A-Z]{2}$/.test(d.country.trim().toUpperCase())) errors["address.country"] = "Choose a country.";
  let point: Point | undefined;
  if (d.latitude.trim() !== "" || d.longitude.trim() !== "") {
    const latitude = Number(d.latitude);
    const longitude = Number(d.longitude);
    if (d.latitude.trim() === "" || !Number.isFinite(latitude) || latitude < -90 || latitude > 90) {
      errors["point.latitude"] = "A latitude is from -90 to 90.";
    } else if (d.longitude.trim() === "" || !Number.isFinite(longitude) || longitude < -180 || longitude > 180) {
      errors["point.longitude"] = "A longitude is from -180 to 180.";
    } else {
      point = { latitude, longitude };
    }
  }
  const service = d.service_name.trim();
  if (service === "") errors["service.name"] = "Say what's done at each visit.";
  const minutes = Number(d.duration_minutes);
  if (!Number.isInteger(minutes) || minutes < 1 || minutes > 1440) {
    errors["service.duration_seconds"] = "A visit takes 1 to 1,440 minutes.";
  }
  const rule = buildRule(d.repeat);
  if (d.repeat.kind === "weekly" && d.repeat.weekdays.length === 0) {
    errors.recurrence = "Choose at least one day of the week.";
  } else if (rule === "") {
    errors.recurrence = "Write the rule, such as FREQ=WEEKLY;BYDAY=MO.";
  }
  if (!isDay(d.first_day)) errors["recurrence.starts"] = "Choose the first visit's day.";
  else if (!/^\d{2}:\d{2}$/.test(d.first_time)) errors["recurrence.starts"] = "Choose the first visit's time.";
  if (!isZone(d.zone)) errors["recurrence.zone"] = "Choose a time zone, such as America/New_York.";
  const currency = d.currency.trim().toUpperCase();
  if (!/^[A-Z]{3}$/.test(currency)) errors["price.currency"] = "Choose a currency.";
  const price = parseAmount(d.price, currency);
  if (!price.ok) errors["price.amount"] = price.message;
  let initial: AgreementBody["initial"];
  if (d.initial) {
    const p = parseAmount(d.initial_price, currency);
    if (!isDay(d.initial_day) || !/^\d{2}:\d{2}$/.test(d.initial_time)) {
      errors["initial.at"] = "Choose the first visit's day and time.";
    } else if (!p.ok) {
      errors["initial.price"] = p.message;
    } else {
      initial = {
        at: { local: `${d.initial_day}T${d.initial_time}:00`, zone: d.zone },
        price: { amount: p.value, currency },
      };
    }
  }
  if (d.starts_on !== "" && !isDay(d.starts_on)) errors.starts_on = "Choose a day.";
  if (d.ends_on !== "") {
    if (!isDay(d.ends_on)) errors.ends_on = "Choose a day.";
    else if (d.ends_on < (d.starts_on || d.first_day)) errors.ends_on = "It ends on or after the day it starts.";
  }
  if (Object.keys(errors).length > 0 || !price.ok) {
    return { ok: false, errors };
  }
  const address: Address = {
    country: d.country.trim().toUpperCase(),
    lines: lines.slice(0, MAX_ADDRESS_LINES),
    locality: optionalText(d.locality),
    region: optionalText(d.region),
    postal_code: optionalText(d.postal_code),
  };
  return {
    ok: true,
    body: {
      id: d.id,
      customer: d.customer_id ? { id: d.customer_id, name } : { name },
      address,
      ...(point ? { point } : {}),
      service: { name: service, duration_seconds: minutes * 60 },
      recurrence: { rule, starts: `${d.first_day}T${d.first_time}:00`, zone: d.zone, exclusions: [], additions: [] },
      ...(initial ? { initial } : {}),
      price: { amount: price.value, currency, per: d.per },
      ...(d.starts_on ? { starts_on: d.starts_on } : {}),
      ...(d.ends_on ? { ends_on: d.ends_on } : {}),
      ...(d.notes.trim() ? { notes: d.notes.trim() } : {}),
    },
  };
}

/**
 * A change to an agreement as a merge patch (PATCH): only what's different from the agreement as it was shown, since
 * sending its recurrence, service, place or price makes its unassigned visits again even unchanged. An end day cleared
 * is null, to run until cancelled. Empty when nothing changed.
 */
export function agreementPatch(before: Agreement, after: AgreementBody): Record<string, unknown> {
  const patch: Record<string, unknown> = {};
  const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
  if (after.customer.name !== before.customer.name) {
    patch.customer = before.customer.id
      ? { id: before.customer.id, name: after.customer.name }
      : { name: after.customer.name };
  }
  const address = (a: Address): Address => ({
    country: a.country,
    lines: a.lines,
    locality: a.locality || undefined,
    region: a.region || undefined,
    postal_code: a.postal_code || undefined,
  });
  if (!same(address(before.address), address(after.address))) patch.address = after.address;
  if (after.point && !same(before.point, after.point)) patch.point = after.point;
  if (!same(before.service, after.service)) patch.service = after.service;
  const rule = (r: Recurrence) => ({ rule: r.rule, starts: r.starts, zone: r.zone });
  if (!same(rule(before.recurrence), rule(after.recurrence))) {
    patch.recurrence = {
      ...after.recurrence,
      exclusions: before.recurrence.exclusions,
      additions: before.recurrence.additions,
    };
  }
  if (!same(before.price, after.price)) patch.price = after.price;
  if ((after.ends_on ?? null) !== before.ends_on) patch.ends_on = after.ends_on ?? null;
  if ((after.notes ?? "") !== before.notes) patch.notes = after.notes ?? "";
  return patch;
}

// ---- What's recorded at a visit ----

/** The most characters a completion's signature, a PNG's data URL, may have. */
export const MAX_SIGNATURE = 300_000;

/** Where the device was, from the browser's geolocation, as a record keeps it; nothing when it couldn't tell. */
export function recordedAt(
  at: Date,
  position?: { coords: { latitude: number; longitude: number; accuracy: number } } | null,
): Recorded {
  if (!position) {
    return { at: at.toISOString() };
  }
  const { latitude, longitude, accuracy } = position.coords;
  return {
    at: at.toISOString(),
    point: { latitude, longitude },
    ...(Number.isFinite(accuracy) && accuracy >= 0 ? { accuracy_meters: Math.round(accuracy * 10) / 10 } : {}),
  };
}

/** The body of POST /visits/{id}/events, as a phone's queue would replay it: its own ID, what, when and where. */
export type VisitEventBody = {
  id: string;
  kind: VisitEventKind;
  recorded: Recorded;
  note?: string;
  signed_by?: string;
  signature?: string;
};

/**
 * An event's body, or why it can't be sent: a skip says why; a signature comes only with a completion, as a PNG's
 * data URL no longer than the API takes.
 */
export function visitEventBody(input: {
  id: string;
  kind: VisitEventKind;
  recorded: Recorded;
  note?: string;
  signedBy?: string;
  signature?: string;
}): { ok: true; body: VisitEventBody } | { ok: false; field: string; message: string } {
  const note = input.note?.trim() ?? "";
  if (input.kind === "skipped" && note === "") {
    return { ok: false, field: "note", message: "Say why it's skipped." };
  }
  if (input.kind === "note" && note === "") {
    return { ok: false, field: "note", message: "Write the note." };
  }
  const signature = input.signature ?? "";
  const signedBy = input.signedBy?.trim() ?? "";
  if ((signature !== "" || signedBy !== "") && input.kind !== "completed") {
    return { ok: false, field: "signature", message: "Only a completion is signed." };
  }
  if (signature !== "" && !signature.startsWith("data:image/png;base64,")) {
    return { ok: false, field: "signature", message: "The signature is a PNG image." };
  }
  if (signature.length > MAX_SIGNATURE) {
    return {
      ok: false,
      field: "signature",
      message: "The signature is too detailed to send. Clear it and sign again.",
    };
  }
  if (signature !== "" && signedBy === "") {
    return { ok: false, field: "signed_by", message: "Give the signer's name." };
  }
  return {
    ok: true,
    body: {
      id: input.id,
      kind: input.kind,
      recorded: input.recorded,
      ...(note ? { note } : {}),
      ...(signedBy ? { signed_by: signedBy } : {}),
      ...(signature ? { signature } : {}),
    },
  };
}
