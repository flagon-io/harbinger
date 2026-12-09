// The mark holds together: it fills the box the components give it, stands on its baseline, keeps its point inside
// every box it's drawn in, and the files beside the code (brand/, the sites' favicons) draw these same shapes, so a
// redrawn mark that isn't carried everywhere fails here rather than on a page.
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { test } from "node:test";

import {
  brandModule,
  iconLayout,
  iconSmall,
  leadLayout,
  leadLockup,
  lockup,
  mark,
  markColors,
  markSmall,
  markStemRight,
  palette,
  productLockup,
  wordmarkFace,
} from "./brand.ts";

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

test("the module is a stem: as wide as each of the mark's stems, in the mark's own units", () => {
  const widths = [...mark.d.matchAll(/M([\d.]+) [\d.]+L([\d.]+) /g)].map(([, x0, x1]) => Number(x1) - Number(x0));
  assert.deepEqual(widths, [brandModule.side, brandModule.side]);
  assert.equal(brandModule.of, mark.height);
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

// The blade's underside, from its point back to the left stem: the mark's last curve, sampled, in the mark's units.
function bladeUnderside(steps = 200) {
  const curve = /C[\d. ]+ ([\d.]+) ([\d.]+)C([\d. ]+)Z$/.exec(mark.d);
  assert.ok(curve, "the blade's two curves");
  const [x0, y0] = [Number(curve[1]), Number(curve[2])];
  const [x1, y1, x2, y2, x3, y3] = curve[3].trim().split(/\s+/).map(Number);
  return Array.from({ length: steps + 1 }, (_, i) => {
    const t = i / steps;
    const u = 1 - t;
    return [
      u ** 3 * x0 + 3 * u ** 2 * t * x1 + 3 * u * t ** 2 * x2 + t ** 3 * x3,
      u ** 3 * y0 + 3 * u ** 2 * t * y1 + 3 * u * t ** 2 * y2 + t ** 3 * y3,
    ];
  });
}

test("the lead lockup's mark is the mark as drawn, a lead letter over the cap height", () => {
  assert.ok(leadLockup.markHeight >= 1.2 && leadLockup.markHeight <= 1.4, `${leadLockup.markHeight} cap heights`);
  const stem = new RegExp(`M52 6L${markStemRight} 0V${mark.height}H52Z`);
  assert.match(mark.d, stem, "the right stem's outer edge is where the lead lockup measures from");
  // The face's own space between an H and an A, so the word keeps its rhythm.
  assert.ok(leadLockup.space > 0.1 && leadLockup.space < 0.14);
  const { aOrigin, hMargin, stemRight } = leadLayout();
  assert.ok(Math.abs(aOrigin + wordmarkFace.aBearing - stemRight - leadLockup.space) < 1e-9);
  assert.ok(Math.abs(hMargin + wordmarkFace.hAdvance - aOrigin) < 1e-9);
});

// Past the right stem the blade's underside rises from the cap height: the A, set after it at the face's own spacing,
// sits under it with room to spare. The A's outline, in cap heights from its foot: its left edge leaning in by the
// shoulder at the cap height, then its flat top.
test("the lead lockup's blade clears the A", () => {
  const scale = leadLockup.markHeight / mark.height;
  const foot = markStemRight * scale + leadLockup.space;
  const aEdge = (h: number) => foot + wordmarkFace.aShoulder * Math.min(h, 1);
  let nearest = Infinity;
  for (const [x, y] of bladeUnderside()) {
    const [bx, bh] = [x * scale, (mark.height - y) * scale];
    if (x < markStemRight) continue;
    assert.ok(bh > 0.99, `the blade's underside past the stem, ${bh.toFixed(3)} cap heights up, is over the A's top`);
    // The nearest point of the A's left edge and top, sampled.
    for (let i = 0; i <= 100; i++) {
      const h = i / 100;
      nearest = Math.min(nearest, Math.hypot(bx - aEdge(h), bh - h));
      nearest = Math.min(nearest, Math.hypot(bx - (aEdge(1) + h * 0.3), bh - 1));
    }
  }
  assert.ok(nearest > 0.1, `the blade clears the A by ${nearest.toFixed(3)} cap heights`);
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
  // The lead lockup's, in the face's outline units (a 1600-unit cap height): the mark 1.3 cap heights tall, and the
  // word, its H dropped, moved so the A's foot (at 1103 in the lockup's word) stands leadLockup.space past the stem.
  const cap = 1600;
  const scale = (leadLockup.markHeight * cap) / mark.height;
  const shift = markStemRight * scale + leadLockup.space * cap - 1103;
  for (const color of ["void", "bone"] as const) {
    const file = read(`brand/harbinger-lead-lockup-${color}.svg`);
    const name = `harbinger-lead-lockup-${color}`;
    assert.ok(file.includes(`scale(${+scale.toFixed(3)})" d="${mark.d}"`), `${name}'s mark`);
    assert.ok(file.includes(`translate(${+shift.toFixed(3)} 0)" d="M1103 0 `), `${name}'s word, from its A`);
    assert.ok(file.includes(palette[color]) && file.includes('aria-label="Harbinger"'), `${name}'s color and name`);
  }
  for (const file of [
    "brand/harbinger-favicon.svg",
    "web/www/app/icon.svg",
    "web/app/app/icon.svg",
    "web/docs/app/icon.svg",
  ]) {
    assert.ok(read(file).includes(`d="${iconSmall.d}"`), `${file}'s mark`);
  }
});
