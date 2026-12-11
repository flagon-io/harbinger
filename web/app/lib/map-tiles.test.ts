import assert from "node:assert/strict";
import { test } from "node:test";

import { mapFile } from "./map-tiles.ts";

const base = "https://bucket.example.dev/maps";

/** A storage that answers with status and headers, and records what it was asked. */
function storage(status: number, headers: Record<string, string> = {}, body = "bytes") {
  const asked: { url: string; headers: Record<string, string> }[] = [];
  const read = async (url: string, init: RequestInit) => {
    asked.push({ url, headers: (init.headers ?? {}) as Record<string, string> });
    return new Response(status === 204 ? null : body, { status, headers });
  };
  return { asked, read };
}

test("a range of the archive is read from storage and passed on, with what a range read needs", async () => {
  const s = storage(206, {
    "Content-Range": "bytes 0-16383/52428800",
    "Content-Length": "16384",
    ETag: '"abc"',
    "X-Amz-Request-Id": "storage's own",
  });
  const res = await mapFile(["basemap.pmtiles"], "bytes=0-16383", base, s.read);
  assert.equal(res.status, 206);
  assert.deepEqual(s.asked, [{ url: `${base}/basemap.pmtiles`, headers: { Range: "bytes=0-16383" } }]);
  assert.equal(res.headers.get("Content-Range"), "bytes 0-16383/52428800");
  assert.equal(res.headers.get("ETag"), '"abc"');
  assert.equal(res.headers.get("Content-Type"), "application/vnd.pmtiles");
  assert.equal(res.headers.get("Accept-Ranges"), "bytes");
  assert.equal(res.headers.get("Cache-Control"), "public, max-age=3600");
  assert.equal(res.headers.get("X-Amz-Request-Id"), null, "nothing else of storage's");
  assert.equal(await res.text(), "bytes");
});

test("a font's range is read from its folder, named as storage keeps it", async () => {
  const s = storage(200);
  const res = await mapFile(["fonts", "Noto Sans Regular", "0-255.pbf"], null, base, s.read);
  assert.equal(res.status, 200);
  assert.equal(s.asked[0]?.url, `${base}/fonts/Noto%20Sans%20Regular/0-255.pbf`);
  assert.deepEqual(s.asked[0]?.headers, {}, "no range asked for, none passed on");
  assert.equal(res.headers.get("Content-Type"), "application/x-protobuf");
  assert.equal(res.headers.get("Cache-Control"), "public, max-age=86400");
});

test("anything but the map's files is 404 without asking storage, and so is everything without tiles", async () => {
  const s = storage(200);
  for (const segments of [
    ["avatars", "someone.png"],
    ["..", "secret"],
    ["basemap.pmtiles", "more"],
  ]) {
    assert.equal((await mapFile(segments, null, base, s.read)).status, 404);
  }
  assert.equal((await mapFile(["basemap.pmtiles"], null, null, s.read)).status, 404);
  assert.equal(s.asked.length, 0);
});

test("a range that isn't one range of bytes isn't passed on", async () => {
  const s = storage(200);
  await mapFile(["basemap.pmtiles"], "bytes=0-1,5-9", base, s.read);
  assert.deepEqual(s.asked[0]?.headers, {});
});

test("storage's missing file is 404; storage failing, or unreachable, is 502", async () => {
  assert.equal((await mapFile(["basemap.pmtiles"], null, base, storage(404).read)).status, 404);
  assert.equal((await mapFile(["basemap.pmtiles"], null, base, storage(403).read)).status, 404);
  assert.equal((await mapFile(["basemap.pmtiles"], null, base, storage(500).read)).status, 502);
  const down = async () => {
    throw new TypeError("fetch failed");
  };
  const res = await mapFile(["basemap.pmtiles"], null, base, down);
  assert.equal(res.status, 502);
  assert.equal(res.headers.get("Cache-Control"), "no-store");
});
