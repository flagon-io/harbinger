// The card as it's drawn: rendered with next/og, as a page's card is, and measured.
import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { test } from "node:test";

import { decodePng } from "../testing/png.ts";
import "../testing/tsx.ts";

// Next has no exports map, so Node needs og's file named, where a bundler finds it as next/og.
registerHooks({
  resolve: (specifier, context, nextResolve) =>
    nextResolve(specifier === "next/og" ? "next/og.js" : specifier, context),
});

const { ogImage } = await import("./og-image.tsx");
const { lockup, mark: markShape } = await import("./brand.ts");

// The lockup's row, read back from the card: the mark in Acid, the name in bone, each pixel taken only where it's
// fully one or the other, so an edge's blend counts as neither.
async function lockupPixels() {
  const card = await ogImage({ title: "Pricing", description: "What it costs.", site: "useharbinger.com" });
  const image = decodePng(new Uint8Array(await card.arrayBuffer()));
  const mark: [number, number][] = [];
  const name: [number, number][] = [];
  for (let y = 0; y < 140; y++) {
    for (let x = 60; x < 420; x++) {
      const [r, g, b] = image.at(x, y);
      if (r > 150 && g > 200 && b < 120) mark.push([x, y]);
      else if (r > 200 && g > 200 && b > 170) name.push([x, y]);
    }
  }
  return { mark, name, image };
}

// How much of a pixel the mark covers, by its green, and the name, by its blue: on void, each blends from its own
// color down to the ground, so the fraction finds an edge to within a pixel's part. Zero where it's the other's.
const acidCover = ([r, g, b]: number[]) => (g - b > 20 && g > r ? (g - 10) / (255 - 10) : 0);
const boneCover = ([r, g, b]: number[]) => (r > 20 && Math.abs(r - b) < 30 && g <= r + 10 ? (b - 12) / (218 - 12) : 0);

// The card's cap height, in pixels: 0.8 of the wordmark's 46-pixel size.
const cap = 0.8 * 46;

test("the lockup's mark stands on the name's baseline, as Wordmark sets it", async () => {
  const { mark, name } = await lockupPixels();
  assert.ok(mark.length > 0 && name.length > 0, "the lockup was found");
  const low = (points: [number, number][]) => Math.max(...points.map(([, y]) => y));
  assert.ok(
    Math.abs(low(mark) - low(name)) <= 1,
    `the mark's foot (${low(mark)}) and the name's baseline (${low(name)}) meet`,
  );
});

test("the name is written out in full, all nine letters of HARBINGER, the mark never one of them", async () => {
  const { name } = await lockupPixels();
  const columns = new Set(name.map(([x]) => x));
  const [left, right] = [Math.min(...columns), Math.max(...columns)];
  let letters = 0;
  for (let x = left; x <= right; x++) if (columns.has(x) && !columns.has(x - 1)) letters++;
  assert.equal(letters, 9, `the name has ${letters} letters`);
});

test("the mark sits the lockup's gap before the name, at the lockup's height", async () => {
  const { mark, name, image } = await lockupPixels();
  // Its height by how much of each pixel it covers, down its tallest column (a stem, which runs the mark's full
  // height): counting whole pixels alone loses up to one at each end, by where the edges happen to fall.
  const [markLeft, markRight] = [Math.min(...mark.map(([x]) => x)), Math.max(...mark.map(([x]) => x))];
  let height = 0;
  for (let x = markLeft; x <= markRight; x++) {
    let column = 0;
    for (let y = 0; y < 140; y++) column += acidCover(image.at(x, y));
    height = Math.max(height, column);
  }
  assert.ok(Math.abs(height - lockup.markHeight * cap) <= 1, `the mark ${height.toFixed(2)} pixels tall`);
  // From the blade's tip to the H's stem, each edge placed by how much of its pixel it covers: the lockup's gap, plus
  // the H's own side bearing, a little under a tenth of a cap height.
  const nameLeft = Math.min(...name.map(([x]) => x));
  let tip = 0;
  for (let y = 0; y < 140; y++) {
    for (let x = 60; x < nameLeft; x++) {
      if (acidCover(image.at(x, y)) > 0.1) tip = Math.max(tip, x + acidCover(image.at(x, y)));
    }
  }
  let stem = Infinity;
  for (let y = 0; y < 140; y++) {
    for (let x = Math.ceil(tip); x <= nameLeft; x++) {
      const cover = boneCover(image.at(x, y));
      if (cover > 0.1) stem = Math.min(stem, x + 1 - cover);
    }
  }
  const gap = (lockup.gap * lockup.markHeight * cap * markShape.width) / markShape.height;
  const bearing = stem - tip - gap;
  assert.ok(
    bearing >= 0 && bearing <= 0.1 * cap,
    `the H ${(stem - tip).toFixed(1)} pixels past the tip, not ${gap.toFixed(1)}`,
  );
});
