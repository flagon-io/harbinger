import assert from "node:assert/strict";
import { test } from "node:test";

import { environments, siteUrls } from "@harbinger/config";

import { footer } from "./footer.ts";

test("the footer leads to this environment's www, and its fine print to the pages there", () => {
  for (const environment of environments) {
    const { www } = siteUrls(environment);
    const { home, links } = footer(environment);
    assert.equal(home, www);
    assert.deepEqual(links, [
      { label: "Terms", href: `${www}/terms` },
      { label: "Privacy", href: `${www}/privacy` },
      { label: "Security", href: `${www}/security` },
    ]);
  }
  // Never another environment's: staging's docs send no one to production.
  assert.equal(footer("staging").home, "https://useharbinger.dev");
  assert.equal(footer("production").home, "https://useharbinger.com");
});
