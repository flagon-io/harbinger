import assert from "node:assert/strict";
import { test } from "node:test";

import { defaultImage, docsPage, siteMetadata } from "./metadata.ts";

test("the site's defaults resolve against this environment's address and template every title", () => {
  const m = siteMetadata("https://docs.useharbinger.dev");
  assert.equal(String(m.metadataBase), "https://docs.useharbinger.dev/");
  assert.deepEqual(m.title, { default: "Harbinger Docs", template: "%s · Harbinger Docs" });
  assert.equal(m.openGraph?.siteName, "Harbinger Docs");
  assert.deepEqual(m.openGraph?.images, [defaultImage]);
  assert.deepEqual(m.twitter, { card: "summary_large_image" });
});

test("a page is its own canonical, and keeps the site's Open Graph defaults", () => {
  const m = docsPage({ title: "Get started", description: "Where to begin.", path: "/get-started" });
  assert.deepEqual(m.alternates, { canonical: "/get-started" });
  assert.deepEqual(m.openGraph, {
    siteName: "Harbinger Docs",
    type: "website",
    locale: "en_US",
    title: "Get started",
    description: "Where to begin.",
    url: "/get-started",
    images: [defaultImage],
  });
});

test("a page with markdown of its own names it as an alternate, for an agent reading its head", () => {
  const m = docsPage({ title: "Get started", path: "/get-started", markdown: "/get-started.md" });
  assert.deepEqual(m.alternates, { canonical: "/get-started", types: { "text/markdown": "/get-started.md" } });
});

test("a page with a card of its own names no image, so its own file is the one shown", () => {
  const m = docsPage({ title: "Architecture", path: "/engineering/architecture", ownImage: true });
  assert.equal("images" in m.openGraph, false);
});

test("the site's card is 1200 by 630, at the site's root, relative so metadataBase makes it absolute", () => {
  assert.equal(defaultImage.url, "/opengraph-image");
  assert.deepEqual([defaultImage.width, defaultImage.height], [1200, 630]);
});

test("the home page falls back to the site's own title and description", () => {
  const m = docsPage({ path: "/" });
  assert.equal("title" in m, false);
  assert.equal(m.openGraph.title, "Harbinger Docs");
});
