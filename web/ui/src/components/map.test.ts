// The Map as the server renders it, before MapLibre loads in the browser: its controls are there to reach, disabled
// until the map is drawn, it says when there are no tiles, it credits OpenStreetMap where there are, and a drawing
// offers its keyboard way to add corners. MapLibre itself is never imported on the server.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToString } from "react-dom/server";

import "../testing/tsx.ts";

const { MapView, drawingOverlay } = await import("./map.tsx");

const source = { tiles: "/map/basemap.pmtiles", glyphs: "/map/fonts/{fontstack}/{range}.pbf" };

test("its controls are buttons a keyboard reaches, named, disabled until the map is drawn", () => {
  const html = renderToString(createElement(MapView, { label: "Map of the territories", source }));
  for (const name of ["Zoom in", "Zoom out", "Show everything"]) {
    const button = html.match(new RegExp(`<button[^>]*aria-label="${name}"[^>]*>`))?.[0] ?? "";
    assert.match(button, /type="button"/, name);
    assert.match(button, /disabled=""/, name);
  }
  assert.match(html, /role="group"[^>]*aria-label="Map controls"/);
});

test("with tiles, it credits OpenStreetMap's contributors and says nothing of missing streets", () => {
  const html = renderToString(createElement(MapView, { label: "Map", source }));
  assert.match(html, /href="https:\/\/www.openstreetmap.org\/copyright"/);
  assert.match(html, /© OpenStreetMap contributors/);
  assert.doesNotMatch(html, /without streets/);
});

test("without tiles, it says the places are shown without streets, and credits nothing", () => {
  const html = renderToString(createElement(MapView, { label: "Map", source: null }));
  assert.match(html, /No map tiles on this server: places are shown without streets\./);
  assert.doesNotMatch(html, /OpenStreetMap/);
});

test("a drawing offers adding a corner at the center, taking one back and clearing, by keyboard", () => {
  const html = renderToString(
    createElement(MapView, { label: "Map", source: null, drawing: { corners: [], onChange: () => {} } }),
  );
  assert.match(html, /role="group" aria-label="Draw the area"/);
  assert.match(html, /Add corner at the center/);
  // With no corners, there's nothing to take back or clear.
  assert.match(html, /<button[^>]*disabled=""[^>]*>.*?Take back a corner/);
  assert.match(html, /<button[^>]*disabled=""[^>]*>.*?Clear the area/);
});

test("a drawing is drawn as its corners, numbered, and an area once there are three", () => {
  const onChange = () => {};
  assert.deepEqual(drawingOverlay(undefined), { areas: [], points: [] });
  const two = drawingOverlay({
    corners: [
      [1, 1],
      [2, 1],
    ],
    onChange,
  });
  assert.equal(two.areas.length, 0);
  assert.deepEqual(
    two.points.map((p) => [p.id, p.label, p.title]),
    [
      ["corner-0", "1", "Corner 1"],
      ["corner-1", "2", "Corner 2"],
    ],
  );
  const three = drawingOverlay({
    corners: [
      [1, 1],
      [2, 1],
      [2, 2],
    ],
    onChange,
    color: "#16a34a",
  });
  assert.equal(three.areas.length, 1);
  assert.equal(three.areas[0]!.color, "#16a34a");
  assert.equal(three.areas[0]!.rings[0]!.length, 4, "closed: the last corner the first");
});
