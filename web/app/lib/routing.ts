// The Field service app's routes, as its pages show them: territories (an area its technicians work on given weekdays,
// from a depot) and route plans (a day's stops ordered into each technician's route, and those it couldn't place, with
// why), from the routing service (GET/POST .../territories and .../route-plans). What a page shows is shaped here: the
// forms' bodies, the plans' totals and the maps' areas, lines and points. Kept free of Next.js and React, so node
// --test runs it as it is.

import type { MapArea, MapLine, MapPoint, Position } from "@harbinger/ui/lib/map-shapes";

import { formatMinutes, formatTime, isDate, localAt, minutesOf } from "./zoned.ts";

/** A place on the map, as the API writes one: longitude, then latitude, WGS 84. */
export type Point = { longitude: number; latitude: number };

/** An area as GeoJSON's polygon: its outer ring, then any holes, each closed. */
export type Polygon = { type: "Polygon"; coordinates: Position[][] };

export type Territory = {
  id: string;
  name: string;
  /** its color on the map, #rrggbb */
  color: string;
  postal_codes: string[];
  area: Polygon | null;
  /** ISO weekdays, 1 Monday to 7 Sunday */
  route_days: number[];
  technician_ids: string[];
  depot: Point | null;
  version: number;
  created_at: string;
  updated_at: string;
  deleted_at: string | null;
};

/** A window a stop must start in, local to the plan's zone, where the work has one. */
export type StopWindow = { start: string; end: string };

/**
 * A stop on a route: a Field service job's visit. A fixed one (locked, or under way) was kept where it was, and
 * applying leaves it as it is. Its window and skills are shown where the API gives them.
 */
export type PlanStop = {
  position: number;
  job_id: string;
  job_version: number;
  summary: string;
  customer_name: string;
  address: string;
  point: Point;
  fixed: boolean;
  arrival: string;
  start: string;
  departure: string;
  /** the start, local to the plan's zone */
  local: string;
  travel_seconds: number;
  distance_meters: number;
  duration_seconds: number;
  window?: StopWindow | null;
  skills?: string[] | null;
};

/** A break in a route's day, from the gaps in its calendar's hours. */
export type PlanBreak = { start: string; end: string };

/** One resource's day: a member's (technician_id) or another resource's, from their home or the depot and back. */
export type PlanRoute = {
  resource_id: string;
  technician_id: string | null;
  name: string;
  start: Point;
  departure: string;
  return: string;
  travel_seconds: number;
  distance_meters: number;
  service_seconds: number;
  waiting_seconds: number;
  breaks: PlanBreak[];
  stops: PlanStop[];
};

/** A visit a plan couldn't place, or its application left as it was, with why. */
export type PlanUnassigned = {
  job_id: string;
  customer_name: string;
  address: string;
  /** why, in words a person reads */
  reason: string;
  window?: StopWindow | null;
  skills?: string[] | null;
};

/** Someone asked for who isn't on the road that day, with why. */
export type PlanOff = {
  technician_id: string | null;
  resource_id: string | null;
  name: string;
  reason: string;
};

export type RoutePlan = {
  id: string;
  day: string;
  zone: string;
  territory_id: string | null;
  technician_ids: string[];
  resource_ids: string[];
  depot: Point;
  shift_start: string;
  shift_end: string;
  applied: boolean;
  applied_at: string | null;
  travel: "roads" | "straight_lines";
  routes: PlanRoute[];
  unassigned: PlanUnassigned[];
  off: PlanOff[];
  skipped: PlanUnassigned[];
  created_at: string;
};

// ---- Paths ----

const workspace = (id: string) => `/workspaces/${encodeURIComponent(id)}`;

/** The workspace's territories, or one of them. */
export function territoriesPath(workspaceId: string, territoryId?: string): string {
  return `${workspace(workspaceId)}/territories${territoryId ? `/${encodeURIComponent(territoryId)}` : ""}`;
}

/** The workspace's route plans, or one of them. */
export function routePlansPath(workspaceId: string, planId?: string): string {
  return `${workspace(workspaceId)}/route-plans${planId ? `/${encodeURIComponent(planId)}` : ""}`;
}

/** A query string from what's set, in order; empty when nothing is. */
export function query(params: Record<string, string | number | undefined>): string {
  const q = new URLSearchParams();
  for (const [name, value] of Object.entries(params)) {
    if (value !== undefined && value !== "") q.set(name, String(value));
  }
  const s = q.toString();
  return s ? `?${s}` : "";
}

// ---- Words ----

/** The weekdays, as the API numbers them (ISO: 1 Monday to 7 Sunday), and their names. */
export const WEEKDAYS: readonly (readonly [number, string, string])[] = [
  [1, "Monday", "Mon"],
  [2, "Tuesday", "Tue"],
  [3, "Wednesday", "Wed"],
  [4, "Thursday", "Thu"],
  [5, "Friday", "Fri"],
  [6, "Saturday", "Sat"],
  [7, "Sunday", "Sun"],
];

/** The days a territory is worked, in words: "Tue and Thu", "Every weekday", "Every day", or "No route days". */
export function routeDaysLabel(days: readonly number[]): string {
  const sorted = [...new Set(days)].filter((d) => d >= 1 && d <= 7).sort((a, b) => a - b);
  if (sorted.length === 0) return "No route days";
  if (sorted.length === 7) return "Every day";
  if (sorted.join() === "1,2,3,4,5") return "Every weekday";
  const names = sorted.map((d) => WEEKDAYS[d - 1]![2]);
  return names.length === 1 ? names[0]! : `${names.slice(0, -1).join(", ")} and ${names.at(-1)}`;
}

/** A member's name, from the members listed, or what to call one who isn't. */
export function memberName(members: readonly { id: string; name: string | null; email: string }[], id: string): string {
  const m = members.find((x) => x.id === id);
  return m ? m.name || m.email : "A former member";
}

/** A length of time, for people: "45 min", "1 h", "2 h 5 min". */
export function durationLabel(seconds: number): string {
  const minutes = Math.round(seconds / 60);
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  if (h === 0) return `${m} min`;
  return m === 0 ? `${h} h` : `${h} h ${m} min`;
}

/** A distance, for people: miles where the locale's country counts them (the US, the UK), kilometres elsewhere. */
export function distanceLabel(meters: number, locale = "en-US"): string {
  const region = new Intl.Locale(locale).maximize().region ?? "";
  const miles = ["US", "GB", "LR", "MM"].includes(region);
  const value = miles ? meters / 1609.344 : meters / 1000;
  return new Intl.NumberFormat(locale, {
    style: "unit",
    unit: miles ? "mile" : "kilometer",
    maximumFractionDigits: value < 100 ? 1 : 0,
  }).format(value);
}

/** An instant's time of day in the plan's zone, for people: "8:25 AM". */
export function clockIn(instant: string, zone: string, locale = "en-US"): string {
  const ms = Date.parse(instant);
  return Number.isNaN(ms) ? instant : formatTime(localAt(ms, zone), locale);
}

/**
 * A stop's window, in words, where it has one: "9:00 AM to 11:00 AM". Its ends may be times of day (09:00), local
 * dates and times, or instants, read in the plan's zone.
 */
export function windowLabel(window: StopWindow | null | undefined, zone: string, locale = "en-US"): string | null {
  if (!window) return null;
  const at = (t: string) => {
    const minutes = minutesOf(t);
    if (minutes !== undefined) return formatMinutes(minutes, locale);
    if (/(?:[zZ]|[+-]\d{2}:\d{2})$/.test(t)) return clockIn(t, zone, locale);
    try {
      return formatTime(t, locale);
    } catch {
      return t;
    }
  };
  return `${at(window.start)} to ${at(window.end)}`;
}

/** What a stop needs of whoever does it, where it says: "Needs lift, ladder". */
export function skillsLabel(skills: readonly string[] | null | undefined): string | null {
  return skills && skills.length > 0 ? `Needs ${skills.join(", ")}` : null;
}

/** How a plan measured travel, in words. */
export function travelLabel(travel: RoutePlan["travel"]): string {
  return travel === "roads" ? "Travel on real roads" : "Travel as the crow flies: no routing engine is set up";
}

// ---- Totals ----

export type Totals = {
  stops: number;
  travelSeconds: number;
  distanceMeters: number;
  serviceSeconds: number;
  waitingSeconds: number;
  /** from leaving the depot to being back, in all */
  workdaySeconds: number;
};

/** One route's totals: its stops, driving, distance, time at stops, waiting, and its day from depot to depot. */
export function routeTotals(route: PlanRoute): Totals {
  const span = Date.parse(route.return) - Date.parse(route.departure);
  return {
    stops: route.stops.length,
    travelSeconds: route.travel_seconds,
    distanceMeters: route.distance_meters,
    serviceSeconds: route.service_seconds,
    waitingSeconds: route.waiting_seconds,
    workdaySeconds: Number.isFinite(span) && span > 0 ? Math.round(span / 1000) : 0,
  };
}

/** A plan's totals, every route's added up, and how many it couldn't place. */
export function planTotals(plan: Pick<RoutePlan, "routes" | "unassigned">): Totals & { unassigned: number } {
  const sum: Totals = {
    stops: 0,
    travelSeconds: 0,
    distanceMeters: 0,
    serviceSeconds: 0,
    waitingSeconds: 0,
    workdaySeconds: 0,
  };
  for (const route of plan.routes) {
    const t = routeTotals(route);
    for (const k of Object.keys(sum) as (keyof Totals)[]) sum[k] += t[k];
  }
  return { ...sum, unassigned: plan.unassigned.length };
}

/** A route's totals in a line: "6 stops · 2 h 1 min driving · 52.3 mi · 8:10 AM to 4:40 PM". */
export function totalsLine(route: PlanRoute, zone: string, locale = "en-US"): string {
  const t = routeTotals(route);
  const parts = [
    `${t.stops} ${t.stops === 1 ? "stop" : "stops"}`,
    `${durationLabel(t.travelSeconds)} driving`,
    distanceLabel(t.distanceMeters, locale),
    `${clockIn(route.departure, zone, locale)} to ${clockIn(route.return, zone, locale)}`,
  ];
  if (t.waitingSeconds >= 60) parts.push(`${durationLabel(t.waitingSeconds)} waiting`);
  return parts.join(" · ");
}

/**
 * How a plan compares with the one in force: more or fewer stops placed, and more or less driving, in words, each
 * only where it differs. Null without one to compare with.
 */
export function comparedWith(
  plan: Pick<RoutePlan, "routes" | "unassigned">,
  current: Pick<RoutePlan, "routes" | "unassigned"> | null,
  locale = "en-US",
): string | null {
  if (!current) return null;
  const a = planTotals(plan);
  const b = planTotals(current);
  const parts: string[] = [];
  const placed = a.stops - b.stops;
  if (placed !== 0)
    parts.push(
      `${Math.abs(placed)} ${Math.abs(placed) === 1 ? "stop" : "stops"} ${placed > 0 ? "more" : "fewer"} placed`,
    );
  const drive = a.travelSeconds - b.travelSeconds;
  if (Math.abs(drive) >= 60) parts.push(`${durationLabel(Math.abs(drive))} ${drive > 0 ? "more" : "less"} driving`);
  const distance = a.distanceMeters - b.distanceMeters;
  if (Math.abs(distance) >= 100)
    parts.push(`${distanceLabel(Math.abs(distance), locale)} ${distance > 0 ? "farther" : "shorter"}`);
  return parts.length > 0 ? `Against the plan in force: ${parts.join(", ")}.` : "The same as the plan in force.";
}

// ---- The map ----

/** The colors routes are drawn in, one a technician, from the theme's chart tokens, in turn. */
export function routeColor(index: number): string {
  return `var(--chart-${(index % 5) + 1})`;
}

const position = (p: Point): Position => [p.longitude, p.latitude];

const same = (a: Point, b: Point) => a.longitude === b.longitude && a.latitude === b.latitude;

/** Each route as a line: from where its day starts (its home, or the depot), through its stops in order, and back. */
export function planLines(plan: Pick<RoutePlan, "routes">): MapLine[] {
  return plan.routes.map((route, i) => ({
    id: `route-${route.resource_id}`,
    positions: [position(route.start), ...route.stops.map((s) => position(s.point)), position(route.start)],
    color: routeColor(i),
    title: `${route.name}'s route`,
  }));
}

/**
 * What the map marks: the depot, each home a route starts from that isn't it, and every stop, numbered in its route
 * and colored as it; a fixed stop says it's kept where it was.
 */
export function planPoints(plan: Pick<RoutePlan, "routes" | "depot">): MapPoint[] {
  const depot: MapPoint = {
    id: "depot",
    position: position(plan.depot),
    title: "The depot",
    label: "D",
    kind: "depot",
  };
  const homes: MapPoint[] = plan.routes.flatMap((route, i) =>
    same(route.start, plan.depot)
      ? []
      : [
          {
            id: `home-${route.resource_id}`,
            position: position(route.start),
            title: `Where ${route.name}'s day starts`,
            label: "H",
            kind: "depot" as const,
            color: routeColor(i),
          },
        ],
  );
  return [
    depot,
    ...homes,
    ...plan.routes.flatMap((route, i) =>
      route.stops.map((stop) => ({
        id: `stop-${route.resource_id}-${stop.position}`,
        position: position(stop.point),
        title: `${route.name}'s stop ${stop.position}: ${stop.customer_name}, ${stop.address}${stop.fixed ? " (kept where it was)" : ""}`,
        label: String(stop.position),
        color: routeColor(i),
      })),
    ),
  ];
}

/** Each territory's drawn area, in its color. A territory of postal codes alone has none to draw. */
export function territoryAreas(territories: readonly Territory[]): MapArea[] {
  return territories.flatMap((t) =>
    t.area && t.area.coordinates.length > 0
      ? [{ id: t.id, rings: t.area.coordinates, color: t.color, title: t.name }]
      : [],
  );
}

/** Each territory's depot, square, in its color. */
export function territoryDepots(territories: readonly Territory[]): MapPoint[] {
  return territories.flatMap((t) =>
    t.depot
      ? [
          {
            id: `depot-${t.id}`,
            position: position(t.depot),
            title: `${t.name}'s depot`,
            label: "D",
            color: t.color,
            kind: "depot" as const,
          },
        ]
      : [],
  );
}

// ---- Forms ----

export type FieldErrors = Record<string, string>;

/** A territory as the API takes it to make one, or to change one (every field, as a merge patch replaces each). */
export type TerritoryBody = {
  id?: string;
  name: string;
  color: string;
  postal_codes: string[];
  area?: Polygon;
  route_days: number[];
  technician_ids: string[];
  depot?: Point;
};

/** Postal codes as typed: separated by commas, spaces or lines, each once, in the order typed. */
export function postalCodes(text: string): string[] {
  return [
    ...new Set(
      text
        .split(/[\s,;]+/)
        .map((c) => c.trim())
        .filter(Boolean),
    ),
  ];
}

/** A number typed into a field, or NaN when it isn't one. Empty is NaN too. */
const numberOf = (s: string) => (s.trim() === "" ? Number.NaN : Number(s.trim()));

/**
 * A territory's form, checked and made the API's body: a name; a color, #rrggbb; its postal codes; its drawn area's
 * corners (three or more, closed here into GeoJSON's ring); its route days; its technicians; and its depot's latitude
 * and longitude, both or neither. What's wrong is said on its field, in the API's words for it.
 */
export function territoryBody(input: {
  name: string;
  color: string;
  postal_codes: string;
  corners: readonly Position[];
  route_days: readonly string[];
  technician_ids: readonly string[];
  depot_latitude: string;
  depot_longitude: string;
}): { ok: true; body: TerritoryBody } | { ok: false; errors: FieldErrors } {
  const errors: FieldErrors = {};
  const name = input.name.trim();
  if (!name) errors.name = "Give it a name.";
  else if (name.length > 100) errors.name = "Keep the name to 100 characters.";
  const color = input.color.trim().toLowerCase();
  if (!/^#[0-9a-f]{6}$/.test(color)) errors.color = "Choose a color.";
  const codes = postalCodes(input.postal_codes);
  if (codes.length > 500) errors.postal_codes = "Keep it to 500 postal codes: draw the area for more.";
  const days = [...new Set(input.route_days.map(Number))].filter((d) => Number.isInteger(d) && d >= 1 && d <= 7);
  days.sort((a, b) => a - b);
  let depot: Point | undefined;
  const lat = numberOf(input.depot_latitude);
  const lon = numberOf(input.depot_longitude);
  const latTyped = input.depot_latitude.trim() !== "";
  const lonTyped = input.depot_longitude.trim() !== "";
  if (latTyped || lonTyped) {
    if (!(lat >= -90 && lat <= 90)) errors["depot.latitude"] = "A latitude is between -90 and 90.";
    if (!(lon >= -180 && lon <= 180)) errors["depot.longitude"] = "A longitude is between -180 and 180.";
    if (!errors["depot.latitude"] && !errors["depot.longitude"]) depot = { latitude: lat, longitude: lon };
  }
  let area: Polygon | undefined;
  if (input.corners.length > 0) {
    if (input.corners.length < 3) {
      errors.area = "An area needs three corners or more: add another, or clear it.";
    } else {
      const ring = input.corners.map(([x, y]) => [round6(x), round6(y)] as Position);
      area = { type: "Polygon", coordinates: [[...ring, ring[0]!]] };
    }
  }
  if (codes.length === 0 && !area && !errors.area) {
    errors.postal_codes = "Name its postal codes, or draw its area on the map.";
  }
  if (Object.keys(errors).length > 0) return { ok: false, errors };
  return {
    ok: true,
    body: {
      name,
      color,
      postal_codes: codes,
      ...(area ? { area } : {}),
      route_days: days,
      technician_ids: [...new Set(input.technician_ids)],
      ...(depot ? { depot } : {}),
    },
  };
}

const round6 = (n: number) => Math.round(n * 1e6) / 1e6;

/**
 * What changed of a territory, as a merge patch: only what differs from what it was. An area cleared is sent as an
 * area with no rings, which the API takes as removing it.
 */
export function territoryPatch(was: Territory, body: TerritoryBody): Record<string, unknown> {
  const patch: Record<string, unknown> = {};
  if (body.name !== was.name) patch.name = body.name;
  if (body.color !== was.color) patch.color = body.color;
  if (body.postal_codes.join() !== was.postal_codes.join()) patch.postal_codes = body.postal_codes;
  if (body.route_days.join() !== was.route_days.join()) patch.route_days = body.route_days;
  if ([...body.technician_ids].sort().join() !== [...was.technician_ids].sort().join()) {
    patch.technician_ids = body.technician_ids;
  }
  if (JSON.stringify(body.area?.coordinates ?? null) !== JSON.stringify(was.area?.coordinates ?? null)) {
    patch.area = body.area ?? { type: "Polygon", coordinates: [] };
  }
  if (body.depot && (body.depot.latitude !== was.depot?.latitude || body.depot.longitude !== was.depot?.longitude)) {
    patch.depot = body.depot;
  }
  return patch;
}

/**
 * A plan to make, as the API takes it: a day in a zone, for a territory, or for technicians (members) and other
 * resources (a crew, a contractor) from a depot; within the hours given, each one's calendar deciding inside them.
 */
export type PlanBody = {
  day: string;
  zone: string;
  territory_id?: string;
  technician_ids?: string[];
  resource_ids?: string[];
  depot?: Point;
  shift_start?: string;
  shift_end?: string;
  apply: false;
};

const clock = /^([01]\d|2[0-3]):[0-5]\d$/;

/**
 * The planning form, checked and made the API's body: the day and its zone; a territory (its technicians and depot
 * unless others are chosen), or technicians or resources and a depot; and optionally the earliest anyone starts and
 * the latest they finish, each one's calendar deciding within them. Always a preview: applying is its own step.
 */
export function planBody(input: {
  day: string;
  zone: string;
  territory_id: string;
  technician_ids: readonly string[];
  resource_ids: readonly string[];
  depot_latitude: string;
  depot_longitude: string;
  shift_start: string;
  shift_end: string;
}): { ok: true; body: PlanBody } | { ok: false; errors: FieldErrors } {
  const errors: FieldErrors = {};
  if (!isDate(input.day)) errors.day = "Choose a day.";
  if (!input.zone) errors.zone = "The time zone is missing: reload the page.";
  const start = input.shift_start.trim();
  const end = input.shift_end.trim();
  if (start && !clock.test(start)) errors.shift_start = "A time, such as 07:00.";
  if (end && !clock.test(end)) errors.shift_end = "A time, such as 18:00.";
  else if (start && end && clock.test(start) && end <= start) {
    errors.shift_end = "The latest finish is after the earliest start.";
  }
  const technicians = [...new Set(input.technician_ids)];
  const resources = [...new Set(input.resource_ids)];
  const territory = input.territory_id.trim();
  let depot: Point | undefined;
  if (input.depot_latitude.trim() !== "" || input.depot_longitude.trim() !== "") {
    const lat = numberOf(input.depot_latitude);
    const lon = numberOf(input.depot_longitude);
    if (!(lat >= -90 && lat <= 90)) errors["depot.latitude"] = "A latitude is between -90 and 90.";
    if (!(lon >= -180 && lon <= 180)) errors["depot.longitude"] = "A longitude is between -180 and 180.";
    if (!errors["depot.latitude"] && !errors["depot.longitude"]) depot = { latitude: lat, longitude: lon };
  }
  if (!territory) {
    if (technicians.length === 0 && resources.length === 0) {
      errors.technician_ids = "Choose a territory, or who to plan for.";
    }
    if (!depot && !errors["depot.latitude"] && !errors["depot.longitude"]) {
      errors["depot.latitude"] = "Without a territory, say where routes start and end.";
    }
  }
  if (Object.keys(errors).length > 0) return { ok: false, errors };
  return {
    ok: true,
    body: {
      day: input.day,
      zone: input.zone,
      ...(territory ? { territory_id: territory } : {}),
      ...(technicians.length > 0 ? { technician_ids: technicians } : {}),
      ...(resources.length > 0 ? { resource_ids: resources } : {}),
      ...(depot ? { depot } : {}),
      ...(start ? { shift_start: start } : {}),
      ...(end ? { shift_end: end } : {}),
      apply: false,
    },
  };
}

/** The plan in force for a day: the newest applied one of the plans listed (newest first), or null. */
export function planInForce(plans: readonly RoutePlan[]): RoutePlan | null {
  return plans.find((p) => p.applied) ?? null;
}

/**
 * Whether a plan can be applied: a preview, and the day's newest plan of its territory (or of none), as the API
 * allows; an older one is refused, to plan again. plans are the day's, newest first.
 */
export function canApply(plan: RoutePlan, plans: readonly RoutePlan[]): boolean {
  if (plan.applied) return false;
  const newest = plans.find((p) => p.territory_id === plan.territory_id);
  return !newest || newest.id === plan.id;
}

/** What a 409 to applying a plan means, in words: a newer plan of the day was made since. */
export const NEWER_PLAN = "A newer plan of this day has been made since: apply that one, or plan again.";

/** A break's times in words, in the plan's zone: "Break 12:00 PM to 12:30 PM". */
export function breakLabel(b: PlanBreak, zone: string, locale = "en-US"): string {
  return `Break ${clockIn(b.start, zone, locale)} to ${clockIn(b.end, zone, locale)}`;
}
