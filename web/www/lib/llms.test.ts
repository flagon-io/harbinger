import assert from "node:assert/strict";
import { test } from "node:test";

import { parseLlmsTxt } from "@harbinger/config/llms";

import { wwwLlmsTxt } from "./llms.ts";
import { pages } from "./pages.ts";
import { plans } from "./pricing.ts";

const staging = { www: "https://useharbinger.dev", docs: "https://docs.useharbinger.dev" };

test("www's llms.txt says what Harbinger is, in the format llmstxt.org lays out", () => {
  const parsed = parseLlmsTxt(wwwLlmsTxt(staging));
  assert.equal(parsed.title, "Harbinger");
  assert.match(parsed.summary ?? "", /^Harbinger is the platform a business runs on/);
  assert.match(parsed.details, /MIT License/);
  assert.deepEqual(
    parsed.sections.map((s) => s.title),
    ["Product", "Docs", "Company", "Optional"],
  );
});

test("it prices both plans from the catalog, as the pricing page does", () => {
  const { details } = parseLlmsTxt(wwwLlmsTxt(staging));
  for (const plan of plans) {
    assert.ok(details.includes(`- ${plan.name}: ${plan.price} ${plan.priceNote}`), plan.name);
  }
  assert.match(details, /never price per seat/);
});

test("it leads to the product, the pricing and the docs' own files for agents", () => {
  const links = parseLlmsTxt(wwwLlmsTxt(staging)).sections.flatMap((s) => s.links.map((l) => l.url));
  for (const url of [
    `${staging.www}${pages.platform.path}`,
    `${staging.www}${pages.pricing.path}`,
    `${staging.docs}/llms.txt`,
    `${staging.docs}/llms-full.txt`,
    `${staging.docs}/api/reference`,
  ]) {
    assert.ok(links.includes(url), url);
  }
});

test("every link is absolute, and every one of the site's is this environment's", () => {
  for (const here of [staging, { www: "https://useharbinger.com", docs: "https://docs.useharbinger.com" }]) {
    for (const section of parseLlmsTxt(wwwLlmsTxt(here)).sections) {
      for (const { url } of section.links) {
        assert.ok(URL.canParse(url), url);
        const host = new URL(url).hostname;
        if (host.includes("useharbinger.")) {
          assert.ok(url.startsWith(`${here.www}/`) || url.startsWith(`${here.docs}/`), `${url} is this environment's`);
        }
      }
    }
  }
});
