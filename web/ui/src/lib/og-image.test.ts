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
  return { mark, name };
}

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

test("the lead lockup's blade reaches over the A and clears it", async () => {
  const { mark, name } = await lockupPixels();
  const left = Math.min(...mark.map(([x]) => x));
  const stemRight = left + leadLayout().stemRight * cap;
  const blade = mark.filter(([x]) => x > stemRight + 1);
  const nameLeft = Math.min(...name.map(([x]) => x));
  assert.ok(
    blade.some(([x]) => x > nameLeft),
    "the blade reaches over the name's first letter",
  );
  let nearest = Infinity;
  for (const [bx, by] of blade) for (const [nx, ny] of name) nearest = Math.min(nearest, Math.hypot(bx - nx, by - ny));
  assert.ok(nearest > 0.1 * cap, `the blade clears the A by ${nearest.toFixed(1)} pixels`);
  // The A's foot is as far from the right stem as the face sets an A after an H.
  const gap = nameLeft - stemRight;
  assert.ok(Math.abs(gap / cap - leadLockup.space) < 0.05, `the A's foot ${(gap / cap).toFixed(3)} cap heights on`);
});
