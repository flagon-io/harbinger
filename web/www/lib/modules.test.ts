import assert from "node:assert/strict";
import { test } from "node:test";

import { areas, modules, modulesIn, statusLabels } from "./modules.ts";

test("every module has an area, a one-line summary and a status with a label", () => {
  const areaSlugs = new Set<string>(areas.map((a) => a.slug));
  assert.ok(modules.length > 0);
  for (const m of modules) {
    assert.ok(areaSlugs.has(m.area), `${m.slug}'s area ${m.area} is one of the areas`);
    assert.ok(m.name.trim(), `${m.slug} has a name`);
    assert.ok(m.summary.trim(), `${m.slug} has a summary`);
    assert.ok(!m.summary.includes("\n") && m.summary.length <= 80, `${m.slug}'s summary is one line`);
    assert.ok(Object.hasOwn(statusLabels, m.status), `${m.slug}'s status has a label`);
  }
});

test("every area has a summary and at least one module", () => {
  for (const a of areas) {
    assert.ok(a.summary.trim(), `${a.slug} has a summary`);
    assert.ok(modulesIn(a.slug).length > 0, `${a.slug} has modules`);
  }
});

test("slugs are unique, among areas and among modules, and fit an anchor", () => {
  for (const slugs of [areas.map((a) => a.slug), modules.map((m) => m.slug)]) {
    assert.equal(new Set(slugs).size, slugs.length);
    for (const slug of slugs) {
      assert.match(slug, /^[a-z][a-z0-9-]*$/);
    }
  }
});
