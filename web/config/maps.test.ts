import assert from "node:assert/strict";
import { test } from "node:test";

import { byteRange, localMapTiles, mapAsset, mapAssets, mapSource, mapTilesUrl } from "./maps.ts";

test("the map's files are compose's RustFS locally, unset, and must be set anywhere else", () => {
  assert.equal(mapTilesUrl({ APP_ENV: "local" }), localMapTiles);
  for (const APP_ENV of ["test", "staging", "production"]) {
    assert.throws(
      () => mapTilesUrl({ APP_ENV }),
      new RegExp(`MAP_TILES_URL is not set in ${APP_ENV}: it takes the URL of the folder`),
    );
  }
});

test("none is said outright, and draws maps without streets", () => {
  for (const APP_ENV of ["local", "test", "staging", "production"]) {
    assert.equal(mapTilesUrl({ APP_ENV, MAP_TILES_URL: "none" }), null);
    assert.equal(mapSource({ APP_ENV, MAP_TILES_URL: "none" }), null);
  }
});

test("a folder's URL, its trailing slash dropped, HTTPS once deployed; the value never printed", () => {
  assert.equal(
    mapTilesUrl({ APP_ENV: "staging", MAP_TILES_URL: "https://bucket.example.dev/maps/" }),
    "https://bucket.example.dev/maps",
  );
  assert.equal(
    mapTilesUrl({ APP_ENV: "test", MAP_TILES_URL: "http://127.0.0.1:9000/b/maps" }),
    "http://127.0.0.1:9000/b/maps",
  );
  for (const [value, why] of [
    ["http://bucket.example.dev/maps", /not an https URL/],
    ["ftp://bucket.example.dev/maps", /not an https URL/],
    ["bucket.example.dev", /not a URL/],
    ["https://bucket.example.dev/maps?x=1", /more than a folder's URL/],
    ["https://user:secret-value@bucket.example.dev/maps", /more than a folder's URL/],
  ] as const) {
    assert.throws(
      () => mapTilesUrl({ APP_ENV: "production", MAP_TILES_URL: value }),
      (err: Error) => why.test(err.message) && !err.message.includes("secret-value"),
      value,
    );
  }
});

test("a page's source is the app's own paths, wherever the files really are", () => {
  assert.deepEqual(mapSource({ APP_ENV: "staging", MAP_TILES_URL: "https://bucket.example.dev/maps" }), {
    tiles: "/map/basemap.pmtiles",
    glyphs: "/map/fonts/{fontstack}/{range}.pbf",
  });
  assert.equal(mapAssets.tiles, "/map/basemap.pmtiles");
});

test("only the archive and the basemap's fonts are passed on, nothing else in the bucket", () => {
  assert.equal(mapAsset(["basemap.pmtiles"]), "basemap.pmtiles");
  assert.equal(mapAsset(["fonts", "Noto Sans Regular", "0-255.pbf"]), "fonts/Noto%20Sans%20Regular/0-255.pbf");
  assert.equal(
    mapAsset(["fonts", "Noto Sans Medium", "65280-65535.pbf"]),
    "fonts/Noto%20Sans%20Medium/65280-65535.pbf",
  );
  for (const refused of [
    [],
    ["other.pmtiles"],
    ["..", "avatars", "x.png"],
    ["fonts", "Comic Sans", "0-255.pbf"],
    ["fonts", "Noto Sans Regular", "0-256.pbf"],
    ["fonts", "Noto Sans Regular", "1-256.pbf"],
    ["fonts", "Noto Sans Regular", "65536-65791.pbf"],
    ["fonts", "Noto Sans Regular", "0-255.pbf", "more"],
    ["basemap.pmtiles", "x"],
  ]) {
    assert.equal(mapAsset(refused), null, refused.join("/"));
  }
});

test("a range request is passed on only as one range of bytes", () => {
  assert.equal(byteRange("bytes=0-16383"), "bytes=0-16383");
  assert.equal(byteRange("bytes=1024-"), "bytes=1024-");
  assert.equal(byteRange(null), null);
  assert.equal(byteRange("bytes=0-1,5-9"), null);
  assert.equal(byteRange("bytes=-500"), null);
  assert.equal(byteRange("items=0-1"), null);
});
