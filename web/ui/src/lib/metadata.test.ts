import assert from "node:assert/strict";
import { test } from "node:test";

import { defaultImage, publicPage, siteMetadata } from "./metadata.ts";

test("the site's defaults resolve against this environment's address and template every title", () => {
  const m = siteMetadata("https://useharbinger.dev");
  assert.equal(String(m.metadataBase), "https://useharbinger.dev/");
  assert.deepEqual(m.title, { default: "Harbinger", template: "%s · Harbinger" });
  assert.equal(m.openGraph?.siteName, "Harbinger");
  assert.deepEqual(m.twitter, { card: "summary_large_image" });
});

test("a public page is its own canonical, and keeps the site's Open Graph defaults", () => {
  const m = publicPage({ title: "Sign in", path: "/login" });
  assert.equal(m.title, "Sign in");
  assert.deepEqual(m.alternates, { canonical: "/login" });
  assert.equal(m.openGraph.url, "/login");
  assert.equal(m.openGraph.title, "Sign in");
  assert.equal(m.openGraph.siteName, "Harbinger");
  assert.equal(m.openGraph.type, "website");
  assert.ok(!m.openGraph.title.includes("·"), "og:title never carries the site's name");
});

test("a page names the site's card, unless it has its own, whose file would lose to an image named here", () => {
  assert.deepEqual(siteMetadata("https://useharbinger.dev").openGraph?.images, [defaultImage]);
  assert.deepEqual(publicPage({ title: "Sign in", path: "/login" }).openGraph.images, [defaultImage]);
  assert.equal("images" in publicPage({ title: "Pricing", path: "/pricing", ownImage: true }).openGraph, false);
  assert.deepEqual([defaultImage.url, defaultImage.width, defaultImage.height], ["/opengraph-image", 1200, 630]);
});

test("the home page falls back to the site's own title and description", () => {
  const m = publicPage({ path: "/" });
  assert.equal("title" in m, false);
  assert.equal(m.openGraph.title, "Harbinger");
  assert.equal(m.openGraph.description, "The platform a business runs on.");
});
