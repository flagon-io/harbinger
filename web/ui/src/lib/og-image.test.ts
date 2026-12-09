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
const { leadLayout, leadLockup } = await import("./brand.ts");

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

test("the lead lockup's mark stands on the name's baseline, as Wordmark sets it", async () => {
  const { mark, name } = await lockupPixels();
  assert.ok(mark.length > 0 && name.length > 0, "the lockup was found");
  const low = (points: [number, number][]) => Math.max(...points.map(([, y]) => y));
  assert.ok(
    Math.abs(low(mark) - low(name)) <= 1,
    `the mark's foot (${low(mark)}) and the name's baseline (${low(name)}) meet`,
  );
});

test("the lead lockup's A stands clear of the hook, the face's H-A space past its tip", async () => {
  const { mark, name, image } = await lockupPixels();
  const nameLeft = Math.min(...name.map(([x]) => x));
  assert.ok(
    mark.every(([x]) => x < nameLeft),
    "the hook reaches over the name's first letter",
  );
  // At the tip's height, the A's left side is the face's space between an H and an A past it: measured on the tip's
  // row, from the needle's last partly covered pixel to the A's first, each edge placed by how much it covers.
  let tip = { x: 0, y: 0 };
  for (let y = 0; y < 140; y++) {
    for (let x = 60; x < nameLeft; x++) {
      const edge = x + acidCover(image.at(x, y));
      if (acidCover(image.at(x, y)) > 0.1 && edge > tip.x) tip = { x: edge, y };
    }
  }
  let aLeft = Infinity;
  for (let x = Math.floor(tip.x); x < nameLeft + 40 && aLeft === Infinity; x++) {
    const cover = boneCover(image.at(x, tip.y));
    if (cover > 0.1) aLeft = x + 1 - cover;
  }
  const gap = aLeft - tip.x;
  assert.ok(Math.abs(gap - leadLockup.space * cap) <= 1.5, `the A ${gap.toFixed(1)} pixels past the tip`);
  assert.ok(Math.abs(leadLayout().aOrigin + leadLayout().aEdge - leadLayout().tip.x - leadLockup.space) < 1e-9);
});
