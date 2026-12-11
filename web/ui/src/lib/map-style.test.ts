import assert from "node:assert/strict";
import { test } from "node:test";

import {
  AREAS,
  BASEMAP,
  LINES,
  boundsOf,
  closedRing,
  cornersOf,
  fallbackColors,
  flavorFrom,
  mapStyle,
  overlayLayers,
  readableColor,
  tokenOf,
  withColors,
} from "./map-style.ts";

const colors = fallbackColors;
const square = [
  [-75.72, 39.7],
  [-75.66, 39.7],
  [-75.66, 39.76],
  [-75.72, 39.76],
  [-75.72, 39.7],
] as [number, number][];
const origin = "https://app.example.com";

test("without a source, the map is a blank background in the theme's muted color, with the overlays over it", () => {
  const style = mapStyle({ source: null, colors, dark: false, areas: [], lines: [], origin });
  assert.equal(style.sources[BASEMAP], undefined);
  assert.equal(style.glyphs, undefined);
  assert.deepEqual(style.layers[0], {
    id: "background",
    type: "background",
    paint: { "background-color": colors.muted },
  });
  assert.deepEqual(
    style.layers.slice(1).map((l) => l.id),
    overlayLayers(colors).map((l) => l.id),
  );
});

test("with a source, the basemap is read through pmtiles at the site's own address, credited to OpenStreetMap", () => {
  const style = mapStyle({
    source: { tiles: "/map/basemap.pmtiles", glyphs: "/map/fonts/{fontstack}/{range}.pbf" },
    colors,
    dark: false,
    areas: [],
    lines: [],
    origin,
  });
  const basemap = style.sources[BASEMAP] as { type: string; url: string; attribution: string };
  assert.equal(basemap.type, "vector");
  assert.equal(basemap.url, "pmtiles://https://app.example.com/map/basemap.pmtiles");
  assert.match(basemap.attribution, /OpenStreetMap contributors/);
  assert.equal(style.glyphs, "https://app.example.com/map/fonts/{fontstack}/{range}.pbf");
  // The basemap's layers come first, labels among them; the overlays last, over the streets.
  assert.ok(
    style.layers.some((l) => l.type === "symbol"),
    "labels are drawn where there are fonts",
  );
  assert.deepEqual(
    style.layers.slice(-5).map((l) => l.id),
    ["hb-area-fill", "hb-area-outline", "hb-line-casing", "hb-line", "hb-line-dashed"],
  );
  // No icons: the map has no sprite sheet. A town keeps its name; the roads' arrows and shields go.
  assert.ok(style.layers.every((l) => !l.layout || !("icon-image" in l.layout)));
  assert.ok(style.layers.some((l) => l.id === "places_locality"));
  assert.ok(!style.layers.some((l) => l.id === "roads_oneway" || l.id === "roads_shields"));
});

test("without fonts, the basemap draws no labels, which would need them", () => {
  const style = mapStyle({
    source: { tiles: "/map/basemap.pmtiles", glyphs: null },
    colors,
    dark: true,
    areas: [],
    lines: [],
    origin,
  });
  assert.equal(style.glyphs, undefined);
  assert.ok(!style.layers.some((l) => l.type === "symbol"));
});

test("areas and lines become GeoJSON features carrying their own colors, or the primary", () => {
  const style = mapStyle({
    source: null,
    colors,
    dark: false,
    areas: [
      { id: "north", rings: [square], color: "rgb(37, 99, 235)", title: "North" },
      { id: "nothing", rings: [[square[0]!, square[1]!]] },
    ],
    lines: [
      { id: "route-1", positions: [square[0]!, square[2]!], title: "Dana's route" },
      { id: "lonely", positions: [square[0]!] },
      { id: "late", positions: [square[0]!, square[1]!], dashed: true, color: "rgb(1, 2, 3)" },
    ],
    origin,
  });
  const areas = (style.sources[AREAS] as { data: { features: { id: string; properties: Record<string, unknown> }[] } })
    .data.features;
  assert.deepEqual(
    areas.map((f) => [f.id, f.properties.color, f.properties.title]),
    [["north", "rgb(37, 99, 235)", "North"]],
    "an area of fewer than four positions encloses nothing, and is left out",
  );
  const lines = (style.sources[LINES] as { data: { features: { id: string; properties: Record<string, unknown> }[] } })
    .data.features;
  assert.deepEqual(
    lines.map((f) => [f.id, f.properties.color, f.properties.dashed]),
    [
      ["route-1", colors.primary, false],
      ["late", "rgb(1, 2, 3)", true],
    ],
  );
});

test("the overlays' layers draw each feature in its own color, dashed lines apart from solid ones", () => {
  const layers = overlayLayers(colors);
  const line = layers.find((l) => l.id === "hb-line") as { paint: Record<string, unknown>; filter: unknown };
  const dashed = layers.find((l) => l.id === "hb-line-dashed") as { paint: Record<string, unknown>; filter: unknown };
  assert.deepEqual(line.paint["line-color"], ["get", "color"]);
  assert.deepEqual(line.filter, ["!", ["get", "dashed"]]);
  assert.deepEqual(dashed.filter, ["get", "dashed"]);
  assert.ok(Array.isArray(dashed.paint["line-dasharray"]));
  const casing = layers.find((l) => l.id === "hb-line-casing") as { paint: Record<string, unknown> };
  assert.equal(casing.paint["line-color"], colors.background, "a route's casing is the background's color");
});

test("the basemap's flavor takes its land, water and labels from the tokens", () => {
  const flavor = flavorFrom(colors, false);
  assert.equal(flavor.earth, colors.background);
  assert.equal(flavor.water, colors.muted);
  assert.equal(flavor.city_label, colors.foreground);
  assert.equal(flavor.roads_label_major_halo, colors.background);
  assert.notDeepEqual(flavorFrom(colors, true).buildings, undefined);
});

test("the bounds are the box around every point, line and area's outer ring", () => {
  assert.equal(boundsOf([], [], []), null);
  assert.deepEqual(
    boundsOf(
      [{ id: "a", position: [-75.5, 39.8], title: "A" }],
      [{ id: "l", positions: [[-75.6, 39.6]] }],
      [{ id: "s", rings: [square] }],
    ),
    [
      [-75.72, 39.6],
      [-75.5, 39.8],
    ],
  );
  assert.equal(
    boundsOf([{ id: "nan", position: [Number.NaN, 1], title: "?" }]),
    null,
    "a position not on earth is left out",
  );
});

test("a drawing's corners close into a ring, and a ring opens back into its corners", () => {
  assert.equal(closedRing([[1, 2]]), null);
  const ring = closedRing([
    [1, 1],
    [2, 1],
    [2, 2],
  ]);
  assert.deepEqual(ring, [
    [1, 1],
    [2, 1],
    [2, 2],
    [1, 1],
  ]);
  assert.deepEqual(cornersOf(ring!), [
    [1, 1],
    [2, 1],
    [2, 2],
  ]);
  assert.deepEqual(cornersOf(undefined), []);
});

test("a color MapLibre reads: painted to rgb(), or the fallback for one that can't be", () => {
  const paint = (css: string): [number, number, number, number] | null =>
    css === "oklch(1 0 0)" ? [255, 255, 255, 255] : css === "half" ? [0, 0, 0, 128] : null;
  assert.equal(readableColor(" oklch(1 0 0) ", paint, "red"), "rgb(255, 255, 255)");
  assert.equal(readableColor("half", paint, "red"), "rgba(0, 0, 0, 0.5)");
  assert.equal(readableColor("nonsense", paint, "red"), "red");
  assert.equal(readableColor("", paint, "red"), "red");
  assert.equal(readableColor("oklch(1 0 0)", null, "red"), "red", "where nothing can paint, the fallback");
});

test("a token's color is read by its name; other colors and items without one are left as they are", () => {
  assert.equal(tokenOf("var(--chart-2)"), "--chart-2");
  assert.equal(tokenOf("#2563eb"), null);
  assert.deepEqual(
    withColors([{ id: "a", color: "var(--chart-1)" }, { id: "b" }], (css) => `resolved ${css}`),
    [{ id: "a", color: "resolved var(--chart-1)" }, { id: "b" }],
  );
});
