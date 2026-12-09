import assert from "node:assert/strict";
import { test } from "node:test";

import { revealTop } from "./reveal.ts";

// A sidebar 600px tall on screen, from 100 to 700, holding 3000px of links.
const view = (scrollTop: number) => ({ top: 100, bottom: 700, scrollTop, scrollHeight: 3000 });

test("an item already wholly in view doesn't move the sidebar", () => {
  assert.equal(revealTop(view(0), { top: 100, bottom: 136 }), null);
  assert.equal(revealTop(view(800), { top: 664, bottom: 700 }), null);
});

test("an item below the fold comes to the middle", () => {
  // 2000px down the list, scrolled to the top: its top at 2100 on screen.
  const top = revealTop(view(0), { top: 2100, bottom: 2136 });
  assert.equal(top, 2000 - (600 - 36) / 2);
});

test("an item above, scrolled past, comes back to the middle", () => {
  // At 400px down the list, scrolled to 1000: its top 600px above the sidebar's.
  assert.equal(revealTop(view(1000), { top: -500, bottom: -464 }), 400 - 282);
});

test("an item half out of view counts as out of it", () => {
  assert.notEqual(revealTop(view(0), { top: 680, bottom: 716 }), null);
});

test("never past either end of the list", () => {
  assert.equal(revealTop(view(500), { top: 0, bottom: 36 }), 118);
  assert.equal(revealTop(view(500), { top: -480, bottom: -444 }), 0);
  assert.equal(revealTop(view(0), { top: 3060, bottom: 3096 }), 2400);
});
