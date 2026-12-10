import assert from "node:assert/strict";
import test from "node:test";

import robots from "./robots.ts";

test("robots.txt lets crawlers in to read the noindex, and offers no sitemap", () => {
  assert.deepEqual(robots(), { rules: [{ userAgent: "*", allow: "/" }] });
});
