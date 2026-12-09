// SocialIcon, rendered on the server: a company's logo drawn inline in the text's color, hidden from a screen reader,
// at the size asked for; and brandColor, which keeps a near-black logo's hover visible on a dark page.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { siDiscord as simpleIconsDiscord } from "simple-icons";

import "../testing/tsx.ts";

import {
  type SocialLogo,
  brandColor,
  hasSocialIcon,
  linkedinLogo,
  siDiscord,
  socialIcons,
  viewBoxOf,
} from "../lib/social-icons.ts";

const { SocialIcon } = await import("./social-icon.tsx");

test("a social icon is the logo's path, in the text's color, hidden from a screen reader", () => {
  const html = renderToStaticMarkup(createElement(SocialIcon, { logo: socialIcons.discord }));
  assert.equal(
    html,
    `<svg viewBox="0 0 24 24" width="1.25rem" height="1.25rem" fill="currentColor" aria-hidden="true" focusable="false"><path d="${simpleIconsDiscord.path}"></path></svg>`,
  );
  // simple-icons' own SVG names itself in a <title>; ours says nothing, so the link's name is read once.
  assert.doesNotMatch(html, /<title>|role="img"|aria-label=/);
});

test("a social icon takes its size and class", () => {
  const html = renderToStaticMarkup(createElement(SocialIcon, { logo: siDiscord, size: 24, className: "shrink-0" }));
  assert.match(html, /width="24" height="24"[^>]*class="shrink-0"/);
});

// A network simple-icons doesn't cover gets the company's own file, drawn in its own viewBox.
test("a logo of our own is drawn in its own viewBox", () => {
  const own: SocialLogo = { title: "Own", hex: "0A66C2", path: "M0 0h48v48H0z", viewBox: "0 0 48 48" };
  const html = renderToStaticMarkup(createElement(SocialIcon, { logo: own }));
  assert.match(html, /^<svg viewBox="0 0 48 48" [^>]*><path d="M0 0h48v48H0z"><\/path><\/svg>$/);
  assert.equal(viewBoxOf(siDiscord), "0 0 24 24");
});

test("every network's logo is one path with a color, and each is exported on its own too", () => {
  for (const [network, icon] of Object.entries(socialIcons) as [string, SocialLogo][]) {
    assert.match(icon.path, /^M/, network);
    assert.match(icon.hex, /^[0-9A-F]{6}$/, network);
    assert.match(viewBoxOf(icon), /^-?[\d.]+ -?[\d.]+ [\d.]+ [\d.]+$/, network);
    assert.ok(hasSocialIcon(network), network);
  }
  assert.equal(siDiscord, socialIcons.discord);
  assert.ok(!hasSocialIcon("toString"), "only the networks themselves, not the object's own properties");
  assert.ok(!hasSocialIcon("myspace"));
});

// simple-icons has no LinkedIn: ours is drawn from LinkedIn's own kit, and LinkedIn allows only its own colors.
test("LinkedIn's logo is the [in] bug, in LinkedIn's blue, and never muted", () => {
  assert.equal(socialIcons.linkedin, linkedinLogo);
  assert.equal(linkedinLogo.title, "LinkedIn");
  assert.equal(brandColor(linkedinLogo), "#2867B2");
  assert.equal(linkedinLogo.ownColorsOnly, true);
  assert.equal(viewBoxOf(linkedinLogo), "0 0 24 24");
  // The rounded square fills the box; the i's dot, its stem and the n are cut out of it.
  assert.match(linkedinLogo.path, /^M1\.748 0H22\.252A1\.748 1\.748 0 0 1 24 1\.748V22\.252/);
  assert.equal(linkedinLogo.path.match(/M/g)?.length, 4, "the square, the dot, the i's stem and the n");
  // An svg fills by the nonzero rule, so each cut-out must wind against the square: the dot's arcs sweep the other
  // way, and the stem and the n run the other way round (a negative area by their corners, where the square's is
  // positive).
  const [square, dotPath, stem, n] = linkedinLogo.path.split(/(?=M)/);
  const area = (sub: string) => {
    const corners: [number, number][] = [];
    let x = 0,
      y = 0;
    for (const [, cmd, args] of sub.matchAll(/([MHVACZ])([^MHVACZ]*)/g)) {
      const a = args.trim()
        ? args
            .trim()
            .split(/[\s,]+/)
            .map(Number)
        : [];
      if (cmd === "H") x = a[0]!;
      else if (cmd === "V") y = a[0]!;
      else if (a.length >= 2) [x, y] = a.slice(-2) as [number, number];
      if (cmd !== "Z") corners.push([x, y]);
    }
    return corners.reduce((s, [x1, y1], i) => {
      const [x2, y2] = corners[(i + 1) % corners.length]!;
      return s + x1 * y2 - x2 * y1;
    }, 0);
  };
  assert.ok(area(square!) > 0);
  assert.ok(area(stem!) < 0, "the i's stem winds against the square");
  assert.ok(area(n!) < 0, "the n winds against the square");
  assert.match(dotPath!, /^M[\d. ]+A[\d. ]+ 0 1 0 [\d. ]+A[\d. ]+ 0 1 0 /, "the dot sweeps against the square");
  assert.match(square!, /(A[\d. ]+ 0 0 1 [\d. ]+[HV][\d.]+){3}/, "the square's corners sweep clockwise");
  for (const network of Object.keys(socialIcons) as (keyof typeof socialIcons)[]) {
    if (network !== "linkedin") assert.ok(!("ownColorsOnly" in socialIcons[network]), network);
  }
});

test("a logo's hover is its own color, unless it's too dark to see on a dark page", () => {
  assert.equal(brandColor(socialIcons.discord), "#5865F2");
  assert.equal(brandColor(socialIcons.twitch), "#9146FF");
  for (const dark of ["github", "x", "tiktok", "threads"] as const) {
    assert.equal(brandColor(socialIcons[dark]), undefined, dark);
  }
});
