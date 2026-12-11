---
title: Maps
description: "How maps are drawn: OpenStreetMap's tiles in one PMTiles archive in our storage, served by the app, drawn by MapLibre GL."
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

Every map in the product (a territory's area, a day's routes) is one component, `MapView`
([`web/ui/src/components/map.tsx`](../../web/ui/src/components/map.tsx); its
[gallery page](../../web/docs/content/docs/design-system/components/map.mdx)). It draws OpenStreetMap's streets
from tiles we keep ourselves, so a map needs no account anywhere: a self-hosted install has the same map as Cloud.

![The operator's make map-tiles cuts a region out of the planet's daily build and puts it, with its fonts, in the bucket; the browser asks the app's own /map route for byte ranges of the archive, and the app reads them from the bucket](diagrams/maps.svg)

## The pieces

- **The tiles**: OpenStreetMap's data as vector tiles, in the schema `@protomaps/basemaps` styles, in one
  PMTiles archive (`maps/basemap.pmtiles`). A PMTiles archive is read by byte range: the browser asks for the few
  kilobytes of the tiles it shows, never the whole file, so one static object serves the map with no tile server.
- **The fonts** its labels are drawn in: Noto Sans, as MapLibre's glyph ranges (`maps/fonts/<stack>/<range>.pbf`),
  under the SIL Open Font License (`maps/fonts/OFL.txt`).
- **The bucket**: the avatars' bucket, under `maps/`, each object public-read, as the avatars are.
- **The route**: the app's `/map/basemap.pmtiles` and `/map/fonts/...`
  ([`web/app/app/map/[...asset]/route.ts`](../../web/app/app/map/[...asset]/route.ts)) pass each request, its `Range`
  included, to `MAP_TILES_URL` and the answer back, cached an hour (the archive) or a day (fonts). Only those paths
  are passed on; anything else is 404. Being the app's own address, the Content-Security-Policy needs nothing for
  it: the one addition for maps is `worker-src 'self'`, for MapLibre's worker, which Next.js serves with the page's
  scripts.
- **The browser**: [maplibre-gl](https://maplibre.org) draws the map, [pmtiles](https://github.com/protomaps/PMTiles)
  reads the archive, and [@protomaps/basemaps](https://github.com/protomaps/basemaps) styles it, its colors taken from
  the theme's tokens, light or dark. All three load only once a map is on the page.

## The setting

`MAP_TILES_URL` is the public address of the bucket's `maps/` folder. It has no default outside `APP_ENV=local`
(where it's local RustFS's): an install that has no map tiles says `none`, and its maps draw places and routes on a
blank background, saying so. Staging has Delaware's; production says `none` until it has its region's.

## Building a region

`make map-tiles` ([`scripts/map-tiles.sh`](../../scripts/map-tiles.sh)) builds a region and puts it in the bucket:

1. It cuts the region (`BBOX`, west,south,east,north; Delaware unless it says) out of the newest daily PMTiles build of
   the planet with go-pmtiles' `extract`, down to street level (`MAXZOOM`, 15). Only the region's bytes are fetched.
   Delaware is about 55 MB.
2. It fetches the fonts, at a pinned commit.
3. `harbinger map-tiles upload` puts both in the bucket the environment names, as the API's settings do, and
   publishes each; it prints the `MAP_TILES_URL` to set.

```sh
make map-tiles                                   # Delaware, into local RustFS
make map-tiles ENV=staging                       # into staging's bucket: its storage settings in the shell
BBOX=-80.52,39.72,-74.69,42.27 make map-tiles    # another region
UPLOAD=no make map-tiles                         # build only, into .map-tiles/
```

Run it again to refresh the streets; the archive is replaced in place, and browsers pick it up within the hour.

## Hosted tiles

A workspace that wants another provider's streets connects it under Integrations: the Maps category lists the hosted
tile providers as planned connectors. Until one is built, every map uses the install's own tiles.
