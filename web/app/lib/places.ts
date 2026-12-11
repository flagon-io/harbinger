import { type Address, MAX_ADDRESS_LINES } from "./customers.ts";

// Capturing an address, as Places has it (docs/engineering/places.md): suggestions while someone types, the address
// in its country's shape, then where it is on the map, with how good that is, and a person's entrance pin within the
// radius the address's point allows.

/** An address as Places takes and answers it: every part a string, "" where it has none. */
export type Entered = {
  country: string;
  lines: string[];
  unit?: string;
  dependent_locality?: string;
  locality?: string;
  region?: string;
  postal_code?: string;
  sorting_code?: string;
};

/** One address suggested while someone types. */
export type Suggestion = {
  address: Entered;
  place_ref: string | null;
  source: string;
};

/** The suggestions for what's been typed, and what the geocoder's data asks shown beside them. */
export type Suggestions = { suggestions: Suggestion[]; attribution: string };

/** A point on the map, in WGS 84 degrees. */
export type Point = { latitude: number; longitude: number };

/** How closely a point places its address, finest first. */
export const PRECISIONS = ["rooftop", "parcel", "street", "locality", "postal_code"] as const;
export type Precision = (typeof PRECISIONS)[number];

/** An address in Places: its stored point, if it has one yet, and how far a pin may move from it. */
export type PlacedAddress = {
  id: string;
  location: { point: Point; precision: Precision; source: string; geocoded_at: string } | null;
  pin_radius_metres: number;
  zone: string | null;
  validation: string;
};

/** The fewest characters suggestions are asked for: fewer match too much to help. */
export const MIN_QUERY = 3;

/** The query string for suggestions for q, in country, or null when there's too little typed to ask. */
export function suggestionsQuery(q: string, country?: string): string | null {
  const text = q.trim().replace(/\s+/g, " ");
  if (text.length < MIN_QUERY) {
    return null;
  }
  const params = new URLSearchParams({ q: text.slice(0, 200) });
  if (country && /^[A-Za-z]{2}$/.test(country)) {
    params.set("country", country.toUpperCase());
  }
  return params.toString();
}

/** A suggestion on one line, as a list shows it: its lines, then its town, region and postal code. */
export function suggestionLine(s: Suggestion): string {
  const a = s.address;
  const street = [...a.lines, a.unit ?? ""].filter((l) => l !== "").join(", ");
  const rest = [a.locality, [a.region, a.postal_code].filter(Boolean).join(" ")].filter(Boolean).join(", ");
  return [street, rest].filter((p) => p !== "").join(", ");
}

const orNull = (s: string | undefined): string | null => (s && s.trim() !== "" ? s.trim() : null);

/** A suggestion as a form's address: its unit, where it has one, the line after the street's. */
export function suggestionAddress(s: Suggestion): Address {
  const a = s.address;
  return {
    country: a.country.toUpperCase(),
    lines: [...a.lines, a.unit ?? ""].filter((l) => l.trim() !== "").slice(0, MAX_ADDRESS_LINES),
    dependent_locality: orNull(a.dependent_locality),
    locality: orNull(a.locality),
    region: orNull(a.region),
    postal_code: orNull(a.postal_code),
    sorting_code: orNull(a.sorting_code),
  };
}

/** A form's address as Places takes it. */
export function enteredFrom(a: Address): Entered {
  return {
    country: a.country,
    lines: a.lines,
    dependent_locality: a.dependent_locality ?? "",
    locality: a.locality ?? "",
    region: a.region ?? "",
    postal_code: a.postal_code ?? "",
    sorting_code: a.sorting_code ?? "",
  };
}

/** How closely a point places its address, in words; a precision the app doesn't know as the API wrote it. */
export function precisionLabel(p: string): string {
  switch (p) {
    case "rooftop":
      return "To the building";
    case "parcel":
      return "To the lot";
    case "street":
      return "To the street";
    case "locality":
      return "To the town";
    case "postal_code":
      return "To the postal code";
    default:
      return p;
  }
}

/** Whether a point is close enough to route to: street or finer. */
export function routable(p: string): boolean {
  return p === "rooftop" || p === "parcel" || p === "street";
}

/** A point written for people: degrees to six decimals, about 11 cm. */
export function pointLabel(p: Point): string {
  return `${p.latitude.toFixed(6)}, ${p.longitude.toFixed(6)}`;
}

/** The distance between two points, in metres, along the earth's surface. */
export function distanceMetres(a: Point, b: Point): number {
  const r = 6371008.8;
  const rad = (d: number) => (d * Math.PI) / 180;
  const dLat = rad(b.latitude - a.latitude);
  const dLng = rad(b.longitude - a.longitude);
  const h = Math.sin(dLat / 2) ** 2 + Math.cos(rad(a.latitude)) * Math.cos(rad(b.latitude)) * Math.sin(dLng / 2) ** 2;
  return 2 * r * Math.asin(Math.min(1, Math.sqrt(h)));
}

/**
 * Whether a pin may stand for an address: anywhere when the address has no point, or one too coarse to hold a pin
 * (a radius of 0); within its radius of the point otherwise. The API checks it again, and refuses one too far.
 */
export function pinFits(pin: Point, address: PlacedAddress): boolean {
  if (!address.location || address.pin_radius_metres <= 0) {
    return true;
  }
  return distanceMetres(pin, address.location.point) <= address.pin_radius_metres;
}

/**
 * The pin a form holds, in pin_latitude and pin_longitude: null when both are empty, "invalid" when either is missing
 * or isn't a latitude or longitude.
 */
export function pinFrom(form: FormData): Point | null | "invalid" {
  const lat = String(form.get("pin_latitude") ?? "").trim();
  const lng = String(form.get("pin_longitude") ?? "").trim();
  if (lat === "" && lng === "") {
    return null;
  }
  const latitude = Number(lat);
  const longitude = Number(lng);
  if (
    lat === "" ||
    lng === "" ||
    !Number.isFinite(latitude) ||
    !Number.isFinite(longitude) ||
    Math.abs(latitude) > 90 ||
    Math.abs(longitude) > 180
  ) {
    return "invalid";
  }
  return { latitude, longitude };
}

/**
 * What a place's save sends of its point: the pin, when there is one; null, to put the place back on its address's
 * point, when it had a pin and it's been cleared; nothing otherwise, so the place stays where its address puts it.
 */
export function pointBody(pin: Point | null, hadPin: boolean): { point?: Point | null } {
  if (pin) {
    return { point: pin };
  }
  return hadPin ? { point: null } : {};
}
