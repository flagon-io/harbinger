// Money as the API writes it (internal/money), and as people read and type it. Kept free of Next.js so node --test runs
// it as it is.
//
// An Amount is a whole number of its currency's minor unit (1999 is $19.99 in USD, ¥1,999 in JPY). A Rate is a price
// per unit, its amount an exact decimal string of minor units ("12500" is $125.00; "0.35" is 0.35 of a cent), so a
// price can be finer than a cent. People type and read major units ($125.00): the two are moved between by shifting
// the decimal point, as text, so nothing is ever rounded on the way. A Number is made only to show a price, never to
// keep or send one.

/** An amount of money: a whole number of its currency's minor unit, and the currency's ISO 4217 code. */
export type Amount = { amount: number; currency: string };

/** A price per unit: an exact decimal string of the currency's minor unit, its code, and the unit (lib/money's UNITS). */
export type Rate = { amount: string; currency: string; per: string };

// How many places each currency's minor unit is, where it isn't two (internal/money's table).
const EXPONENTS: Record<string, number> = {
  BHD: 3,
  IQD: 3,
  JOD: 3,
  KWD: 3,
  LYD: 3,
  OMR: 3,
  TND: 3,
  CLF: 4,
  UYW: 4,
  BIF: 0,
  CLP: 0,
  DJF: 0,
  GNF: 0,
  ISK: 0,
  JPY: 0,
  KMF: 0,
  KRW: 0,
  PYG: 0,
  RWF: 0,
  UGX: 0,
  UYI: 0,
  VND: 0,
  VUV: 0,
  XAF: 0,
  XOF: 0,
  XPF: 0,
};

/** How many places past the minor unit a rate's amount may go: the API's limit. */
export const EXTRA_PLACES = 12;

/** How many decimal places a currency's minor unit is: 2 for USD, 0 for JPY, 3 for KWD. */
export function exponent(currency: string): number {
  return Object.hasOwn(EXPONENTS, currency) ? EXPONENTS[currency] : 2;
}

/** Whether s is a currency's code as the API takes one: three capital letters. */
export function isCurrency(s: string): boolean {
  return /^[A-Z]{3}$/.test(s);
}

/** The workspace's currency, which every form starts from: USD, until a workspace can set its own. */
export const WORKSPACE_CURRENCY = "USD";

/**
 * A record's currency where it's worth saying: only one that differs from the workspace's (a customer billed in CAD
 * among ones in USD), so a list isn't a column of the same three letters. Undefined for none, or the workspace's own.
 */
export function otherCurrency(currency: string | null | undefined, workspace = WORKSPACE_CURRENCY): string | undefined {
  return currency && currency !== workspace ? currency : undefined;
}

/** The currencies a form offers, the commonest first; any other an item has is offered too. */
export const CURRENCIES = [
  "USD",
  "CAD",
  "EUR",
  "GBP",
  "AUD",
  "NZD",
  "MXN",
  "BRL",
  "CHF",
  "SEK",
  "NOK",
  "DKK",
  "PLN",
  "JPY",
  "CNY",
  "HKD",
  "SGD",
  "INR",
  "ZAR",
  "AED",
] as const;

/** A decimal as text: its whole digits and its fraction's, or undefined when it isn't one ("12", "12.5", ".5"). */
function decimal(s: string): { whole: string; fraction: string } | undefined {
  const m = /^(\d*)(?:\.(\d*))?$/.exec(s.trim().replaceAll(",", ""));
  if (!m || (m[1] === "" && (m[2] ?? "") === "")) {
    return undefined;
  }
  return { whole: m[1], fraction: m[2] ?? "" };
}

/** A decimal written shortest: no leading zeros but one before the point, no trailing zeros after it, no bare point. */
function shortest(whole: string, fraction: string): string {
  const w = whole.replace(/^0+(?=\d)/, "") || "0";
  const f = fraction.replace(/0+$/, "");
  return f === "" ? w : `${w}.${f}`;
}

/**
 * A price people typed, in major units ("125.5"), as the API's minor units ("12550"): exact, the decimal point moved
 * as text. Undefined for anything that isn't a decimal, or that has more places than the API keeps (the currency's,
 * and 12 more).
 */
export function majorToMinor(major: string, currency: string): string | undefined {
  const d = decimal(major);
  const places = exponent(currency);
  if (!d || d.fraction.replace(/0+$/, "").length > places + EXTRA_PLACES) {
    return undefined;
  }
  const fraction = d.fraction.padEnd(places, "0");
  return shortest(d.whole + fraction.slice(0, places), fraction.slice(places));
}

/**
 * A price in the API's minor units ("12550"), as people read and type it in major units ("125.50"): exact, with the
 * currency's places at least, and more only as the price has them. Undefined for anything that isn't a decimal.
 */
export function minorToMajor(minor: string, currency: string): string | undefined {
  const d = decimal(minor);
  if (!d) {
    return undefined;
  }
  const places = exponent(currency);
  const whole = d.whole.padStart(places + 1, "0");
  const cut = whole.length - places;
  const fraction = (whole.slice(cut) + d.fraction).replace(/0+$/, "").padEnd(places, "0");
  const w = whole.slice(0, cut).replace(/^0+(?=\d)/, "");
  return fraction === "" ? w : `${w}.${fraction}`;
}

/** A major-unit amount, as text, in the currency's way of writing it in this locale: "$125.00", "¥1,999". */
function formatMajor(major: string, currency: string, locale: string): string {
  const places = exponent(currency);
  const shown = Math.min(20, Math.max(places, major.split(".")[1]?.length ?? 0));
  try {
    return new Intl.NumberFormat(locale, {
      style: "currency",
      currency,
      minimumFractionDigits: places,
      maximumFractionDigits: shown,
    }).format(Number(major));
  } catch {
    // A code Intl doesn't take: the number, then the code.
    return `${Number(major).toLocaleString(locale, { minimumFractionDigits: places, maximumFractionDigits: shown })} ${currency}`;
  }
}

/** An Amount as people read it: 12500 USD as "$125.00", 1999 JPY as "¥1,999". */
export function formatAmount(amount: Amount, locale = "en-US"): string {
  const sign = amount.amount < 0 ? "-" : "";
  const major = minorToMajor(String(Math.abs(Math.trunc(amount.amount))), amount.currency) ?? "0";
  return sign + formatMajor(major, amount.currency, locale);
}

/** A unit of what's priced: its key, as the API names it, and how a price reads it, short. */
export type Unit = { key: string; label: string; name: string };

/** The core's units (internal/money's Units), in its order: each with its short label and its name. */
export const UNITS: readonly Unit[] = [
  { key: "each", label: "each", name: "Each" },
  { key: "minute", label: "min", name: "Minute" },
  { key: "hour", label: "hour", name: "Hour" },
  { key: "day", label: "day", name: "Day" },
  { key: "week", label: "week", name: "Week" },
  { key: "gram", label: "g", name: "Gram (g)" },
  { key: "kilogram", label: "kg", name: "Kilogram (kg)" },
  { key: "tonne", label: "t", name: "Tonne (t)" },
  { key: "ounce", label: "oz", name: "Ounce (oz)" },
  { key: "pound", label: "lb", name: "Pound (lb)" },
  { key: "millimeter", label: "mm", name: "Millimeter (mm)" },
  { key: "centimeter", label: "cm", name: "Centimeter (cm)" },
  { key: "meter", label: "m", name: "Meter (m)" },
  { key: "kilometer", label: "km", name: "Kilometer (km)" },
  { key: "inch", label: "in", name: "Inch (in)" },
  { key: "foot", label: "ft", name: "Foot (ft)" },
  { key: "yard", label: "yd", name: "Yard (yd)" },
  { key: "mile", label: "mi", name: "Mile (mi)" },
  { key: "square_meter", label: "m²", name: "Square meter (m²)" },
  { key: "square_foot", label: "sq ft", name: "Square foot (sq ft)" },
  { key: "acre", label: "acre", name: "Acre" },
  { key: "hectare", label: "ha", name: "Hectare (ha)" },
  { key: "milliliter", label: "mL", name: "Milliliter (mL)" },
  { key: "liter", label: "L", name: "Liter (L)" },
  { key: "cubic_meter", label: "m³", name: "Cubic meter (m³)" },
  { key: "fluid_ounce", label: "fl oz", name: "Fluid ounce (fl oz)" },
  { key: "gallon", label: "gal", name: "Gallon (gal)" },
];

/** The units most prices are per, which a form offers first. */
export const COMMON_UNITS = ["each", "hour", "day", "foot", "square_foot", "pound", "gallon"] as const;

/** A unit as a price reads it ("hour", "sq ft"); one the app doesn't know yet as the API wrote it. */
export function unitLabel(key: string): string {
  return UNITS.find((u) => u.key === key)?.label ?? key;
}

/** A unit's name, as a form lists it ("Square foot (sq ft)"); one the app doesn't know yet as the API wrote it. */
export function unitName(key: string): string {
  return UNITS.find((u) => u.key === key)?.name ?? key;
}

/** A price per unit as people read it: "$125.00 each", "$95.00 / hour", "$0.0035 / sq ft". */
export function formatRate(rate: Rate, locale = "en-US"): string {
  const major = minorToMajor(rate.amount, rate.currency);
  const price = major === undefined ? `${rate.amount} ${rate.currency}` : formatMajor(major, rate.currency, locale);
  return rate.per === "each" ? `${price} each` : `${price} / ${unitLabel(rate.per)}`;
}
