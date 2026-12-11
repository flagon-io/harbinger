// What a Map draws, as data: the basemap (OpenStreetMap's streets, from a PMTiles archive, colored from the theme's
// tokens) and what's drawn over it (areas, lines and points), turned into the style MapLibre GL draws. Kept free of
// the browser, React and MapLibre itself, so node --test checks a map's props become the layers they should.
import { type Flavor, layers as basemapLayers, namedFlavor } from "@protomaps/basemaps";
import type { LayerSpecification, SourceSpecification, StyleSpecification } from "maplibre-gl";

import { type MapArea, type MapColors, type MapLine, type MapSource, attribution } from "@harbinger/ui/lib/map-shapes";

export {
  type MapArea,
  type MapColors,
  type MapLine,
  type MapPoint,
  type MapSource,
  type Position,
  attribution,
  boundsOf,
  closedRing,
  cornersOf,
  fallbackColors,
} from "@harbinger/ui/lib/map-shapes";

/** The basemap's source's name in the style. */
export const BASEMAP = "basemap";
/** The overlays' sources' names in the style. */
export const AREAS = "hb-areas";
export const LINES = "hb-lines";

/**
 * The basemap's flavor in the theme's colors: Protomaps' muted flavor for data drawn over it (white, or black in the
 * dark), its land, water and labels taken from the tokens, so the map sits in the page rather than on it.
 */
export function flavorFrom(colors: MapColors, dark: boolean): Flavor {
  const base = namedFlavor(dark ? "black" : "white");
  return {
    ...base,
    background: colors.muted,
    earth: colors.background,
    water: colors.muted,
    roads_label_minor: colors.mutedForeground,
    roads_label_minor_halo: colors.background,
    roads_label_major: colors.mutedForeground,
    roads_label_major_halo: colors.background,
    ocean_label: colors.mutedForeground,
    subplace_label: colors.mutedForeground,
    subplace_label_halo: colors.background,
    city_label: colors.foreground,
    city_label_halo: colors.background,
    state_label: colors.mutedForeground,
    state_label_halo: colors.background,
    country_label: colors.mutedForeground,
    address_label: colors.mutedForeground,
    address_label_halo: colors.background,
  };
}

/** A position written once: six decimal places (about 10 cm), enough for any place a person goes. */
const round = (n: number) => Math.round(n * 1e6) / 1e6;

/** The areas as a GeoJSON source: each a polygon feature with its color and title. */
export function areasSource(areas: readonly MapArea[], colors: MapColors): SourceSpecification {
  return {
    type: "geojson",
    data: {
      type: "FeatureCollection",
      features: areas
        .filter((a) => a.rings.length > 0 && a.rings[0]!.length >= 4)
        .map((a) => ({
          type: "Feature",
          id: a.id,
          properties: { id: a.id, color: a.color ?? colors.primary, title: a.title ?? "" },
          geometry: { type: "Polygon", coordinates: a.rings.map((r) => r.map(([x, y]) => [round(x), round(y)])) },
        })),
    },
  };
}

/** The lines as a GeoJSON source: each a line feature with its color, and whether it's dashed. */
export function linesSource(lines: readonly MapLine[], colors: MapColors): SourceSpecification {
  return {
    type: "geojson",
    data: {
      type: "FeatureCollection",
      features: lines
        .filter((l) => l.positions.length >= 2)
        .map((l) => ({
          type: "Feature",
          id: l.id,
          properties: { id: l.id, color: l.color ?? colors.primary, title: l.title ?? "", dashed: l.dashed ?? false },
          geometry: { type: "LineString", coordinates: l.positions.map(([x, y]) => [round(x), round(y)]) },
        })),
    },
  };
}

/**
 * The layers drawn over the basemap, bottom to top: each area's fill, faint, then its outline; each line's casing in
 * the background's color, so a route reads over the streets, then the line itself, solid or dashed. Their colors come
 * from each feature's own, so one layer draws every area or line.
 */
export function overlayLayers(colors: MapColors): LayerSpecification[] {
  const own = ["get", "color"] as ["get", string];
  return [
    { id: "hb-area-fill", type: "fill", source: AREAS, paint: { "fill-color": own, "fill-opacity": 0.16 } },
    {
      id: "hb-area-outline",
      type: "line",
      source: AREAS,
      paint: { "line-color": own, "line-width": 2, "line-opacity": 0.9 },
    },
    {
      id: "hb-line-casing",
      type: "line",
      source: LINES,
      layout: { "line-join": "round", "line-cap": "round" },
      paint: { "line-color": colors.background, "line-width": 7 },
    },
    {
      id: "hb-line",
      type: "line",
      source: LINES,
      filter: ["!", ["get", "dashed"]],
      layout: { "line-join": "round", "line-cap": "round" },
      paint: { "line-color": own, "line-width": 4 },
    },
    {
      id: "hb-line-dashed",
      type: "line",
      source: LINES,
      filter: ["get", "dashed"],
      layout: { "line-join": "round" },
      paint: { "line-color": own, "line-width": 3, "line-dasharray": [2, 1.5] },
    },
  ];
}

/**
 * The basemap's layers without the icons it would draw from a sprite sheet, which the map has none of: icons along the
 * roads (one-way arrows, road shields) are left out, and a place's icon with a label (a town's dot and name) keeps its
 * label.
 */
export function withoutIcons(layers: readonly LayerSpecification[]): LayerSpecification[] {
  const out: LayerSpecification[] = [];
  for (const layer of layers) {
    if (layer.type !== "symbol" || !layer.layout || !("icon-image" in layer.layout)) {
      out.push(layer);
    } else if (layer.layout["text-field"] !== undefined && layer.layout["symbol-placement"] !== "line") {
      const { "icon-image": _icon, ...layout } = layer.layout;
      out.push({ ...layer, layout });
    }
  }
  return out;
}

/** What draws the map: the basemap, its source and fonts, and the overlays, for the page at origin. */
export type StyleInput = {
  source: MapSource;
  colors: MapColors;
  dark: boolean;
  areas: readonly MapArea[];
  lines: readonly MapLine[];
  /** The page's origin, which the basemap's addresses are made whole against: MapLibre wants them absolute. */
  origin: string;
  /** The language labels are written in; English unless it says. */
  lang?: string;
};

/**
 * The map's whole style. With a source: Protomaps' layers over OpenStreetMap's tiles, read through the pmtiles
 * protocol, labels included where there are fonts for them. Without one: a blank background in the theme's muted
 * color. Either way the overlays go on top, so a server without tiles still shows every place and route.
 */
export function mapStyle(input: StyleInput): StyleSpecification {
  const { source, colors, dark, origin } = input;
  const sources: StyleSpecification["sources"] = {
    [AREAS]: areasSource(input.areas, colors),
    [LINES]: linesSource(input.lines, colors),
  };
  let base: LayerSpecification[] = [
    { id: "background", type: "background", paint: { "background-color": colors.muted } },
  ];
  const style: StyleSpecification = { version: 8, sources, layers: [] };
  if (source) {
    sources[BASEMAP] = {
      type: "vector",
      url: `pmtiles://${new URL(source.tiles, origin).href}`,
      attribution: `<a href="${attribution.href}">${attribution.text}</a>`,
    };
    const flavor = flavorFrom(colors, dark);
    base = withoutIcons(
      source.glyphs ? basemapLayers(BASEMAP, flavor, { lang: input.lang ?? "en" }) : basemapLayers(BASEMAP, flavor),
    );
    if (source.glyphs) {
      // MapLibre fills in the template itself: the braces are written as they are, never escaped.
      style.glyphs = decodeURI(new URL(source.glyphs, origin).href);
    }
  }
  style.layers = [...base, ...overlayLayers(colors)];
  return style;
}

/** Each item's own color made one MapLibre reads (a token's var() among them), by resolve; those without kept as they are. */
export function withColors<T extends { color?: string }>(items: readonly T[], resolve: (css: string) => string): T[] {
  return items.map((item) => (item.color ? { ...item, color: resolve(item.color) } : item));
}

/** The token a color names, when it's one (var(--chart-1)): its name, --chart-1; null for any other color. */
export function tokenOf(css: string): string | null {
  return /^var\(\s*(--[\w-]+)\s*\)$/.exec(css.trim())?.[1] ?? null;
}

/**
 * A CSS color, as MapLibre reads one: rgb() or rgba(). The tokens are oklch(), which MapLibre may not read, so the
 * browser paints it into one pixel and reads the pixel back. paint does the painting, given the color (a canvas's
 * 2D context in the browser); without it, or for a color it can't paint, the fallback.
 */
export function readableColor(
  css: string,
  paint: ((css: string) => [number, number, number, number] | null) | null,
  fallback: string,
): string {
  const value = css.trim();
  if (value === "" || !paint) {
    return fallback;
  }
  const rgba = paint(value);
  if (!rgba) {
    return fallback;
  }
  const [r, g, b, a] = rgba;
  return a >= 255 ? `rgb(${r}, ${g}, ${b})` : `rgba(${r}, ${g}, ${b}, ${Math.round((a / 255) * 100) / 100})`;
}
