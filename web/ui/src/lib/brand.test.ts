// The mark and the wordmark's outlines hold together: each stays inside the box the components give it, and the
// lockups' measures add up, so a regenerated outline that drifts fails here rather than clipping on a page.
import assert from "node:assert/strict";
import { test } from "node:test";

import { iconLayout, mark, markColors, markSmall, palette } from "./brand.ts";
import { arbinger, capitalH, letterLockup, metrics } from "./wordmark-outlines.ts";

// The extent of a path of absolute commands (M, L, H, V, C, Q, Z), counting control points: enough for a bound.
function bounds(d: string) {
  const xs: number[] = [];
  const ys: number[] = [];
  for (const [, cmd, args] of d.matchAll(/([MLHVCQZ])([^MLHVCQZ]*)/g)) {
    const n = args.match(/-?[\d.]+/g)?.map(Number) ?? [];
    assert.ok(n.every(Number.isFinite), `a number in ${cmd}${args}`);
    if (cmd === "H") xs.push(...n);
    else if (cmd === "V") ys.push(...n);
    else n.forEach((v, i) => (i % 2 ? ys : xs).push(v));
  }
  return { minX: Math.min(...xs), maxX: Math.max(...xs), minY: Math.min(...ys), maxY: Math.max(...ys) };
}

test("the mark fills its box, and stands on its baseline", () => {
  const b = bounds(mark.d);
  assert.deepEqual(b, { minX: 0, maxX: mark.width, minY: 0, maxY: mark.height });
  assert.equal(mark.cap, metrics.cap);
});

test("the hinted mark stays on its 16-pixel grid", () => {
  const b = bounds(markSmall.d);
  assert.ok(b.minX >= 0 && b.maxX <= markSmall.size && b.minY >= 0 && b.maxY <= markSmall.size);
});

test("the letters sit between the ascender and the descender", () => {
  for (const [name, d] of [
    ["arbinger", arbinger.d],
    ["H", capitalH.d],
  ]) {
    const b = bounds(d);
    assert.ok(b.minY >= -metrics.ascender, `${name} reaches over the ascender`);
    assert.ok(b.maxY <= metrics.descender, `${name} reaches under the descender`);
  }
  assert.ok(bounds(arbinger.d).maxX <= arbinger.width, "arbinger runs past its width");
});

test("the mark as the H: arbinger starts past the right stem, under the blade, and the lockup ends with it", () => {
  assert.ok(letterLockup.arbingerX > 548, "arbinger overlaps the right stem");
  assert.ok(letterLockup.arbingerX < mark.width, "arbinger no longer tucks under the blade");
  assert.equal(letterLockup.width, letterLockup.arbingerX + arbinger.width);
});

test("the app icon's mark sits inside its tile, the same size in any tile", () => {
  for (const size of [16, 180, 512, 1024]) {
    const { scale, x, y, radius } = iconLayout(size);
    assert.ok(x > 0 && y > 0, `${size}: the mark leaves the tile`);
    assert.ok(x + mark.width * scale < size && y + mark.height * scale < size, `${size}: the mark leaves the tile`);
    assert.ok(radius < size / 2);
  }
  assert.equal(markColors.tile, palette.void);
  assert.equal(markColors.mark, palette.bone);
});
