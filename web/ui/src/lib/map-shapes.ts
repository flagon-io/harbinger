// What a Map shows, as data, and the geometry its component works out without drawing anything: the types of its
// points, lines and areas, the box around them, and a drawn area's ring. Kept apart from the style (map-style.ts),
// which brings the basemap's layers, so the component's own code, which every page with a map loads, stays small.

/** A place on the map, GeoJSON's order: longitude, then latitude, WGS 84. */
export type Position = [longitude: number, latitude: number];

/** A point: a stop, a depot, a place. Drawn as a marker, with its label (a stop's number) inside. */
export type MapPoint = {
  /** Unique among the map's points, and stable while it's drawn. */
  id: string;
  position: Position;
  /** What it is, in words: the marker's name for anyone who can't see it, and its tooltip. */
  title: string;
  /** A few characters drawn inside the marker, such as a stop's number. */
  label?: string;
  /** Its color, any CSS color; the theme's primary unless it says. */
  color?: string;
  /** A depot is drawn square, as where routes start and end. */
  kind?: "place" | "depot";
};

/** A line: one route, through its positions in order. */
export type MapLine = { id: string; positions: Position[]; color?: string; title?: string; dashed?: boolean };

/** An area: a territory, as GeoJSON's polygon, its outer ring then any holes, each closed. */
export type MapArea = { id: string; rings: Position[][]; color?: string; title?: string };

/**
 * Where the basemap comes from: the PMTiles archive of OpenStreetMap's tiles, and the fonts its labels are drawn in
 * (a template with {fontstack} and {range}), each an address on the page's own site. Null draws the overlays on a
 * blank background, which a server without tiles does.
 */
export type MapSource = { tiles: string; glyphs: string | null } | null;

/** The theme's colors a map is drawn in, each a color MapLibre reads (rgb()), from the page's tokens. */
export type MapColors = {
  /** The page's background: the land. */
  background: string;
  /** Muted: water and the blank map. */
  muted: string;
  /** Borders: roads and outlines. */
  border: string;
  /** Text. */
  foreground: string;
  /** Quieter text: most labels. */
  mutedForeground: string;
  /** The theme's primary: what's drawn without a color of its own. */
  primary: string;
};

/** The colors a map is drawn in before it can read the page's: a light theme's, near enough. */
export const fallbackColors: MapColors = {
  background: "rgb(244, 240, 232)",
  muted: "rgb(232, 226, 216)",
  border: "rgb(214, 207, 195)",
  foreground: "rgb(11, 10, 12)",
  mutedForeground: "rgb(101, 95, 88)",
  primary: "rgb(80, 112, 30)",
};

/** What the map must credit: OpenStreetMap's contributors, whose data the streets are (the ODbL). */
export const attribution = { text: "© OpenStreetMap contributors", href: "https://www.openstreetmap.org/copyright" };

/** A position written once: six decimal places (about 10 cm), enough for any place a person goes. */
const round = (n: number) => Math.round(n * 1e6) / 1e6;

/** The box around everything drawn, [[west, south], [east, north]], or null when nothing is. */
export function boundsOf(
  points: readonly MapPoint[],
  lines: readonly MapLine[] = [],
  areas: readonly MapArea[] = [],
): [Position, Position] | null {
  const all: Position[] = [
    ...points.map((p) => p.position),
    ...lines.flatMap((l) => l.positions),
    ...areas.flatMap((a) => a.rings[0] ?? []),
  ].filter(([x, y]) => Number.isFinite(x) && Number.isFinite(y));
  if (all.length === 0) {
    return null;
  }
  let [west, south] = all[0]!;
  let [east, north] = all[0]!;
  for (const [x, y] of all) {
    west = Math.min(west, x);
    east = Math.max(east, x);
    south = Math.min(south, y);
    north = Math.max(north, y);
  }
  return [
    [west, south],
    [east, north],
  ];
}

/**
 * A drawn area's corners as a closed ring, GeoJSON's way (the last position the first), or null with fewer than three
 * corners, which enclose nothing.
 */
export function closedRing(corners: readonly Position[]): Position[] | null {
  if (corners.length < 3) {
    return null;
  }
  return [...corners.map(([x, y]) => [round(x), round(y)] as Position), [round(corners[0]![0]), round(corners[0]![1])]];
}

/** A closed ring's corners, its closing position left off: what a drawing starts from. */
export function cornersOf(ring: readonly Position[] | undefined): Position[] {
  if (!ring || ring.length === 0) {
    return [];
  }
  const [first, last] = [ring[0]!, ring[ring.length - 1]!];
  return first[0] === last[0] && first[1] === last[1] ? ring.slice(0, -1) : [...ring];
}
