// The mark holds together: it fills the box the components give it, stands on its baseline, keeps its point inside
// every box it's drawn in, and the files beside the code (brand/, the sites' favicons) draw these same shapes, so a
// redrawn mark that isn't carried everywhere fails here rather than on a page.
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { test } from "node:test";

import { iconLayout, iconSmall, lockup, mark, markColors, markSmall, palette, productLockup } from "./brand.ts";

const repo = new URL("../../../../", import.meta.url);
const read = (path: string) => readFileSync(new URL(path, repo), "utf8");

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

test("the mark fills its box, its point the right edge and its stems' feet the bottom", () => {
  assert.deepEqual(bounds(mark.d), { minX: 0, maxX: mark.width, minY: 0, maxY: mark.height });
  // The blade ends in one sharp point: the only place the shape reaches its right edge.
  assert.equal(mark.d.match(new RegExp(`\\b${mark.width} `, "g"))?.length, 1);
  // Two stems and the blade, so the do-and-don't page can turn the blade on its own.
  assert.equal(mark.d.split("Z").filter(Boolean).length, 3);
});

test("the stems are the same width and the same height", () => {
  const stems = [...mark.d.matchAll(/M([\d.]+) ([\d.]+)L([\d.]+) ([\d.]+)V([\d.]+)H([\d.]+)Z/g)].map((m) =>
    m.slice(1).map(Number),
  );
  assert.equal(stems.length, 2);
  const [[l0, , l1, lTop, lFoot], [r0, , r1, rTop, rFoot]] = stems;
  assert.equal(l1 - l0, r1 - r0, "the stems' widths differ");
  assert.equal(lTop, rTop, "the stems' tops differ");
  assert.equal(lFoot, rFoot, "the stems' feet differ");
});

test("the mark's area center lies inside its box, left of its middle (the stems outweigh the blade)", () => {
  assert.ok(mark.centroid.x > 0 && mark.centroid.x < mark.width / 2);
  assert.ok(mark.centroid.y > 0 && mark.centroid.y < mark.height);
});

test("the hinted mark stays on its 16-pixel grid, its stems on whole pixels", () => {
  const b = bounds(markSmall.d);
  assert.ok(b.minX >= 0 && b.maxX <= markSmall.size && b.minY >= 0 && b.maxY <= markSmall.size);
  for (const [, x] of markSmall.d.matchAll(/M([\d.]+) 15V/g)) assert.ok(Number.isInteger(Number(x)), `a stem at ${x}`);
});

test("the blade leaves the left stem where an H's crossbar sits, leaving the open bottom clear", () => {
  const blade = mark.d.split("Z")[2];
  const nums = blade.match(/[\d.]+/g)!.map(Number);
  const [heelX, heelTop] = nums;
  const heelUnder = nums[nums.length - 1];
  assert.equal(heelX, 18, "the blade leaves the left stem's inner edge");
  // Its underside meets the stem between 45% and 60% of the way down, as an H's crossbar would.
  assert.ok(heelUnder / mark.height > 0.45 && heelUnder / mark.height < 0.6, `the heel's underside at ${heelUnder}`);
  assert.ok(heelTop < heelUnder);
});

test("the hinted favicon keeps its mark on whole-pixel stems, inside the tile's rounded corners", () => {
  const b = bounds(iconSmall.d);
  assert.ok(b.minX >= 2 && b.minY >= 2 && b.maxY <= iconSmall.size - 2, "the mark leaves a margin of two");
  const stems = [...iconSmall.d.matchAll(/M([\d.]+) 14V[\d.]+L([\d.]+) /g)].map((m) => [Number(m[1]), Number(m[2])]);
  assert.equal(stems.length, 2);
  for (const [left, right] of stems) {
    assert.ok(Number.isInteger(left) && Number.isInteger(right), `a stem at ${left}`);
    assert.equal(right - left, 3, "a stem three pixels wide");
  }
  // The blade's point, its rightmost, stays inside the top right corner's curve.
  const { size, radius } = iconSmall;
  const nums = iconSmall.d.match(/[\d.]+/g)!.map(Number);
  const i = nums.findIndex((n, j) => j % 2 === 0 && n === b.maxX);
  const corner = Math.hypot(b.maxX - (size - radius), Math.max(0, radius - nums[i + 1]));
  assert.ok(b.maxX <= size - 1 && corner < radius - 1, "the blade's point reaches the tile's corner");
  assert.ok(iconSmall.radius / iconSmall.size > 0.2 && iconSmall.radius / iconSmall.size < 0.25);
});

test("the lockup's mark stands a little over the cap height, its gap about a third of its width", () => {
  assert.ok(lockup.markHeight > 1 && lockup.markHeight < 1.25);
  assert.ok(lockup.gap >= 0.25 && lockup.gap <= 0.35);
});

// Beside flat capitals, the stems' sloped tops straddle the cap height: their low corners just under it, their peaks
// just over it, so the mark looks level with the word rather than taller or shorter.
test("the lockup's stems straddle the word's cap height", () => {
  const stem = /M0 ([\d.]+)L18 0V/.exec(mark.d);
  assert.ok(stem, "the left stem's sloped top");
  const low = ((mark.height - Number(stem[1])) / mark.height) * lockup.markHeight;
  assert.ok(low > 0.95 && low < 1, `the stems' low corners at ${low.toFixed(3)} cap heights`);
  assert.ok(lockup.markHeight > 1 && lockup.markHeight < 1.1, `the peaks at ${lockup.markHeight} cap heights`);
});

test("the wordmark sets the name in the wordmark's capitals, ExtraBold", () => {
  const source = read("web/ui/src/components/wordmark.tsx");
  for (const cls of ["font-wordmark", "font-extrabold", "uppercase"]) assert.ok(source.includes(cls), cls);
  assert.ok(!existsSync(new URL("brand/harbinger-mark-blood.svg", repo)), "the retired accent's files are gone");
});

// Big Shoulders' slash runs from a quarter of a cap height under the baseline to the cap height (its outline, -400 to
// 1600 of its 1600-unit cap): lifted, it overshoots the mark's peak and its feet by the same.
test("the product lockup's slash, lifted, overshoots the mark's top and its feet evenly", () => {
  const [bottom, top] = [-0.25 + productLockup.lift, 1 + productLockup.lift];
  const over = top - lockup.markHeight;
  const under = -bottom;
  assert.ok(over > 0 && under > 0, "the slash reaches past the mark both ways");
  assert.ok(Math.abs(over - under) < 0.01, `over the top by ${over.toFixed(3)}, under the feet by ${under.toFixed(3)}`);
});

test("the app icon's mark sits inside its tile, nudged right of center, the same size in any tile", () => {
  for (const size of [16, 180, 512, 1024]) {
    for (const inset of [0.2, 0.27]) {
      const { scale, x, y, radius } = iconLayout(size, inset);
      assert.ok(x > 0 && y > 0, `${size}: the mark leaves the tile`);
      assert.ok(x + mark.width * scale < size && y + mark.height * scale < size, `${size}: the mark leaves the tile`);
      assert.ok(x > (size - mark.width * scale) / 2, `${size}: the mark isn't nudged right`);
      assert.ok(radius < size / 2);
    }
  }
  // maskable: the whole mark inside the middle 80% a platform's crop keeps
  const { scale, x, y } = iconLayout(512, 0.27);
  const r = 0.4 * 512;
  for (const [px, py] of [
    [x, y],
    [x + mark.width * scale, y],
    [x, y + mark.height * scale],
    [x + mark.width * scale, y + mark.height * scale],
  ]) {
    assert.ok(Math.hypot(px - 256, py - 256) < r, "the maskable icon's mark reaches the crop");
  }
  assert.equal(markColors.tile, palette.void);
  assert.equal(markColors.mark, palette.acid);
});

test("brand/'s files and the sites' favicons draw the mark as brand.ts does", () => {
  for (const color of ["void", "bone", "acid"] as const) {
    const markFile = read(`brand/harbinger-mark-${color}.svg`);
    assert.ok(markFile.includes(`viewBox="0 0 ${mark.width} ${mark.height}"`), `harbinger-mark-${color}'s box`);
    assert.ok(markFile.includes(`d="${mark.d}"`), `harbinger-mark-${color}'s shape`);
    assert.ok(markFile.includes(palette[color]), `harbinger-mark-${color}'s color`);
    const lockupFile = read(`brand/harbinger-lockup-${color}.svg`);
    assert.ok(lockupFile.includes(`d="${mark.d}"`), `harbinger-lockup-${color}'s mark`);
    assert.ok(lockupFile.includes(palette[color]), `harbinger-lockup-${color}'s color`);
  }
  assert.ok(read("brand/harbinger-app-icon.svg").includes(`d="${mark.d}"`), "the app icon's mark");
  for (const file of ["brand/harbinger-favicon.svg", "web/www/app/icon.svg", "web/docs/app/icon.svg"]) {
    assert.ok(read(file).includes(`d="${iconSmall.d}"`), `${file}'s mark`);
  }
});
