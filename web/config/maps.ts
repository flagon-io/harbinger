// Where the app's maps get their streets: OpenStreetMap's vector tiles for the install's region, one PMTiles archive in
// the install's own object storage, beside the fonts its labels are drawn in (scripts/map-tiles.sh puts both there).
// The browser reads them from the app itself, at /map/..., which passes each range request on to storage
// (app/map/[...asset]/route.ts), so the pages' Content-Security-Policy allows nothing more than the site. Nobody signs
// up for anything: an install's map works from its own bucket. Kept free of Next.js, so node --test runs it as it is.

import { loadEnvironment } from "./index.ts";

/** The setting naming where the map's files are: the folder holding basemap.pmtiles and fonts/, or none. */
export const mapTilesSetting = "MAP_TILES_URL";

/** Locally, compose.yml's RustFS: the folder its bucket lets anyone read (compose/rustfs/bootstrap). */
export const localMapTiles = "http://127.0.0.1:9000/harbinger-avatars/maps";

/** What MAP_TILES_URL takes, for the error that stops the app without it. Its value is never printed. */
const takes =
  "the URL of the folder in object storage holding basemap.pmtiles and fonts/ (scripts/map-tiles.sh), " +
  "such as https://files.example.com/maps, or none for maps without streets";

/**
 * MAP_TILES_URL, read and checked at boot: the folder the map's files are read from, without a trailing slash, or null
 * where it's none (maps then draw places without streets, and say so). It has no default but locally, where it's the
 * RustFS compose.yml runs: anywhere else an unset one stops the app, so maps are never streetless because nobody set
 * it. It must be http(s), and https outside local and test.
 */
export function mapTilesUrl(env: Record<string, string | undefined>): string | null {
  const environment = loadEnvironment(env);
  const value = env[mapTilesSetting]?.trim();
  if (!value) {
    if (environment === "local") return localMapTiles;
    throw new Error(`${mapTilesSetting} is not set in ${environment}: it takes ${takes}`);
  }
  if (value === "none") return null;
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    throw new Error(`${mapTilesSetting} is not a URL: it takes ${takes}`);
  }
  const secure = environment !== "local" && environment !== "test";
  if (url.protocol !== "https:" && (secure || url.protocol !== "http:")) {
    throw new Error(`${mapTilesSetting} is not ${secure ? "an https" : "an http(s)"} URL: it takes ${takes}`);
  }
  if (url.search || url.hash || url.username || url.password) {
    throw new Error(`${mapTilesSetting} is more than a folder's URL: it takes ${takes}`);
  }
  return url.href.replace(/\/+$/, "");
}

/** Where the browser reads the map's files: the app's own path, which the app passes on to storage. */
export const mapAssetsPath = "/map";

/** The basemap's archive, and the fonts' template, as the browser asks for them. */
export const mapAssets = {
  tiles: `${mapAssetsPath}/basemap.pmtiles`,
  glyphs: `${mapAssetsPath}/fonts/{fontstack}/{range}.pbf`,
} as const;

/** The font stacks the basemap's labels use (@protomaps/basemaps), the only ones the app passes on. */
export const mapFonts = ["Noto Sans Regular", "Noto Sans Medium", "Noto Sans Italic"] as const;

/**
 * Whether a path under /map is one of the map's files, and which: the archive, or one range of one of the fonts.
 * Anything else is refused, so the route never reads anything else in the bucket. Returns the object's path under
 * the folder, or null.
 */
export function mapAsset(segments: readonly string[]): string | null {
  if (segments.length === 1 && segments[0] === "basemap.pmtiles") return "basemap.pmtiles";
  if (segments.length === 3 && segments[0] === "fonts") {
    const [, stack, range] = segments as [string, string, string];
    const m = /^(\d{1,5})-(\d{1,5})\.pbf$/.exec(range);
    if (
      (mapFonts as readonly string[]).includes(stack) &&
      m &&
      Number(m[2]) - Number(m[1]) === 255 &&
      Number(m[1]) % 256 === 0 &&
      Number(m[1]) < 65536
    ) {
      return `fonts/${encodeURIComponent(stack)}/${range}`;
    }
  }
  return null;
}

/** The map's source for a page, as the Map component takes it: the app's own paths, or null without tiles. */
export function mapSource(env: Record<string, string | undefined>): { tiles: string; glyphs: string } | null {
  return mapTilesUrl(env) ? { ...mapAssets } : null;
}

/** A range request's Range header, passed on only when it's one range of bytes: what PMTiles asks for. */
export function byteRange(header: string | null): string | null {
  return header && /^bytes=\d+-\d*$/.test(header.trim()) ? header.trim() : null;
}
