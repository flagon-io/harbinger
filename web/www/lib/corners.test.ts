import assert from "node:assert/strict";
import { test } from "node:test";

import { cornerLines } from "./corners.ts";

const now = new Date("2027-01-01T00:00:00Z");

test("the corners say where the page runs, and whose it is, in the year it's served", () => {
  assert.deepEqual(cornerLines("staging", "iad", now), { start: "staging · iad", end: "MIT · ©2027 Flagon, Inc." });
  assert.equal(cornerLines("staging", "iad", new Date("2026-12-31T23:59:59Z")).end, "MIT · ©2026 Flagon, Inc.");
});

test("production's name is left out; where it runs isn't", () => {
  assert.equal(cornerLines("production", "ams", now).start, "ams");
  assert.equal(cornerLines("production", undefined, now).start, undefined);
});

test("off Fly there's no region, so none is said", () => {
  assert.equal(cornerLines("local", undefined, now).start, "local");
  assert.equal(cornerLines("test", "", now).start, "test");
});

test("only a region's code is shown, never whatever else the variable holds", () => {
  for (const region of ["IAD", "iad1", "a-b", "<script>", "postgres://x"]) {
    assert.equal(cornerLines("staging", region, now).start, "staging", region);
  }
});
