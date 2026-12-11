// A workspace's service agreements and the occurrences they promise, as the app shows them and builds what it sends
// (the Agreements app, services/agreements): the types the API answers, money from minor units, a recurrence in plain
// words and the rule a form builds, days and times in a zone, and the bodies that make and change an agreement for a
// customer at one of its places, providing one of the catalog's services. Each occurrence becomes a job in Field
// service, whose visits are lib/visits.ts's. Kept free of Next.js and React so node --test runs it as it is.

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
  /** the customer, Customers', and its name as it stood when the agreement was made or last changed */
  customer: { id: string; name: string };
  /** the place served, one of the customer's; null only for an agreement made before places were */
  place_id: string | null;
  /** the place's address and point, copied */
  address: Address;
  point: Point | null;
  /** the service, the catalog's (null only for one made before services were the catalog's), and a visit's length */
  service: { id: string | null; name: string; duration_seconds: number };
  recurrence: Recurrence;
  initial: { at: LocalTime; price: Amount } | null;
  price: Price;
  starts_on: string;
  ends_on: string | null;
  /** how far ahead its occurrences are made, in days */
  horizon_days: number;
  /** how far ahead each occurrence becomes a job in Field service, in days */
  job_horizon_days: number;
  /** the arrival window promised from each occurrence's time, in seconds, or null for none */
  arrival_window_seconds: number | null;
  status: AgreementStatus;
  status_reason: string | null;
  paused_until: string | null;
  notes: string;
  version: number;
  created_at: string;
  updated_at: string;
  deleted_at: string | null;
};

/**
 * Where an occurrence's promise stands: upcoming (made ahead, no job yet), open (a job in Field service, nobody
 * booked), booked (its visit assigned), completed, skipped (the customer called it off), missed (its window closed with
 * it undone) or cancelled (the agreement paused or ended).
 */
export type OccurrenceStatus = "upcoming" | "open" | "booked" | "completed" | "skipped" | "missed" | "cancelled";

/** One of an agreement's occurrences, a visit it promises, as the API answers it. */
export type Occurrence = {
  id: string;
  agreement_id: string;
  /** which of the recurrence's it is, by its original local time */
  occurrence: string;
  kind: "initial" | "recurring";
  due: LocalTime;
  due_at: string;
  duration_seconds: number;
  service_name: string;
  customer_name: string;
  address: Address;
  point: Point | null;
  /** what its visit costs, or null when the agreement is priced by period */
  price: Amount | null;
  status: OccurrenceStatus;
  /** why its last visit ended undone, from Field service's reasons, or null */
  status_reason: string | null;
  /** its job in Field service, or null while it's upcoming */
  job_id: string | null;
  visit_id: string | null;
  completed_at: string | null;
  version: number;
  created_at: string;
  updated_at: string;
  deleted_at: string | null;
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

export const OCCURRENCE_STATUSES: readonly OccurrenceStatus[] = [
  "upcoming",
  "open",
  "booked",
  "completed",
  "skipped",
  "missed",
  "cancelled",
];

const OCCURRENCE_STATUS_LABEL: Record<string, string> = {
  upcoming: "Upcoming",
  open: "Open",
  booked: "Booked",
  completed: "Completed",
  skipped: "Skipped",
  missed: "Missed",
  cancelled: "Cancelled",
};

/** An occurrence's status in words; one the app doesn't know as the API wrote it. */
export function occurrenceStatusLabel(status: string): string {
  return Object.hasOwn(OCCURRENCE_STATUS_LABEL, status) ? OCCURRENCE_STATUS_LABEL[status] : status;
}

/** Whether an occurrence is still owed: upcoming, open or booked, not yet completed, skipped, missed or cancelled. */
export function occurrenceOwed(status: string): boolean {
  return status === "upcoming" || status === "open" || status === "booked";
}

const REASON_LABEL: Record<string, string> = {
  no_access: "Couldn't get in",
  not_home: "Nobody was there",
  customer_declined: "The customer turned the work down",
  part_needed: "A part is needed",
  weather: "The weather",
  unsafe_condition: "It wasn't safe to work",
  technician_unavailable: "No technician was free",
  customer_asked: "The customer asked",
  expired: "Its time passed",
  address_not_found: "The address couldn't be found",
};

/** Why an occurrence's visit ended undone, in words; one the app doesn't know as the API wrote it. */
export function reasonLabel(reason: string): string {
  return Object.hasOwn(REASON_LABEL, reason) ? REASON_LABEL[reason] : reason;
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

/** An address on one line, without its country: what a list's row shows. */
export function addressLine(a: Address): string {
  const tail = [a.region, a.postal_code].filter(Boolean).join(" ");
  return [...a.lines.filter((l) => l.trim() !== ""), a.locality, tail].filter(Boolean).join(", ");
}

/** An address as it's written on an envelope, a line each, its country last. */
export function addressLines(a: Address): string[] {
  const place = [a.locality, [a.region, a.postal_code].filter(Boolean).join(" ")].filter(Boolean).join(", ");
  return [...a.lines.filter((l) => l.trim() !== ""), ...(place ? [place] : []), countryName(a.country)];
}

// ---- What's sent ----

/** How far ahead each occurrence becomes a job unless an agreement says, in days, and the most and least it may. */
export const JOB_HORIZON_DAYS = { default: 28, min: 7, max: 60 } as const;

/** The arrival window an agreement may promise, in minutes: 15 minutes to 12 hours. */
export const ARRIVAL_WINDOW_MINUTES = { min: 15, max: 720 } as const;

/**
 * What the form holds, as typed: the customer, one of its places and one of the catalog's services, chosen; the
 * strings its fields have; and the picker's choice. An empty visit length is the service's own; an empty arrival window
 * is none.
 */
export type AgreementDraft = {
  id: string;
  customer_id: string;
  place_id: string;
  service_id: string;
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
  /** how far ahead each occurrence becomes a job, in days */
  job_horizon_days: string;
  /** the arrival window promised, in minutes; empty for none */
  arrival_window_minutes: string;
  notes: string;
};

/** The body of POST /agreements, as the API takes it. */
export type AgreementBody = {
  id: string;
  customer: { id: string };
  place_id: string;
  /** the service, and a visit's length when it isn't the service's own */
  service: { id: string; duration_seconds?: number };
  recurrence: Recurrence;
  initial?: { at: LocalTime; price: Amount };
  price: Price;
  starts_on?: string;
  ends_on?: string;
  job_horizon_days: number;
  arrival_window_seconds?: number;
  notes?: string;
};

/** A whole number as typed, or NaN for anything else. */
const whole = (s: string) => (/^\s*\d+\s*$/.test(s) ? Number(s) : Number.NaN);

/**
 * The body a draft makes, or each field's problem by the name the API gives it (customer.id, recurrence), so a problem
 * the browser can see is said before anything is sent, where the API would say it too.
 */
export function agreementBody(
  d: AgreementDraft,
): { ok: true; body: AgreementBody } | { ok: false; errors: Record<string, string> } {
  const errors: Record<string, string> = {};
  if (d.customer_id === "") errors["customer.id"] = "Choose who the agreement is for.";
  else if (d.place_id === "") errors.place_id = "Choose where the visits are.";
  if (d.service_id === "") errors["service.id"] = "Choose what's done at each visit.";
  const minutes = d.duration_minutes.trim() === "" ? undefined : whole(d.duration_minutes);
  if (minutes !== undefined && !(minutes >= 1 && minutes <= 1440)) {
    errors["service.duration_seconds"] = "A visit takes 1 to 1,440 minutes.";
  }
  const horizon = whole(d.job_horizon_days);
  if (!(horizon >= JOB_HORIZON_DAYS.min && horizon <= JOB_HORIZON_DAYS.max)) {
    errors.job_horizon_days = `Jobs are made ${JOB_HORIZON_DAYS.min} to ${JOB_HORIZON_DAYS.max} days ahead.`;
  }
  const window = d.arrival_window_minutes.trim() === "" ? undefined : whole(d.arrival_window_minutes);
  if (window !== undefined && !(window >= ARRIVAL_WINDOW_MINUTES.min && window <= ARRIVAL_WINDOW_MINUTES.max)) {
    errors.arrival_window_seconds = `A window is ${ARRIVAL_WINDOW_MINUTES.min} to ${ARRIVAL_WINDOW_MINUTES.max} minutes, or empty for none.`;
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
  return {
    ok: true,
    body: {
      id: d.id,
      customer: { id: d.customer_id },
      place_id: d.place_id,
      service: { id: d.service_id, ...(minutes !== undefined ? { duration_seconds: minutes * 60 } : {}) },
      recurrence: { rule, starts: `${d.first_day}T${d.first_time}:00`, zone: d.zone, exclusions: [], additions: [] },
      ...(initial ? { initial } : {}),
      price: { amount: price.value, currency, per: d.per },
      ...(d.starts_on ? { starts_on: d.starts_on } : {}),
      ...(d.ends_on ? { ends_on: d.ends_on } : {}),
      job_horizon_days: horizon,
      ...(window !== undefined ? { arrival_window_seconds: window * 60 } : {}),
      ...(d.notes.trim() ? { notes: d.notes.trim() } : {}),
    },
  };
}

/**
 * A change to an agreement as a merge patch (PATCH): only what's different from the agreement as it was shown, since
 * sending its customer, place, service, recurrence, price or arrival window makes its occurrences still to come again
 * even unchanged. Another customer goes with one of its places, as the API asks. A visit length left empty is the
 * service's own, so with the same service it changes nothing. An end day or arrival window cleared is null. Empty when
 * nothing changed.
 */
export function agreementPatch(before: Agreement, after: AgreementBody): Record<string, unknown> {
  const patch: Record<string, unknown> = {};
  const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
  if (after.customer.id !== before.customer.id) {
    patch.customer = after.customer;
    patch.place_id = after.place_id;
  } else if (after.place_id !== before.place_id) {
    patch.place_id = after.place_id;
  }
  const duration = after.service.duration_seconds;
  if (
    after.service.id !== before.service.id ||
    (duration !== undefined && duration !== before.service.duration_seconds)
  ) {
    patch.service = after.service;
  }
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
  if (after.job_horizon_days !== before.job_horizon_days) patch.job_horizon_days = after.job_horizon_days;
  if ((after.arrival_window_seconds ?? null) !== before.arrival_window_seconds) {
    patch.arrival_window_seconds = after.arrival_window_seconds ?? null;
  }
  if ((after.notes ?? "") !== before.notes) patch.notes = after.notes ?? "";
  return patch;
}
