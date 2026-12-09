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

test("the lockup's mark stands on the name's baseline, as Wordmark sets it", async () => {
  const card = await ogImage({ title: "Pricing", description: "What it costs.", site: "useharbinger.com" });
  const image = decodePng(new Uint8Array(await card.arrayBuffer()));
  // The lockup's row: the mark in Acid at the left, then the name in bone. Each one's lowest inked row.
  const bottom = (x0: number, x1: number, ink: (p: [number, number, number]) => boolean) => {
    let low = -1;
    for (let y = 0; y < 140; y++) for (let x = x0; x < x1; x++) if (ink(image.at(x, y))) low = y;
    return low;
  };
  const mark = bottom(60, 122, ([r, g, b]) => r > 150 && g > 200 && b < 120);
  const name = bottom(124, 400, ([r, g, b]) => r > 200 && g > 200 && b > 170);
  assert.ok(mark > 0 && name > 0, "the lockup was found");
  assert.ok(Math.abs(mark - name) <= 1, `the mark's foot (${mark}) and the name's baseline (${name}) meet`);
});
