// The calls to action: shadcn's button at the brand's louder intensity, a finger's height and bold, each variant in
// the brand's tokens, never a color or a corner of its own.
import assert from "node:assert/strict";
import { test } from "node:test";

import "../testing/tsx.ts";

const { cta } = await import("./cta.tsx");

test("every call to action is a button at the brand's louder intensity, a finger's height and bold", () => {
  for (const variant of ["primary", "secondary", "band", "band-secondary"] as const) {
    const classes = cta(variant).split(" ");
    for (const c of ["group/button", "cta", "h-11", "font-bold", "border-2"]) {
      assert.ok(classes.includes(c), `${variant}: ${c}`);
    }
    assert.ok(!classes.some((c) => /^rounded-(?!md$)/.test(c)), `${variant}: its shape is the brand's`);
    assert.ok(!classes.some((c) => /^(uppercase|tracking-)/.test(c)), `${variant}: its label is the brand's`);
  }
});

test("the primary is the signal, the secondary outlined in the text's color, and on the band, the band's", () => {
  assert.ok(cta("primary").split(" ").includes("bg-primary"));
  assert.ok(cta("secondary").split(" ").includes("border-foreground"));
  assert.ok(cta("band").split(" ").includes("bg-band-foreground"));
  assert.ok(cta("band-secondary").split(" ").includes("border-band-foreground"));
  assert.ok(cta("primary", "w-full").split(" ").includes("w-full"));
});

test("a header's call to action stands at its links' height from lg up, and a finger's below it", () => {
  const classes = cta("primary", undefined, "header").split(" ");
  for (const c of ["h-11", "border-2", "lg:h-9", "lg:border", "lg:px-4", "cta", "bg-primary"]) {
    assert.ok(classes.includes(c), c);
  }
  assert.ok(
    !cta("primary")
      .split(" ")
      .some((c) => c.startsWith("lg:")),
    "a page's stays at its size",
  );
});
