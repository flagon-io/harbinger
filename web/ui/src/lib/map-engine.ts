// MapLibre GL, set up once per page and driven by the Map component (components/map.tsx), which loads this module only
// when a map is drawn: MapLibre and its tiles' protocol are a large download, which no page without a map pays for.
import { Map as MapLibreMap, Marker, addProtocol, setWorkerUrl } from "maplibre-gl";
import { Protocol } from "pmtiles";

import {
  type MapColors,
  type MapPoint,
  type Position,
  type StyleInput,
  mapStyle,
  readableColor,
  tokenOf,
  withColors,
} from "./map-style.ts";

let ready = false;

/**
 * Once per page: MapLibre's worker from the site itself, which the Content-Security-Policy allows (worker-src 'self'),
 * never a blob it would have to allow too; and the pmtiles protocol, which reads a PMTiles archive's tiles by HTTP
 * range requests, so the whole region is one file in object storage with nothing to serve it but the site.
 */
function setUp() {
  if (ready) return;
  ready = true;
  setWorkerUrl(new URL("maplibre-gl/dist/maplibre-gl-worker.mjs", import.meta.url).href);
  addProtocol("pmtiles", new Protocol().tile);
}

/** Paints a CSS color into one pixel and reads it back, as [r, g, b, a]: how an oklch() token becomes an rgb(). */
function painter(): ((css: string) => [number, number, number, number] | null) | null {
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = 1;
  const context = canvas.getContext("2d", { willReadFrequently: true });
  if (!context) return null;
  return (css) => {
    context.clearRect(0, 0, 1, 1);
    context.fillStyle = "rgba(0, 0, 0, 0)";
    context.fillStyle = css;
    context.fillRect(0, 0, 1, 1);
    const [r, g, b, a] = context.getImageData(0, 0, 1, 1).data;
    return a === 0 ? null : [r!, g!, b!, a!];
  };
}

/** The page's tokens as the map's colors, read from the element (whose theme they follow), each one MapLibre reads. */
export function themeColors(element: Element, fallback: MapColors): MapColors {
  const css = getComputedStyle(element);
  const paint = painter();
  const read = (token: string, otherwise: string) => readableColor(css.getPropertyValue(token), paint, otherwise);
  return {
    background: read("--background", fallback.background),
    muted: read("--muted", fallback.muted),
    border: read("--border", fallback.border),
    foreground: read("--foreground", fallback.foreground),
    mutedForeground: read("--muted-foreground", fallback.mutedForeground),
    primary: read("--primary", fallback.primary),
  };
}

/**
 * The input with each area's and line's own color made one MapLibre reads: a token (var(--chart-2)) read from the
 * element, and any CSS color painted to rgb().
 */
function resolved(element: Element, input: Omit<StyleInput, "origin">): Omit<StyleInput, "origin"> {
  const css = getComputedStyle(element);
  const paint = painter();
  const resolve = (color: string) => {
    const token = tokenOf(color);
    return readableColor(token ? css.getPropertyValue(token) : color, paint, input.colors.primary);
  };
  return { ...input, areas: withColors(input.areas, resolve), lines: withColors(input.lines, resolve) };
}

/** A map on the page, as the component drives it. */
export type Engine = {
  /** Draws the style again: new colors, sources or overlays. MapLibre changes only what differs. */
  restyle(input: Omit<StyleInput, "origin">): void;
  /** Puts a marker at each point, moving or dropping those already there; answers each point's element by its ID. */
  markers(points: readonly MapPoint[]): Map<string, HTMLElement>;
  /** Fits the view around a box, or goes to a center, at once when reduced motion is asked for. */
  fit(bounds: [Position, Position] | null, fallback: { center: Position; zoom: number }): void;
  zoomBy(delta: number): void;
  /** Where the view's center is. */
  center(): Position;
  /** Calls back with where on the map someone clicked. */
  onClick(listener: (at: Position) => void): void;
  /** Whether the basemap loaded: false once its tiles couldn't be read. */
  onBasemapError(listener: () => void): void;
  remove(): void;
};

const reducedMotion = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

/**
 * A map in container, named label for assistive technology, drawn from input. MapLibre's own controls and attribution
 * are left off: the component draws ours, in the system's style, reachable by keyboard. The canvas takes focus, and
 * then the arrow keys pan and + and - zoom (MapLibre's keyboard handler). Throws where the browser can't draw WebGL.
 */
export function createEngine(
  container: HTMLElement,
  label: string,
  input: Omit<StyleInput, "origin">,
  view: { center: Position; zoom: number },
): Engine {
  setUp();
  const origin = window.location.origin;
  const map = new MapLibreMap({
    container,
    style: mapStyle({ ...resolved(container, input), origin }),
    center: view.center,
    zoom: view.zoom,
    attributionControl: false,
    dragRotate: false,
    pitchWithRotate: false,
    touchPitch: false,
    maxZoom: 18,
    fadeDuration: reducedMotion() ? 0 : 300,
    locale: { "Map.Title": label, "Marker.Title": "Place" },
  });
  map.touchZoomRotate.disableRotation();
  const placed = new Map<string, Marker>();
  const basemapErrors: (() => void)[] = [];
  map.on("error", (e) => {
    const source = (e as { sourceId?: string }).sourceId;
    if (source === "basemap") basemapErrors.forEach((f) => f());
  });
  return {
    restyle(next) {
      map.setStyle(mapStyle({ ...resolved(container, next), origin }));
    },
    markers(points) {
      const seen = new Set<string>();
      const elements = new Map<string, HTMLElement>();
      for (const point of points) {
        seen.add(point.id);
        let marker = placed.get(point.id);
        if (!marker) {
          const element = document.createElement("div");
          marker = new Marker({ element, anchor: "center" }).setLngLat(point.position).addTo(map);
          placed.set(point.id, marker);
        } else {
          marker.setLngLat(point.position);
        }
        const element = marker.getElement();
        element.setAttribute("role", "img");
        element.setAttribute("aria-label", point.title);
        element.title = point.title;
        elements.set(point.id, element);
      }
      for (const [id, marker] of placed) {
        if (!seen.has(id)) {
          marker.remove();
          placed.delete(id);
        }
      }
      return elements;
    },
    fit(bounds, fallback) {
      const animate = !reducedMotion();
      if (!bounds) {
        map.jumpTo(fallback);
        return;
      }
      const [[w, s], [e, n]] = bounds;
      if (w === e && s === n) {
        map.easeTo({ center: [w, s], zoom: 14, animate });
        return;
      }
      map.fitBounds(bounds, { padding: 48, maxZoom: 15, animate });
    },
    zoomBy(delta) {
      map.zoomTo(map.getZoom() + delta, { animate: !reducedMotion() });
    },
    center() {
      const c = map.getCenter();
      return [c.lng, c.lat];
    },
    onClick(listener) {
      map.on("click", (e) => listener([e.lngLat.lng, e.lngLat.lat]));
    },
    onBasemapError(listener) {
      basemapErrors.push(listener);
    },
    remove() {
      placed.clear();
      map.remove();
    },
  };
}
