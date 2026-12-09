// The mark holds together: it fills the box the components give it, stands on its baseline, keeps its tip inside
// every box it's drawn in, and the files beside the code (brand/, the sites' favicons) draw these same shapes, so a
// redrawn mark that isn't carried everywhere fails here rather than on a page.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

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
  palette,
  productLockup,
  wordmarkFace,
} from "./brand.ts";

const repo = new URL("../../../../", import.meta.url);
const read = (path: string) => readFileSync(new URL(path, repo), "utf8");

type Point = [number, number];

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

// A path of absolute M, L, H, V, C and Z commands as the outlines it draws, each curve sampled, one per subpath.
function outlines(d: string, steps = 64): Point[][] {
  const shapes: Point[][] = [];
  let at: Point = [0, 0];
  for (const [, cmd, args] of d.matchAll(/([MLHVCZ])([^MLHVCZ]*)/g)) {
    const n = args.match(/-?[\d.]+/g)?.map(Number) ?? [];
    if (cmd === "M") shapes.push([(at = [n[0], n[1]])]);
    else if (cmd === "L") shapes.at(-1)!.push((at = [n[0], n[1]]));
    else if (cmd === "H") shapes.at(-1)!.push((at = [n[0], at[1]]));
    else if (cmd === "V") shapes.at(-1)!.push((at = [at[0], n[0]]));
    else if (cmd === "C") {
      const [p0, p1, p2, p3] = [at, [n[0], n[1]], [n[2], n[3]], [n[4], n[5]]];
      for (let i = 1; i <= steps; i++) {
        const t = i / steps;
        const u = 1 - t;
        const c = [u ** 3, 3 * u * u * t, 3 * u * t * t, t ** 3];
        shapes.at(-1)!.push([0, 1].map((k) => c[0] * p0[k] + c[1] * p1[k] + c[2] * p2[k] + c[3] * p3[k]) as Point);
      }
      at = p3 as Point;
    }
  }
  return shapes;
}

// Where an outline crosses the vertical line at x: the runs it fills there, top to bottom.
function runsAt(outline: Point[], x: number): [number, number][] {
  const ys: number[] = [];
  outline.forEach(([x0, y0], i) => {
    const [x1, y1] = outline[(i + 1) % outline.length];
    if ((x0 <= x && x < x1) || (x1 <= x && x < x0)) ys.push(y0 + ((x - x0) * (y1 - y0)) / (x1 - x0));
  });
  ys.sort((a, b) => a - b);
  return Array.from({ length: ys.length / 2 }, (_, i) => [ys[2 * i], ys[2 * i + 1]]);
}

const blade = () => outlines(mark.d)[2];

test("the mark fills its box, its tip the right edge and its stems' feet the bottom", () => {
  assert.deepEqual(bounds(mark.d), { minX: 0, maxX: mark.width, minY: 0, maxY: mark.height });
  // The blade ends in one needle tip: the only place the shape reaches its right edge.
  assert.equal(mark.d.match(new RegExp(`\\b${mark.width} `, "g"))?.length, 1);
  assert.ok(mark.d.includes(`${mark.tip.x} ${mark.tip.y}C`), "mark.tip is where the blade's hook ends");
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
  // No nick: at 16 pixels it would be a smudge. The blade is curves alone.
  assert.doesNotMatch(markSmall.d.split("Z")[2], /L/);
});

test("the blade's heel leaves the left stem 24 units deep, where an H's crossbar sits, the open bottom clear", () => {
  const [heel] = runsAt(blade(), 18.001);
  assert.ok(Math.abs(heel[1] - heel[0] - 24) < 0.1, `the heel is ${(heel[1] - heel[0]).toFixed(1)} units deep`);
  // Its middle is about the mark's, as an H's crossbar's would be; its underside leaves the lower counter open.
  const middle = (heel[0] + heel[1]) / 2 / mark.height;
  assert.ok(middle > 0.4 && middle < 0.55, `the heel's middle at ${middle.toFixed(2)} of the height`);
  assert.ok(heel[1] / mark.height < 0.65, "the heel reaches into the open bottom");
});

test("the blade is a crescent: it thins from the heel, crests past the right stem and hooks down to its tip", () => {
  const outline = blade();
  const depth = (x: number) => runsAt(outline, x).reduce((sum, [top, bottom]) => sum + bottom - top, 0);
  // Between the stems and past the right one, never as deep as at the heel, and thinning to the needle.
  for (const x of [45, 75, 90, 100, 106]) assert.ok(depth(x) < 24, `${depth(x).toFixed(1)} units deep at x ${x}`);
  assert.ok(depth(100) > depth(106) && depth(106) > depth(107.9), "the hook thins to its tip");
  // The back's crest is past the right stem; the tip hangs well below it.
  const crest = outline.reduce((top, p) => (p[1] < top[1] ? p : top));
  assert.ok(crest[0] > 70, `the crest at x ${crest[0].toFixed(1)}`);
  assert.ok(mark.tip.y - crest[1] > 15, `the tip hooks ${(mark.tip.y - crest[1]).toFixed(1)} units below the crest`);
});

test("the blade's edge has one triangular nick, between the stems", () => {
  const edge = mark.d.split("Z")[2];
  const corners = [...edge.matchAll(/L([\d.]+) ([\d.]+)/g)].map(([, x, y]) => [Number(x), Number(y)]);
  assert.equal(corners.length, 2, "a nick is two straight cuts: into the edge, and back out");
  for (const [x] of corners) assert.ok(x > 18 && x < 52, `a nick at x ${x}, outside the stems' gap`);
  // Its apex bites up into the blade, above where the cuts leave the edge.
  const [apex, out] = corners;
  assert.ok(apex[1] < out[1]);
});

test("the hinted favicon keeps its mark on whole-pixel stems, a pixel inside the tile's rounded edge", () => {
  const b = bounds(iconSmall.d);
  assert.ok(b.minX >= 2 && b.minY >= 2 && b.maxY <= iconSmall.size - 2, "the mark leaves a margin of two");
  const stems = [...iconSmall.d.matchAll(/M([\d.]+) 14V[\d.]+L([\d.]+) /g)].map((m) => [Number(m[1]), Number(m[2])]);
  assert.equal(stems.length, 2);
  for (const [left, right] of stems) {
    assert.ok(Number.isInteger(left) && Number.isInteger(right), `a stem at ${left}`);
    assert.equal(right - left, 3, "a stem three pixels wide");
  }
  assert.doesNotMatch(iconSmall.d.split("Z")[2], /L/, "no nick at 16 pixels");
  // Every point of the blade, its hook and its tip, at least a pixel inside the tile, its rounded corner included.
  const { size, radius } = iconSmall;
  for (const [x, y] of outlines(iconSmall.d)[2]) {
    assert.ok(x <= size - 1 && y >= 1, `the blade at ${x.toFixed(1)}, ${y.toFixed(1)} nears the tile's edge`);
    if (x > size - radius && y < radius) {
      const inside = radius - Math.hypot(x - (size - radius), y - radius);
      assert.ok(inside >= 1, `the blade at ${x.toFixed(1)}, ${y.toFixed(1)} nears the tile's corner`);
    }
  }
  assert.ok(iconSmall.radius / iconSmall.size > 0.2 && iconSmall.radius / iconSmall.size < 0.25);
});

test("the lockup's mark stands a little over the cap height, its gap a little over a quarter of its height", () => {
  assert.ok(lockup.markHeight > 1 && lockup.markHeight < 1.25);
  const gap = (lockup.gap * mark.width) / mark.height;
  assert.ok(gap >= 0.25 && gap <= 0.32, `a gap of ${gap.toFixed(3)} of the mark's height`);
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

test("the lead lockup's mark is the mark as drawn, a lead letter over the cap height", () => {
  assert.ok(leadLockup.markHeight >= 1.2 && leadLockup.markHeight <= 1.4, `${leadLockup.markHeight} cap heights`);
  // The face's own space between an H and an A, so the word keeps its rhythm.
  assert.ok(leadLockup.space > 0.1 && leadLockup.space < 0.14);
  const { aEdge, aOrigin, hMargin, tip } = leadLayout();
  assert.ok(Math.abs(aOrigin + aEdge - tip.x - leadLockup.space) < 1e-9);
  assert.ok(Math.abs(hMargin + wordmarkFace.hAdvance - aOrigin) < 1e-9);
});

// The A is set clear of the hook: its left side, at the tip's height, the face's H-to-A space past the tip. Its
// outline, in cap heights from its advance: its left edge from its foot (the side bearing) leaning in by the shoulder
// at the cap height, then its flat top. Below the tip there's no blade; above it the blade runs up and back while the
// A's edge leans the other way, so the tip is the nearest the two come, and the hook never reaches over the A.
test("the lead lockup's A stands clear of the hook, the face's H-A space past its tip", () => {
  const scale = leadLockup.markHeight / mark.height;
  const { aOrigin } = leadLayout();
  const aEdge = (h: number) => aOrigin + wordmarkFace.aBearing + wordmarkFace.aShoulder * Math.min(h, 1);
  let nearest = Infinity;
  for (const [x, y] of blade()) {
    const [bx, bh] = [x * scale, (mark.height - y) * scale];
    if (bh <= 1) assert.ok(bx < aEdge(bh), `the blade at ${bh.toFixed(3)} cap heights reaches over the A`);
    for (let i = 0; i <= 200; i++) {
      const h = i / 200;
      nearest = Math.min(nearest, Math.hypot(bx - aEdge(h), bh - h));
      nearest = Math.min(nearest, Math.hypot(bx - (aEdge(1) + h * 0.3), bh - 1));
    }
  }
  assert.ok(nearest > 0.97 * leadLockup.space, `the hook clears the A by ${nearest.toFixed(3)} cap heights`);
  assert.ok(nearest <= leadLockup.space + 1e-6, `the A stands ${nearest.toFixed(3)} cap heights off, too far`);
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
  // In the face's outline units, a 1600-unit cap height, as the files' words are.
  const cap = 1600;
  const lockupScale = (lockup.markHeight * cap) / mark.height;
  const lockupShift = mark.width * lockupScale * (1 + lockup.gap);
  for (const color of ["void", "bone", "acid"] as const) {
    const markFile = read(`brand/harbinger-mark-${color}.svg`);
    assert.ok(markFile.includes(`viewBox="0 0 ${mark.width} ${mark.height}"`), `harbinger-mark-${color}'s box`);
    assert.ok(markFile.includes(`d="${mark.d}"`), `harbinger-mark-${color}'s shape`);
    assert.ok(markFile.includes(palette[color]), `harbinger-mark-${color}'s color`);
    const lockupFile = read(`brand/harbinger-lockup-${color}.svg`);
    assert.ok(
      lockupFile.includes(`scale(${+lockupScale.toFixed(3)})" d="${mark.d}"`),
      `harbinger-lockup-${color}'s mark`,
    );
    assert.ok(
      lockupFile.includes(`translate(${+lockupShift.toFixed(3)} 0)" d="M102 0V`),
      `harbinger-lockup-${color}'s gap`,
    );
    assert.ok(lockupFile.includes(palette[color]), `harbinger-lockup-${color}'s color`);
  }
  assert.ok(read("brand/harbinger-app-icon.svg").includes(`d="${mark.d}"`), "the app icon's mark");
  // The lead lockup's: the mark 1.3 cap heights tall, and the word, its H dropped, moved so the A's foot (at 1103 in
  // the lockup's word) stands where leadLayout puts it.
  const scale = (leadLockup.markHeight * cap) / mark.height;
  const shift = (leadLayout().aOrigin + wordmarkFace.aBearing) * cap - 1103;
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

// The drawings the mark replaced, so none creeps back in a file copied from an old branch: the blade's curves, the
// hinted drawings' and the old box. Split here, so this file isn't a match itself.
const retired = [
  ["C41.4 20.6", "69.3 9.5 90 2"],
  ["C7.4 5.4", "11.6 3.7 15.2 2.6"],
  ["C7.6 6", "11.3 4.4 14.6 3.3"],
  ['viewBox="0 0', '90 82"'],
].map((parts) => parts.join(" "));

test("no file in the repository draws a retired mark", () => {
  const args = ["grep", "-l", "-F", ...retired.flatMap((s) => ["-e", s]), "--", "."];
  let found = "";
  try {
    found = execFileSync("git", args, { cwd: fileURLToPath(repo), encoding: "utf8" });
  } catch (error) {
    // git grep exits 1 when nothing matches.
    if ((error as { status?: number }).status !== 1) throw error;
  }
  assert.equal(found.trim(), "", `a retired drawing of the mark in:\n${found}`);
});
