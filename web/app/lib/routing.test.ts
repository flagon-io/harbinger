import assert from "node:assert/strict";
import { test } from "node:test";

import {
  comparedWith,
  distanceLabel,
  durationLabel,
  planBody,
  planInForce,
  planLines,
  planPoints,
  planTotals,
  postalCodes,
  query,
  breakLabel,
  canApply,
  routeDaysLabel,
  type RoutePlan,
  routePlansPath,
  routeTotals,
  skillsLabel,
  type Territory,
  territoriesPath,
  territoryAreas,
  territoryBody,
  territoryDepots,
  territoryPatch,
  totalsLine,
  windowLabel,
} from "./routing.ts";

const zone = "America/New_York";
const depot = { longitude: -75.55, latitude: 39.74 };

function stop(position: number, longitude: number, latitude: number, arrival: string, fixed = false) {
  return {
    position,
    job_id: `job_${position}`,
    job_version: 1,
    summary: "Service",
    customer_name: `Customer ${position}`,
    address: `${position} Main St`,
    point: { longitude, latitude },
    fixed,
    arrival,
    start: arrival,
    departure: arrival,
    local: "2027-01-12T09:00:00",
    travel_seconds: 600,
    distance_meters: 5000,
    duration_seconds: 2700,
  };
}

const home = { longitude: -75.7, latitude: 39.68 };

const plan: RoutePlan = {
  id: "routeplan_01",
  day: "2027-01-12",
  zone,
  territory_id: "territory_01",
  technician_ids: ["user_a", "user_b"],
  resource_ids: [],
  depot,
  shift_start: "00:00",
  shift_end: "24:00",
  applied: false,
  applied_at: null,
  travel: "roads",
  routes: [
    {
      resource_id: "resource_a",
      technician_id: "user_a",
      name: "Ada",
      start: depot,
      departure: "2027-01-12T13:00:00Z",
      return: "2027-01-12T17:30:00Z",
      travel_seconds: 3600,
      distance_meters: 40000,
      service_seconds: 7200,
      waiting_seconds: 0,
      breaks: [],
      stops: [stop(1, -75.6, 39.7, "2027-01-12T13:20:00Z"), stop(2, -75.62, 39.72, "2027-01-12T14:30:00Z", true)],
    },
    {
      resource_id: "resource_b",
      technician_id: "user_b",
      name: "Ben",
      start: home,
      departure: "2027-01-12T13:00:00Z",
      return: "2027-01-12T15:00:00Z",
      travel_seconds: 1800,
      distance_meters: 12000,
      service_seconds: 3600,
      waiting_seconds: 900,
      breaks: [{ start: "2027-01-12T17:00:00Z", end: "2027-01-12T17:30:00Z" }],
      stops: [stop(1, -75.5, 39.8, "2027-01-12T13:25:00Z")],
    },
  ],
  unassigned: [{ job_id: "job_9", customer_name: "Late", address: "9 Far Rd", reason: "No technician has time." }],
  off: [{ technician_id: "user_c", resource_id: null, name: "Cy", reason: "Their calendar has no hours that day." }],
  skipped: [],
  created_at: "2027-01-11T20:00:00Z",
};

test("paths and queries", () => {
  assert.equal(territoriesPath("workspace_1"), "/workspaces/workspace_1/territories");
  assert.equal(territoriesPath("workspace_1", "territory_2"), "/workspaces/workspace_1/territories/territory_2");
  assert.equal(routePlansPath("workspace_1", "routeplan_3"), "/workspaces/workspace_1/route-plans/routeplan_3");
  assert.equal(query({ day: "2027-01-12", territory_id: "", limit: 100, x: undefined }), "?day=2027-01-12&limit=100");
  assert.equal(query({}), "");
});

test("route days read in words", () => {
  assert.equal(routeDaysLabel([]), "No route days");
  assert.equal(routeDaysLabel([4, 2]), "Tue and Thu");
  assert.equal(routeDaysLabel([1, 3, 5]), "Mon, Wed and Fri");
  assert.equal(routeDaysLabel([5, 4, 3, 2, 1]), "Every weekday");
  assert.equal(routeDaysLabel([1, 2, 3, 4, 5, 6, 7]), "Every day");
  assert.equal(routeDaysLabel([6]), "Sat");
});

test("durations and distances read for people", () => {
  assert.equal(durationLabel(45 * 60), "45 min");
  assert.equal(durationLabel(3600), "1 h");
  assert.equal(durationLabel(7500), "2 h 5 min");
  assert.match(distanceLabel(40000, "en-US"), /^24\.9 mi/);
  assert.match(distanceLabel(40000, "en-GB"), /mi/);
  assert.match(distanceLabel(40000, "de-DE"), /^40 km/);
  assert.match(distanceLabel(5000, "fr-FR"), /^5\s?km/u);
});

test("windows and skills are shown only where a stop has them", () => {
  assert.equal(windowLabel(undefined, zone), null);
  assert.equal(windowLabel(null, zone), null);
  assert.equal(windowLabel({ start: "09:00", end: "11:00" }, zone), "9:00 AM to 11:00 AM");
  assert.equal(
    windowLabel({ start: "2027-01-12T14:00:00Z", end: "2027-01-12T16:00:00Z" }, zone),
    "9:00 AM to 11:00 AM",
  );
  assert.equal(skillsLabel(undefined), null);
  assert.equal(skillsLabel([]), null);
  assert.equal(skillsLabel(["ladder", "lift"]), "Needs ladder, lift");
});

test("a route's totals, and the plan's added up", () => {
  const a = routeTotals(plan.routes[0]!);
  assert.deepEqual(a, {
    stops: 2,
    travelSeconds: 3600,
    distanceMeters: 40000,
    serviceSeconds: 7200,
    waitingSeconds: 0,
    workdaySeconds: 4.5 * 3600,
  });
  const all = planTotals(plan);
  assert.equal(all.stops, 3);
  assert.equal(all.travelSeconds, 5400);
  assert.equal(all.distanceMeters, 52000);
  assert.equal(all.waitingSeconds, 900);
  assert.equal(all.unassigned, 1);
  assert.equal(totalsLine(plan.routes[0]!, zone), "2 stops · 1 h driving · 24.9 mi · 8:00 AM to 12:30 PM");
  assert.match(totalsLine(plan.routes[1]!, zone), /^1 stop · 30 min driving .* · 15 min waiting$/);
});

test("a plan against the one in force", () => {
  assert.equal(comparedWith(plan, null), null);
  assert.equal(comparedWith(plan, plan), "The same as the plan in force.");
  const fewer = { routes: [plan.routes[0]!], unassigned: [] };
  assert.equal(
    comparedWith(plan, fewer),
    "Against the plan in force: 1 stop more placed, 30 min more driving, 7.5 mi farther.",
  );
});

test("the map draws each route from where its day starts and back, in its own color", () => {
  const lines = planLines(plan);
  assert.equal(lines.length, 2);
  assert.deepEqual(lines[0]!.positions, [
    [-75.55, 39.74],
    [-75.6, 39.7],
    [-75.62, 39.72],
    [-75.55, 39.74],
  ]);
  assert.equal(lines[0]!.color, "var(--chart-1)");
  assert.equal(lines[1]!.color, "var(--chart-2)");
  assert.equal(lines[0]!.title, "Ada's route");
  assert.deepEqual(lines[1]!.positions.at(0), [-75.7, 39.68]);
  assert.deepEqual(lines[1]!.positions.at(-1), [-75.7, 39.68]);
  const points = planPoints(plan);
  assert.equal(points.length, 5);
  assert.equal(points[0]!.kind, "depot");
  assert.equal(points[1]!.title, "Where Ben's day starts");
  assert.equal(points[1]!.label, "H");
  assert.equal(points[2]!.label, "1");
  assert.equal(points[2]!.color, "var(--chart-1)");
  assert.equal(points[3]!.title, "Ada's stop 2: Customer 2, 2 Main St (kept where it was)");
  assert.equal(points[4]!.title, "Ben's stop 1: Customer 1, 1 Main St");
  assert.equal(new Set(points.map((p) => p.id)).size, points.length);
});

const territory: Territory = {
  id: "territory_1",
  name: "North",
  color: "#2563eb",
  postal_codes: ["19707"],
  area: null,
  route_days: [2, 4],
  technician_ids: ["user_a"],
  depot,
  version: 3,
  created_at: "2027-01-01T00:00:00Z",
  updated_at: "2027-01-01T00:00:00Z",
  deleted_at: null,
};

test("territories on the map: drawn areas, and depots", () => {
  const ring: [number, number][] = [
    [0, 0],
    [1, 0],
    [1, 1],
    [0, 0],
  ];
  const drawn = { ...territory, id: "territory_2", area: { type: "Polygon" as const, coordinates: [ring] } };
  assert.deepEqual(territoryAreas([territory, drawn]), [
    { id: "territory_2", rings: [ring], color: "#2563eb", title: "North" },
  ]);
  const depots = territoryDepots([territory, { ...drawn, depot: null }]);
  assert.equal(depots.length, 1);
  assert.equal(depots[0]!.kind, "depot");
  assert.equal(depots[0]!.title, "North's depot");
});

test("postal codes as typed", () => {
  assert.deepEqual(postalCodes(" 19707, 19808\n19707;19901  "), ["19707", "19808", "19901"]);
  assert.deepEqual(postalCodes(""), []);
});

const form = {
  name: " North ",
  color: "#2563EB",
  postal_codes: "19707 19808",
  corners: [] as [number, number][],
  route_days: ["4", "2", "9"],
  technician_ids: ["user_a", "user_a"],
  depot_latitude: "",
  depot_longitude: "",
};

test("a territory's form becomes its body", () => {
  const made = territoryBody(form);
  assert.deepEqual(made, {
    ok: true,
    body: {
      name: "North",
      color: "#2563eb",
      postal_codes: ["19707", "19808"],
      route_days: [2, 4],
      technician_ids: ["user_a"],
    },
  });
  const drawn = territoryBody({
    ...form,
    postal_codes: "",
    corners: [
      [-75.1234567, 39.1],
      [-75.0, 39.1],
      [-75.0, 39.2],
    ],
    depot_latitude: "39.74",
    depot_longitude: "-75.55",
  });
  assert.ok(drawn.ok);
  assert.deepEqual(drawn.body.area, {
    type: "Polygon",
    coordinates: [
      [
        [-75.123457, 39.1],
        [-75, 39.1],
        [-75, 39.2],
        [-75.123457, 39.1],
      ],
    ],
  });
  assert.deepEqual(drawn.body.depot, { latitude: 39.74, longitude: -75.55 });
});

test("a territory's form says what's wrong on its field", () => {
  const bad = territoryBody({
    ...form,
    name: "",
    color: "blue",
    postal_codes: "",
    corners: [
      [0, 0],
      [1, 1],
    ],
    depot_latitude: "120",
    depot_longitude: "",
  });
  assert.equal(bad.ok, false);
  assert.ok(!bad.ok);
  assert.deepEqual(Object.keys(bad.errors).sort(), ["area", "color", "depot.latitude", "depot.longitude", "name"]);
  const nowhere = territoryBody({ ...form, postal_codes: "" });
  assert.ok(!nowhere.ok);
  assert.match(nowhere.errors.postal_codes!, /draw its area/);
});

test("a territory's change is only what differs, and a cleared area removes it", () => {
  const made = territoryBody(form);
  assert.ok(made.ok);
  assert.deepEqual(territoryPatch(territory, made.body), { postal_codes: ["19707", "19808"] });
  const was = {
    ...territory,
    area: {
      type: "Polygon" as const,
      coordinates: [
        [
          [0, 0],
          [1, 0],
          [1, 1],
          [0, 0],
        ] as [number, number][],
      ],
    },
  };
  assert.deepEqual(territoryPatch(was, { ...made.body, postal_codes: ["19707"] }), {
    area: { type: "Polygon", coordinates: [] },
  });
  assert.deepEqual(
    territoryPatch(territory, { ...made.body, postal_codes: ["19707"], depot: { latitude: 1, longitude: 2 } }),
    { depot: { latitude: 1, longitude: 2 } },
  );
});

const planForm = {
  day: "2027-01-12",
  zone,
  territory_id: "territory_1",
  technician_ids: [] as string[],
  resource_ids: [] as string[],
  depot_latitude: "",
  depot_longitude: "",
  shift_start: "",
  shift_end: "",
};

test("the planning form becomes a preview's body, its hours left to each calendar unless it says", () => {
  assert.deepEqual(planBody(planForm), {
    ok: true,
    body: { day: "2027-01-12", zone, territory_id: "territory_1", apply: false },
  });
  const loose = planBody({
    ...planForm,
    territory_id: "",
    technician_ids: ["user_a", "user_a"],
    resource_ids: ["resource_crew"],
    depot_latitude: "39.74",
    depot_longitude: "-75.55",
    shift_start: "07:30",
    shift_end: "18:00",
  });
  assert.deepEqual(loose, {
    ok: true,
    body: {
      day: "2027-01-12",
      zone,
      technician_ids: ["user_a"],
      resource_ids: ["resource_crew"],
      depot: { latitude: 39.74, longitude: -75.55 },
      shift_start: "07:30",
      shift_end: "18:00",
      apply: false,
    },
  });
  const crewOnly = planBody({
    ...planForm,
    territory_id: "",
    resource_ids: ["resource_crew"],
    depot_latitude: "1",
    depot_longitude: "2",
  });
  assert.ok(crewOnly.ok);
});

test("the planning form says what's missing", () => {
  const bad = planBody({ ...planForm, day: "soon", territory_id: "", shift_start: "09:00", shift_end: "08:00" });
  assert.ok(!bad.ok);
  assert.deepEqual(Object.keys(bad.errors).sort(), ["day", "depot.latitude", "shift_end", "technician_ids"]);
});

test("the plan in force, and which plan can be applied: a preview, the newest of its territory's", () => {
  const applied = { ...plan, id: "routeplan_2", applied: true, applied_at: "2027-01-11T21:00:00Z" };
  assert.equal(planInForce([plan, applied])?.id, "routeplan_2");
  assert.equal(planInForce([plan]), null);
  const newer = { ...plan, id: "routeplan_3" };
  const otherTerritory = { ...plan, id: "routeplan_4", territory_id: "territory_02" };
  assert.equal(canApply(plan, [otherTerritory, plan, applied]), true);
  assert.equal(canApply(plan, [newer, plan]), false);
  assert.equal(canApply(applied, [applied]), false);
});

test("a break reads in the plan's zone", () => {
  assert.equal(breakLabel(plan.routes[1]!.breaks[0]!, zone), "Break 12:00 PM to 12:30 PM");
});
