import assert from "node:assert/strict";
import { test } from "node:test";

import { isReferencePage } from "./pages.ts";

test("the reference's overview and each group's page are its pages", () => {
  assert.equal(isReferencePage("/api/reference"), true);
  assert.equal(isReferencePage("/api/reference/"), true);
  assert.equal(isReferencePage("/api/reference/workspaces"), true);
});

test("the API section's other pages, and a page's markdown, aren't", () => {
  assert.equal(isReferencePage("/api"), false);
  assert.equal(isReferencePage("/api/authentication"), false);
  assert.equal(isReferencePage("/api/reference.md"), false);
  assert.equal(isReferencePage("/api/reference/workspaces/extra"), false);
  assert.equal(isReferencePage("/api/references"), false);
});
