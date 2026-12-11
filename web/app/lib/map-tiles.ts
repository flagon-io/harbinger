// The map's files, passed on from object storage to the browser at the app's own address (app/map/[...asset]): the
// PMTiles archive, read a range of bytes at a time, and the fonts its labels are drawn in. The page's
// Content-Security-Policy then allows nothing but the site for them. Kept free of Next.js, so node --test runs it.

import { byteRange, mapAsset } from "@harbinger/config/maps";

/** How long a browser keeps what it read: an hour for the archive, which a new extract replaces; a day for fonts. */
const cacheFor = { tiles: 3600, fonts: 86400 };

/** The headers of storage's answer passed on: what a range read and a cache need, and nothing else of storage's. */
const passed = ["Content-Length", "Content-Range", "ETag", "Last-Modified"];

/**
 * The answer to a request for /map/<segments>, read from the folder at base (MAP_TILES_URL), or null where the
 * install has no tiles. A path that isn't one of the map's files is 404 without asking storage; a range is passed on
 * only as one range of bytes, so a request can't ask storage for more than PMTiles would. Storage's 404 is the
 * browser's (the map then says its streets can't be loaded); storage unreachable, or answering anything else, is 502.
 */
export async function mapFile(
  segments: readonly string[],
  range: string | null,
  base: string | null,
  read: (url: string, init: RequestInit) => Promise<Response> = fetch,
): Promise<Response> {
  const asset = mapAsset(segments);
  if (!asset || !base) {
    return plain(404, "There's no such map file here.");
  }
  const headers: Record<string, string> = {};
  const bytes = byteRange(range);
  if (bytes) headers.Range = bytes;
  let res: Response;
  try {
    res = await read(`${base}/${asset}`, { headers, cache: "no-store", signal: AbortSignal.timeout(10_000) });
  } catch {
    return plain(502, "The map's files can't be read just now.");
  }
  if (res.status === 404 || res.status === 403) {
    await res.body?.cancel();
    return plain(404, "There's no such map file here.");
  }
  if (res.status !== 200 && res.status !== 206) {
    await res.body?.cancel();
    return plain(502, "The map's files can't be read just now.");
  }
  const out = new Headers({
    "Content-Type": asset === "basemap.pmtiles" ? "application/vnd.pmtiles" : "application/x-protobuf",
    "Cache-Control": `public, max-age=${asset === "basemap.pmtiles" ? cacheFor.tiles : cacheFor.fonts}`,
    "Accept-Ranges": "bytes",
  });
  for (const name of passed) {
    const value = res.headers.get(name);
    if (value) out.set(name, value);
  }
  return new Response(res.body, { status: res.status, headers: out });
}

function plain(status: number, message: string): Response {
  return new Response(`${message}\n`, {
    status,
    headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
  });
}
