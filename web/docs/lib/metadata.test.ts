import assert from "node:assert/strict";
import { test } from "node:test";

import { docsPage, siteMetadata } from "./metadata.ts";

test("the site's defaults resolve against this environment's address and template every title", () => {
  const m = siteMetadata("https://docs.useharbinger.dev");
  assert.equal(String(m.metadataBase), "https://docs.useharbinger.dev/");
  assert.deepEqual(m.title, { default: "Harbinger Docs", template: "%s · Harbinger Docs" });
  assert.equal(m.openGraph?.siteName, "Harbinger Docs");
  assert.deepEqual(m.twitter, { card: "summary" });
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
  });
});

test("the home page falls back to the site's own title and description", () => {
  const m = docsPage({ path: "/" });
  assert.equal("title" in m, false);
  assert.equal(m.openGraph.title, "Harbinger Docs");
});
