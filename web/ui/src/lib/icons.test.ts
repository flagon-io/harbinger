// The icons keep their promises: the favicon changes places in a dark theme so its tile keeps an edge on any tab bar,
// the fixed ones are each scheme alone, and the app icon's shapes are opaque where a platform needs them to be.
import assert from "node:assert/strict";
import { test } from "node:test";

import { iconSmall, markColors, mark } from "./brand.ts";
import { appIcon, favicon, svgDataUrl } from "./icons.ts";

test("the favicon is acid on void, and void on acid in a dark theme", () => {
  const svg = favicon();
  const [light, dark] = svg.split("@media (prefers-color-scheme:dark)");
  assert.ok(dark, "the favicon doesn't follow the theme");
  assert.ok(light.includes(`rect{fill:${markColors.tile}}path{fill:${markColors.mark}}`));
  assert.ok(dark.includes(`rect{fill:${markColors.mark}}path{fill:${markColors.tile}}`));
  assert.ok(svg.includes(`d="${iconSmall.d}"`) && svg.includes(`rx="${iconSmall.radius}"`));
});

test("a favicon for one scheme has no style to follow the system's", () => {
  for (const scheme of ["light", "dark"] as const) {
    const svg = favicon(scheme);
    assert.ok(!svg.includes("<style>"), `${scheme} has a style`);
    const [ground, figure] =
      scheme === "light" ? [markColors.tile, markColors.mark] : [markColors.mark, markColors.tile];
    assert.ok(svg.includes(`rx="${iconSmall.radius}" fill="${ground}"`) && svg.includes(`<path fill="${figure}"`));
  }
});

test("the app icon rounds its corners only when rounded, and is the mark on its tile", () => {
  assert.match(appIcon(512), /<rect width="512" height="512" rx="115.2" fill=/);
  assert.doesNotMatch(appIcon(180, "square"), / rx=/);
  assert.doesNotMatch(appIcon(512, "maskable"), / rx=/);
  for (const shape of ["rounded", "square", "maskable"] as const) {
    assert.ok(appIcon(64, shape).includes(`d="${mark.d}"`));
  }
  assert.ok(
    appIcon(1024, "rounded", "Harbinger").includes('role="img" aria-label="Harbinger"><title>Harbinger</title>'),
  );
});

test("a data URL carries the document as it is", () => {
  const url = svgDataUrl(favicon());
  assert.ok(url.startsWith("data:image/svg+xml;base64,"));
  assert.equal(atob(url.slice(url.indexOf(",") + 1)), favicon());
});
