// A workspace's customers, as the app shows them and builds what it sends: the account a business bills, held by a
// person or an organization, with its places and the contacts who act for it (the Customers app, services/customers).
// Kept free of Next.js so node --test runs it as it is.

import type { ContactKind } from "./contacts.ts";

/** A customer as the API answers it. */
export type Customer = {
  id: string;
  /** who holds it: a person or an organization, one of the workspace's contacts */
  contact_id: string;
  kind: ContactKind;
  name: string;
  /** what it's billed in, ISO 4217, or null */
  currency: string | null;
  owner_id: string | null;
  version: number;
  created_at: string;
  updated_at: string;
  /** when it was deleted: null, except in a changes feed */
  deleted_at: string | null;
  created_by: string | null;
  updated_by: string | null;
};

/** An address in its country's shape: lines, then the levels the country has. */
export type Address = {
  country: string;
  lines: string[];
  dependent_locality: string | null;
  locality: string | null;
  region: string | null;
  postal_code: string | null;
  sorting_code: string | null;
};

/** A place where work happens for a customer, apart from where it's billed. */
export type Place = {
  id: string;
  customer_id: string;
  label: string;
  address: Address;
  /** where to go on the map: a person's entrance pin, or its address's point; null when that isn't known */
  point: { latitude: number; longitude: number } | null;
  /** the address it's at in Places, once it's resolved there */
  address_id: string | null;
  /** how good the point is, and where it came from: person_pin for a person's pin */
  point_precision: string | null;
  point_source: string | null;
  /** the IANA time zone at the point */
  zone: string | null;
  notes: string | null;
  version: number;
  created_at: string;
  updated_at: string;
  /** when it was deleted: null, except in a changes feed */
  deleted_at: string | null;
};

/** A contact acting for a customer, in one role. */
export type CustomerRole = {
  id: string;
  customer_id: string;
  contact_id: string;
  role: string;
  created_at: string;
  created_by: string | null;
};

/** The roles a contact can hold on a customer, in the order a menu lists them. */
export const CUSTOMER_ROLES = ["primary", "admin", "billing", "authorized", "read_only"] as const;

const ROLE_LABEL: Record<string, string> = {
  primary: "Primary contact",
  admin: "Admin",
  billing: "Billing",
  authorized: "Authorized",
  read_only: "Read-only",
};

const ROLE_DESCRIPTION: Record<string, string> = {
  primary: "The one to talk to first.",
  admin: "Manages who else acts for the customer.",
  billing: "Sees invoices and pays them.",
  authorized: "Places orders, opens cases and approves work.",
  read_only: "Sees what the customer has, and changes nothing.",
};

/** A role as people read it ("Billing"); one the app doesn't know yet as the API wrote it. */
export function roleLabel(role: string): string {
  return Object.hasOwn(ROLE_LABEL, role) ? ROLE_LABEL[role] : role;
}

/** What a role lets its contact do, in a line; nothing for one the app doesn't know. */
export function roleDescription(role: string): string {
  return Object.hasOwn(ROLE_DESCRIPTION, role) ? ROLE_DESCRIPTION[role] : "";
}

/** The most lines an address keeps. */
export const MAX_ADDRESS_LINES = 5;

// Every country and territory ISO 3166-1 gives a code, for the address form's country.
const COUNTRY_CODES =
  "AD AE AF AG AI AL AM AO AQ AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BV BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HM HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TF TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG UM US UY UZ VA VC VE VG VI VN VU WF WS YE YT ZA ZM ZW".split(
    " ",
  );

const regions = new Intl.DisplayNames(["en"], { type: "region" });

/** A country's name in English, from its code; the code itself when it isn't one. */
export function countryName(code: string): string {
  try {
    return regions.of(code) ?? code;
  } catch {
    return code;
  }
}

/** Every country, by name, for a select: its code and its name. */
export const COUNTRIES: readonly { code: string; name: string }[] = COUNTRY_CODES.map((code) => ({
  code,
  name: countryName(code),
})).sort((a, b) => a.name.localeCompare(b.name, "en"));

/** Whether a code is a country the form offers. */
export function isCountry(code: string): boolean {
  return COUNTRY_CODES.includes(code);
}

/**
 * An address as it's written on an envelope, a line each: its lines, then the locality line (dependent locality,
 * locality, region and postal code, as most countries order them), then the country.
 */
export function addressLines(a: Address): string[] {
  const out = [...a.lines.filter((l) => l.trim() !== "")];
  if (a.dependent_locality) {
    out.push(a.dependent_locality);
  }
  const place = [a.locality, [a.region, a.postal_code].filter(Boolean).join(" ")].filter(Boolean).join(", ");
  if (place) {
    out.push(a.sorting_code ? `${place} ${a.sorting_code}` : place);
  }
  out.push(countryName(a.country));
  return out;
}

/** An address on one line: what a list's row shows. */
export function addressLine(a: Address): string {
  return addressLines(a).join(", ");
}

/** A text field as the API takes it: trimmed, and null when it's empty. */
export function optional(value: FormDataEntryValue | null): string | null {
  const s = typeof value === "string" ? value.trim() : "";
  return s === "" ? null : s;
}

/** An address from a form's fields: country, line (repeated), locality, region, postal_code. */
export function addressFrom(form: FormData): Address {
  return {
    country: String(form.get("country") ?? "")
      .trim()
      .toUpperCase(),
    lines: form
      .getAll("line")
      .map((l) => String(l).trim())
      .filter((l) => l !== "")
      .slice(0, MAX_ADDRESS_LINES),
    dependent_locality: optional(form.get("dependent_locality")),
    locality: optional(form.get("locality")),
    region: optional(form.get("region")),
    postal_code: optional(form.get("postal_code")),
    sorting_code: null,
  };
}

/** Every currency the runtime knows, ISO 4217, for a select: its code and its name. */
export function currencies(): { code: string; name: string }[] {
  const names = new Intl.DisplayNames(["en"], { type: "currency" });
  return Intl.supportedValuesOf("currency").map((code) => ({ code, name: names.of(code) ?? code }));
}

/** A currency as people read it: "USD, US Dollar". */
export function currencyLabel(code: string): string {
  try {
    const name = new Intl.DisplayNames(["en"], { type: "currency" }).of(code);
    return name && name !== code ? `${code}, ${name}` : code;
  } catch {
    return code;
  }
}
