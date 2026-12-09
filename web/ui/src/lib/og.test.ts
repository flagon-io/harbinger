import assert from "node:assert/strict";
import { existsSync } from "node:fs";
import { test } from "node:test";

import { clip, ogSize, titleSize } from "./og.ts";

test("the card is 1200 by 630", () => {
  assert.deepEqual(ogSize, { width: 1200, height: 630 });
});

test("a title shrinks as it grows, never past the smallest size", () => {
  const sizes = ["About", "Terms of Service", "How services talk to each other", "x".repeat(50), "x".repeat(120)].map(
    titleSize,
  );
  assert.deepEqual(
    sizes,
    [...sizes].sort((a, b) => b - a),
  );
  assert.equal(sizes.at(-1), 72);
});

test("a line is cut at a word, with an ellipsis, and only when it runs past its room", () => {
  assert.equal(clip("  Short,\n enough. ", 40), "Short, enough.");
  const long = "Free every month, then pay for what you use, at cost plus a markup we print.";
  const cut = clip(long, 40);
  assert.ok(cut.length <= 40 && cut.endsWith("…"), cut);
  assert.equal(cut, "Free every month, then pay for what you…");
  assert.equal(clip("x".repeat(60), 20), `${"x".repeat(19)}…`);
});

test("the card's faces are files in the repository, with their licenses", () => {
  for (const file of [
    "big-shoulders-latin-800-normal.woff",
    "schibsted-grotesk-latin-400-normal.woff",
    "schibsted-grotesk-latin-500-normal.woff",
    "OFL-big-shoulders.txt",
    "OFL-schibsted-grotesk.txt",
  ]) {
    assert.ok(existsSync(new URL(`../fonts/${file}`, import.meta.url)), file);
  }
});
