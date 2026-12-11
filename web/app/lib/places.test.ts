import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type PlacedAddress,
  type Suggestion,
  distanceMetres,
  enteredFrom,
  pinFits,
  pinFrom,
  pointBody,
  pointLabel,
  precisionLabel,
  routable,
  suggestionAddress,
  suggestionLine,
  suggestionsQuery,
} from "./places.ts";

const king: Suggestion = {
  address: {
    country: "us",
    lines: ["1000 N King St"],
    unit: "Ste 200",
    locality: "Wilmington",
    region: "DE",
    postal_code: "19801",
  },
  place_ref: "W1",
  source: "nominatim",
};

const placed: PlacedAddress = {
  id: "addr_01",
  location: {
    point: { latitude: 39.7447, longitude: -75.5466 },
    precision: "rooftop",
    source: "nominatim",
    geocoded_at: "2026-12-10T09:30:00Z",
  },
  pin_radius_metres: 50,
  zone: "America/New_York",
  validation: "validated",
};

test("suggestions are asked for once enough is typed, in the country chosen", () => {
  assert.equal(suggestionsQuery("10"), null);
  assert.equal(suggestionsQuery("   1    "), null);
  assert.equal(suggestionsQuery(" 1000  King ", "us"), "q=1000+King&country=US");
  assert.equal(suggestionsQuery("1000 King", "USA"), "q=1000+King");
  assert.equal(suggestionsQuery("x".repeat(300))?.length, "q=".length + 200);
});

test("a suggestion reads on one line, and fills the form with its unit as a line", () => {
  assert.equal(suggestionLine(king), "1000 N King St, Ste 200, Wilmington, DE 19801");
  assert.equal(
    suggestionLine({ ...king, address: { country: "FR", lines: ["10 Rue de Rivoli"] } }),
    "10 Rue de Rivoli",
  );
  assert.deepEqual(suggestionAddress(king), {
    country: "US",
    lines: ["1000 N King St", "Ste 200"],
    dependent_locality: null,
    locality: "Wilmington",
    region: "DE",
    postal_code: "19801",
    sorting_code: null,
  });
  assert.deepEqual(enteredFrom(suggestionAddress(king)), {
    country: "US",
    lines: ["1000 N King St", "Ste 200"],
    dependent_locality: "",
    locality: "Wilmington",
    region: "DE",
    postal_code: "19801",
    sorting_code: "",
  });
});

test("precision reads as words, and only street or finer is routable", () => {
  assert.equal(precisionLabel("rooftop"), "To the building");
  assert.equal(precisionLabel("locality"), "To the town");
  assert.equal(precisionLabel("galaxy"), "galaxy");
  assert.ok(routable("street"));
  assert.ok(!routable("postal_code"));
  assert.equal(pointLabel({ latitude: 39.7447, longitude: -75.5466 }), "39.744700, -75.546600");
});

test("a pin fits within the address's radius, or anywhere when it has no point fine enough", () => {
  assert.ok(Math.abs(distanceMetres({ latitude: 0, longitude: 0 }, { latitude: 0, longitude: 1 }) - 111195) < 10);
  assert.ok(pinFits({ latitude: 39.7449, longitude: -75.5466 }, placed));
  assert.ok(!pinFits({ latitude: 39.76, longitude: -75.5466 }, placed));
  assert.ok(pinFits({ latitude: 39.76, longitude: -75.5466 }, { ...placed, pin_radius_metres: 0 }));
  assert.ok(pinFits({ latitude: 10, longitude: 10 }, { ...placed, location: null }));
});

test("a form's pin is both coordinates or none, and a save sends it, clears it, or leaves the point be", () => {
  const form = (lat: string, lng: string) => {
    const f = new FormData();
    f.set("pin_latitude", lat);
    f.set("pin_longitude", lng);
    return f;
  };
  assert.equal(pinFrom(new FormData()), null);
  assert.equal(pinFrom(form(" ", "")), null);
  assert.deepEqual(pinFrom(form("39.7449", "-75.5466")), { latitude: 39.7449, longitude: -75.5466 });
  assert.equal(pinFrom(form("39.7449", "")), "invalid");
  assert.equal(pinFrom(form("91", "0")), "invalid");
  assert.equal(pinFrom(form("north", "0")), "invalid");
  assert.deepEqual(pointBody({ latitude: 1, longitude: 2 }, false), { point: { latitude: 1, longitude: 2 } });
  assert.deepEqual(pointBody(null, true), { point: null });
  assert.deepEqual(pointBody(null, false), {});
});
