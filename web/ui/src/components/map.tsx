"use client";

import { CrosshairIcon, MinusIcon, PlusIcon, ScanIcon, Trash2Icon, Undo2Icon } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { createPortal } from "react-dom";

import { Button } from "@harbinger/ui/components/ui/button";
import { ButtonGroup } from "@harbinger/ui/components/ui/button-group";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import type { Engine } from "@harbinger/ui/lib/map-engine";
import {
  type MapArea,
  type MapLine,
  type MapPoint,
  type MapSource,
  type Position,
  attribution,
  boundsOf,
  closedRing,
  fallbackColors,
} from "@harbinger/ui/lib/map-shapes";
import { cn } from "@harbinger/ui/lib/utils";

export type { MapArea, MapLine, MapPoint, MapSource, Position } from "@harbinger/ui/lib/map-shapes";

/** A drawing of an area on the map: its corners so far, and what's told when one's added, moved back or cleared. */
export type MapDrawing = { corners: Position[]; onChange: (corners: Position[]) => void; color?: string };

export type MapViewProps = {
  /** What the map shows, in words: its name for assistive technology ("Map of the territories"). */
  label: string;
  /** Where the basemap comes from (the app's, from its settings), or null for the places alone, on a blank map. */
  source: MapSource;
  points?: readonly MapPoint[];
  lines?: readonly MapLine[];
  areas?: readonly MapArea[];
  /** Draws an area: a click on the map, or Add corner at the center by keyboard, adds a corner. */
  drawing?: MapDrawing;
  /** Where the map looks with nothing to fit around. */
  view?: { center: Position; zoom: number };
  /** Its size: 20rem tall unless it says. */
  className?: string;
  /** What's said under the map, beside the attribution: a key to its colors, say. */
  children?: ReactNode;
};

/** Where a map looks with nothing on it and no view of its own: the whole of the contiguous United States. */
export const defaultView: { center: Position; zoom: number } = { center: [-98.5, 39.5], zoom: 3 };

const root = () => document.documentElement;

/** Whether the page is dark: the theme's class on <html>, which ThemeProvider sets, watched as it changes. */
function subscribeTheme(onChange: () => void) {
  const observer = new MutationObserver(onChange);
  observer.observe(root(), { attributes: true, attributeFilter: ["class"] });
  return () => observer.disconnect();
}

/** The drawn area so far, as the map draws it: a closed ring once it has three corners, its corners as points. */
export function drawingOverlay(drawing: MapDrawing | undefined): { areas: MapArea[]; points: MapPoint[] } {
  if (!drawing) {
    return { areas: [], points: [] };
  }
  const ring = closedRing(drawing.corners);
  return {
    areas: ring ? [{ id: "drawing", rings: [ring], color: drawing.color, title: "The area being drawn" }] : [],
    points: drawing.corners.map((position, i) => ({
      id: `corner-${i}`,
      position,
      title: `Corner ${i + 1}`,
      label: String(i + 1),
      color: drawing.color,
    })),
  };
}

/**
 * A map: OpenStreetMap's streets, served by the app from its own storage as one PMTiles archive and drawn in the
 * browser by MapLibre GL, in the theme's colors, light or dark; and over them areas (territories), lines (routes) and
 * points (stops and depots, a stop's number inside its marker). It fits itself around what it shows. Its controls are
 * ours, buttons a keyboard reaches: zoom in and out, and show everything; the map itself takes focus too, and then
 * the arrow keys pan it. Without a source it draws the places alone, on a blank map, and says so. MapLibre is loaded
 * only once a map is on the page, so no page without one downloads it.
 *
 * Text beside the map says what it shows (a list of the stops, the territories by name): the map is a picture of it,
 * never the only way to read it.
 */
export function MapView({
  label,
  source,
  points = [],
  lines = [],
  areas = [],
  drawing,
  view = defaultView,
  className,
  children,
}: MapViewProps) {
  const host = useRef<HTMLDivElement>(null);
  const [engine, setEngine] = useState<Engine | null>(null);
  const [failed, setFailed] = useState(false);
  const [basemapFailed, setBasemapFailed] = useState(false);
  const [elements, setElements] = useState<Map<string, HTMLElement>>(new Map());
  const dark = useSyncExternalStore(
    subscribeTheme,
    () => root().classList.contains("dark"),
    () => false,
  );
  const drawn = drawingOverlay(drawing);
  const allAreas = [...areas, ...drawn.areas];
  const allPoints = [...points, ...drawn.points];
  const basemap = basemapFailed ? null : source;
  // What the effects read without starting over when it changes: the latest props.
  const latest = useRef({ allAreas, allPoints, lines, basemap, dark, view, label, drawing });
  latest.current = { allAreas, allPoints, lines, basemap, dark, view, label, drawing };

  // Made once: MapLibre and its protocol loaded, then the map, fitted around what it shows.
  useEffect(() => {
    let cancelled = false;
    let made: Engine | null = null;
    import("@harbinger/ui/lib/map-engine").then(
      ({ createEngine, themeColors }) => {
        const element = host.current;
        if (cancelled || !element) return;
        const now = latest.current;
        try {
          made = createEngine(
            element,
            now.label,
            {
              source: now.basemap,
              colors: themeColors(element, fallbackColors),
              dark: now.dark,
              areas: now.allAreas,
              lines: now.lines,
            },
            now.view,
          );
        } catch {
          setFailed(true);
          return;
        }
        made.onBasemapError(() => setBasemapFailed(true));
        made.onClick((at) => {
          const d = latest.current.drawing;
          d?.onChange([...d.corners, at]);
        });
        made.fit(boundsOf(now.allPoints, now.lines, now.allAreas), now.view);
        setEngine(made);
      },
      () => setFailed(true),
    );
    return () => {
      cancelled = true;
      made?.remove();
    };
  }, []);

  // Drawn again as the theme, the basemap or the overlays change: MapLibre changes only what differs.
  const overlays = JSON.stringify([allAreas, lines]);
  useEffect(() => {
    if (!engine || !host.current) return;
    const now = latest.current;
    import("@harbinger/ui/lib/map-engine").then(({ themeColors }) => {
      if (!host.current) return;
      engine.restyle({
        source: now.basemap,
        colors: themeColors(host.current, fallbackColors),
        dark: now.dark,
        areas: now.allAreas,
        lines: now.lines,
      });
    });
  }, [engine, dark, basemap, overlays]);

  const markerKey = JSON.stringify(allPoints);
  useEffect(() => {
    if (engine) setElements(engine.markers(latest.current.allPoints));
  }, [engine, markerKey]);

  // Fitted again when what's shown is replaced (another day's routes), never as a drawing grows under the pointer.
  const fitKey = JSON.stringify([points.map((p) => p.position), lines.map((l) => l.id), areas.map((a) => a.id)]);
  const fitted = useRef(fitKey);
  useEffect(() => {
    if (!engine || fitted.current === fitKey) return;
    fitted.current = fitKey;
    const now = latest.current;
    engine.fit(boundsOf(now.allPoints, now.lines, now.allAreas), now.view);
  }, [engine, fitKey]);

  const fitAll = () => engine?.fit(boundsOf(allPoints, lines, allAreas), view);
  const notice = failed
    ? "This browser can't draw the map."
    : !source
      ? "No map tiles on this server: places are shown without streets."
      : basemapFailed
        ? "The map's streets can't be loaded just now: places are shown without them."
        : null;

  return (
    <div className="flex flex-col gap-2" data-map="">
      <div className={cn("bg-muted relative h-80 overflow-hidden rounded-lg border", className)}>
        <div ref={host} className="size-full" />
        {!engine && !failed && <Skeleton className="absolute inset-0 rounded-none" aria-hidden />}
        {drawing && engine && (
          <CrosshairIcon
            aria-hidden
            className="text-foreground pointer-events-none absolute top-1/2 left-1/2 size-6 -translate-1/2"
          />
        )}
        <ButtonGroup orientation="vertical" aria-label="Map controls" className="absolute top-2 right-2">
          <Button
            type="button"
            variant="outline"
            size="icon-sm"
            aria-label="Zoom in"
            disabled={!engine}
            onClick={() => engine?.zoomBy(1)}
          >
            <PlusIcon aria-hidden />
          </Button>
          <Button
            type="button"
            variant="outline"
            size="icon-sm"
            aria-label="Zoom out"
            disabled={!engine}
            onClick={() => engine?.zoomBy(-1)}
          >
            <MinusIcon aria-hidden />
          </Button>
          <Button
            type="button"
            variant="outline"
            size="icon-sm"
            aria-label="Show everything"
            disabled={!engine}
            onClick={fitAll}
          >
            <ScanIcon aria-hidden />
          </Button>
        </ButtonGroup>
        {notice && (
          <p className="bg-background text-muted-foreground absolute inset-x-2 bottom-2 w-fit rounded-md border px-2 py-1 text-xs">
            {notice}
          </p>
        )}
      </div>
      {drawing && (
        <div className="flex flex-wrap gap-2" role="group" aria-label="Draw the area">
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={!engine}
            onClick={() => engine && drawing.onChange([...drawing.corners, engine.center()])}
          >
            <CrosshairIcon aria-hidden data-icon="inline-start" />
            Add corner at the center
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={drawing.corners.length === 0}
            onClick={() => drawing.onChange(drawing.corners.slice(0, -1))}
          >
            <Undo2Icon aria-hidden data-icon="inline-start" />
            Take back a corner
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={drawing.corners.length === 0}
            onClick={() => drawing.onChange([])}
          >
            <Trash2Icon aria-hidden data-icon="inline-start" />
            Clear the area
          </Button>
        </div>
      )}
      {(children || basemap) && (
        <div className="text-muted-foreground flex flex-wrap items-start justify-between gap-x-4 gap-y-1 text-xs">
          <div className="min-w-0">{children}</div>
          {basemap && (
            <a href={attribution.href} className="underline-offset-4 hover:underline" rel="noreferrer" target="_blank">
              {attribution.text}
            </a>
          )}
        </div>
      )}
      {allPoints.map((point) => {
        const element = elements.get(point.id);
        return element ? createPortal(<Marker point={point} />, element, point.id) : null;
      })}
    </div>
  );
}

/**
 * A point's marker: a ring in its color (a depot's square) around its label, the text in the theme's own colors so it
 * reads whatever the point's color is.
 */
function Marker({ point }: { point: MapPoint }) {
  return (
    <span
      aria-hidden
      className={cn(
        "bg-background text-foreground flex h-6 min-w-6 items-center justify-center border-[3px] px-1 text-xs font-semibold shadow-sm",
        point.kind === "depot" ? "rounded-sm" : "rounded-full",
        !point.color && "border-primary",
      )}
      style={point.color ? { borderColor: point.color } : undefined}
    >
      {point.label}
    </span>
  );
}
