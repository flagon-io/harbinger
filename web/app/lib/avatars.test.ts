import assert from "node:assert/strict";
import { test } from "node:test";

import { AVATAR_MAX_ZOOM, cropSquare, unusablePicture } from "./avatars.ts";

test("an avatar is the middle square of the picture, smaller as it's zoomed", () => {
  assert.deepEqual(cropSquare(400, 300, 1), { x: 50, y: 0, side: 300 });
  assert.deepEqual(cropSquare(300, 400, 1), { x: 0, y: 50, side: 300 });
  assert.deepEqual(cropSquare(400, 300, 2), { x: 125, y: 75, side: 150 });
});

test("a zoom out of range is brought into it", () => {
  assert.deepEqual(cropSquare(400, 300, 0.5), cropSquare(400, 300, 1));
  assert.deepEqual(cropSquare(400, 300, 10), cropSquare(400, 300, AVATAR_MAX_ZOOM));
  assert.deepEqual(cropSquare(400, 300, Number.NaN), cropSquare(400, 300, 1));
});

test("only a picture a browser can draw, and not too large, can be chosen", () => {
  assert.equal(unusablePicture({ type: "image/jpeg", size: 3_000_000 }), undefined);
  assert.equal(unusablePicture({ type: "image/gif", size: 1 }), undefined);
  assert.match(unusablePicture({ type: "image/svg+xml", size: 1 }) ?? "", /PNG, JPEG, WebP or GIF/);
  assert.match(unusablePicture({ type: "application/pdf", size: 1 }) ?? "", /PNG, JPEG, WebP or GIF/);
  assert.match(unusablePicture({ type: "image/png", size: 21 * 1024 * 1024 }) ?? "", /too large/);
});
