import assert from "node:assert/strict";
import { test } from "node:test";

import { metaContents, pngSize } from "./cards.ts";

test("a page's tags are read by property or name, in order, their entities undone", () => {
  const html = `<head><meta property="og:image" content="https://example.test/og?a=1&amp;b=2"/>
    <meta property="og:image:width" content="1200"/><meta name="twitter:card" content="summary_large_image"/></head>`;
  assert.deepEqual(metaContents(html, "og:image"), ["https://example.test/og?a=1&b=2"]);
  assert.deepEqual(metaContents(html, "og:image:width"), ["1200"]);
  assert.deepEqual(metaContents(html, "twitter:card"), ["summary_large_image"]);
  assert.deepEqual(metaContents(html, "twitter:image"), []);
});

test("a PNG's size is read from its header, and anything else isn't a PNG", () => {
  const png = new Uint8Array(24);
  png.set([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 13, 0x49, 0x48, 0x44, 0x52]);
  new DataView(png.buffer).setUint32(16, 1200);
  new DataView(png.buffer).setUint32(20, 630);
  assert.deepEqual(pngSize(png), { width: 1200, height: 630 });
  assert.equal(pngSize(new TextEncoder().encode("<!doctype html><html></html>")), null);
});
