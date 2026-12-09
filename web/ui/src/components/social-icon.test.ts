// SocialIcon, rendered on the server: a network's logo drawn inline in the text's color, hidden from a screen reader,
// at the size asked for; and brandColor, which keeps a near-black logo's hover visible on a dark page.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { siDiscord } from "simple-icons";

import "../testing/tsx.ts";

import { brandColor, hasSocialIcon, socialIcons } from "../lib/social-icons.ts";

const { SocialIcon } = await import("./social-icon.tsx");

test("a social icon is the network's path, in the text's color, hidden from a screen reader", () => {
  const html = renderToStaticMarkup(createElement(SocialIcon, { network: "discord" }));
  assert.equal(
    html,
    `<svg viewBox="0 0 24 24" width="1.25rem" height="1.25rem" fill="currentColor" aria-hidden="true" focusable="false"><path d="${siDiscord.path}"></path></svg>`,
  );
  // simple-icons' own SVG names itself in a <title>; ours says nothing, so the link's name is read once.
  assert.doesNotMatch(html, /<title>|role="img"|aria-label=/);
});

test("a social icon takes its size and class", () => {
  const html = renderToStaticMarkup(createElement(SocialIcon, { network: "discord", size: 24, className: "shrink-0" }));
  assert.match(html, /width="24" height="24"[^>]*class="shrink-0"/);
});

test("every network's logo is a 24-unit drawing with a color", () => {
  for (const [network, icon] of Object.entries(socialIcons)) {
    assert.match(icon.path, /^M/, network);
    assert.match(icon.hex, /^[0-9A-F]{6}$/, network);
    assert.ok(hasSocialIcon(network), network);
  }
  assert.ok(!hasSocialIcon("toString"), "only the networks themselves, not the object's own properties");
  assert.ok(!hasSocialIcon("myspace"));
});

test("a logo's hover is its own color, unless it's too dark to see on a dark page", () => {
  assert.equal(brandColor("discord"), "#5865F2");
  assert.equal(brandColor("github"), undefined);
  assert.equal(brandColor("x"), undefined);
});
