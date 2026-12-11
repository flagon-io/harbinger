import assert from "node:assert/strict";
import { test } from "node:test";

import {
  dayVisitsQuery,
  mapsHref,
  MAX_SIGNATURE,
  ON_SITE_REASONS,
  reasonLabel,
  recordedAt,
  sortStops,
  stopActions,
  visitEventBody,
  visitsPath,
  visitStatusLabel,
} from "./visits.ts";

test("a day's visits are asked for by technician, between the day's instants", () => {
  assert.equal(visitsPath("workspace_1"), "/workspaces/workspace_1/visits");
  assert.equal(visitsPath("workspace_1", "visit_2", "events"), "/workspaces/workspace_1/visits/visit_2/events");
  assert.equal(
    dayVisitsQuery({ from: "2027-01-12T05:00:00Z", until: "2027-01-13T05:00:00Z" }, "resource_3"),
    "?from=2027-01-12T05%3A00%3A00Z&until=2027-01-13T05%3A00%3A00Z&technician=resource_3&limit=100",
  );
});

test("a visit's status and why it ended undone read as words", () => {
  assert.equal(visitStatusLabel("en_route"), "On the way");
  assert.equal(visitStatusLabel("on_site"), "On site");
  assert.equal(visitStatusLabel("not_completed"), "Not completed");
  assert.equal(visitStatusLabel("someday"), "someday");
  assert.equal(ON_SITE_REASONS.length, 6);
  assert.equal(reasonLabel("not_home"), "Nobody was there");
  assert.equal(reasonLabel("expired"), "expired");
});

test("a day's stops go by route position, then by start", () => {
  const v = (id: string, route_position: number | null, start: string | null) => ({ id, route_position, start });
  const sorted = sortStops([
    v("e", null, null),
    v("d", null, "2027-01-12T13:00:00Z"),
    v("c", null, "2027-01-12T09:00:00Z"),
    v("b", 2, "2027-01-12T08:00:00Z"),
    v("a", 1, "2027-01-12T15:00:00Z"),
  ]);
  assert.deepEqual(
    sorted.map((s) => s.id),
    ["a", "b", "c", "d", "e"],
  );
});

test("a stop offers what can be recorded from where it stands", () => {
  assert.deepEqual(stopActions("scheduled"), ["en_route", "arrived", "completed", "not_completed", "note"]);
  assert.deepEqual(stopActions("dispatched"), ["en_route", "arrived", "completed", "not_completed", "note"]);
  assert.deepEqual(stopActions("en_route"), ["arrived", "completed", "not_completed", "note"]);
  assert.deepEqual(stopActions("on_site"), ["completed", "not_completed", "note"]);
  assert.deepEqual(stopActions("completed"), ["note"]);
  assert.deepEqual(stopActions("not_completed"), ["note"]);
});

test("an address opens in the device's maps app", () => {
  const a = { country: "US", lines: ["1418 Larkspur Lane"], locality: "Newark", region: "DE", postal_code: "19711" };
  assert.equal(mapsHref(a, null), "geo:0,0?q=1418%20Larkspur%20Lane%2C%20Newark%2C%20DE%2019711%2C%20United%20States");
  assert.equal(mapsHref(a, { latitude: 39.68, longitude: -75.75 }), "geo:39.68,-75.75?q=39.68%2C-75.75");
  assert.equal(mapsHref(a, { latitude: 39.68, longitude: -75.75 }, true), "maps:?ll=39.68,-75.75&q=39.68%2C-75.75");
  assert.ok(mapsHref(a, null, true).startsWith("maps:?q=1418"));
});

test("what's recorded at a visit carries the device's time and, when it can tell, where it was", () => {
  const at = new Date("2027-01-12T14:50:00Z");
  assert.deepEqual(recordedAt(at), { at: "2027-01-12T14:50:00.000Z" });
  assert.deepEqual(recordedAt(at, { coords: { latitude: 39.68, longitude: -75.75, accuracy: 12.34 } }), {
    at: "2027-01-12T14:50:00.000Z",
    point: { latitude: 39.68, longitude: -75.75 },
    accuracy_meters: 12.3,
  });
  const recorded = recordedAt(at);
  const id = "visitevent_01kc54x3swfmn9p7jcbnq7z2mv";
  for (const kind of ["en_route", "arrived", "completed"] as const) {
    assert.deepEqual(visitEventBody({ id, kind, recorded }), { ok: true, body: { id, kind, recorded } });
  }
  assert.deepEqual(visitEventBody({ id, kind: "not_completed", recorded, note: " " }), {
    ok: false,
    field: "reason",
    message: "Say why it couldn't be done.",
  });
  assert.deepEqual(visitEventBody({ id, kind: "not_completed", recorded, reason: "not_home", note: " Gate shut " }), {
    ok: true,
    body: { id, kind: "not_completed", recorded, reason: "not_home", note: "Gate shut" },
  });
  assert.equal(visitEventBody({ id, kind: "not_completed", recorded, reason: "expired" }).ok, false);
  assert.equal(visitEventBody({ id, kind: "completed", recorded, reason: "not_home" }).ok, false);
  assert.equal(visitEventBody({ id, kind: "note", recorded, note: " " }).ok, false);
  const png = "data:image/png;base64,iVBORw0KGgo=";
  assert.deepEqual(
    visitEventBody({ id, kind: "completed", recorded, note: "Done", signedBy: " Dana ", signature: png }),
    { ok: true, body: { id, kind: "completed", recorded, note: "Done", signed_by: "Dana", signature: png } },
  );
  assert.equal(visitEventBody({ id, kind: "completed", recorded, signature: png }).ok, false);
  assert.equal(visitEventBody({ id, kind: "note", recorded, note: "x", signature: png }).ok, false);
  assert.equal(
    visitEventBody({ id, kind: "completed", recorded, signedBy: "D", signature: "data:image/jpeg;base64,x" }).ok,
    false,
  );
  const huge = png + "A".repeat(MAX_SIGNATURE);
  assert.equal(visitEventBody({ id, kind: "completed", recorded, signedBy: "D", signature: huge }).ok, false);
});
