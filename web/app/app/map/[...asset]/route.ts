import { connection } from "next/server";

import { mapTilesUrl } from "@harbinger/config/maps";

import { mapFile } from "@/lib/map-tiles";

// The map's files, at the app's own address: OpenStreetMap's tiles for the install's region (one PMTiles archive, read
// by range) and the fonts its labels are drawn in, passed on from the folder in object storage MAP_TILES_URL names
// (lib/map-tiles.ts). Open to anyone, as the files themselves are: they're the map's, never anyone's data. Without
// tiles (MAP_TILES_URL=none), every one is 404, and the maps draw places without streets.
export async function GET(request: Request, { params }: RouteContext<"/map/[...asset]">) {
  await connection();
  const { asset } = await params;
  return mapFile(asset, request.headers.get("Range"), mapTilesUrl(process.env));
}
