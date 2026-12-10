import assert from "node:assert/strict";
import { test } from "node:test";

import { areaSlugs, areas, apps, appsIn, statusLabels } from "./apps.ts";

test("every app has an area, a one-line summary and a status with a label", () => {
  const areaSlugs = new Set<string>(areas.map((a) => a.slug));
  assert.ok(apps.length > 0);
  for (const m of apps) {
    assert.ok(areaSlugs.has(m.area), `${m.slug}'s area ${m.area} is one of the areas`);
    assert.ok(m.name.trim(), `${m.slug} has a name`);
    assert.ok(m.summary.trim(), `${m.slug} has a summary`);
    assert.ok(!m.summary.includes("\n") && m.summary.length <= 80, `${m.slug}'s summary is one line`);
    assert.ok(Object.hasOwn(statusLabels, m.status), `${m.slug}'s status has a label`);
  }
});

test("every area has a summary and at least one app", () => {
  for (const a of areas) {
    assert.ok(a.summary.trim(), `${a.slug} has a summary`);
    assert.ok(appsIn(a.slug).length > 0, `${a.slug} has apps`);
  }
});

test("slugs are unique, among areas and among apps, and fit an anchor", () => {
  for (const slugs of [areas.map((a) => a.slug), apps.map((m) => m.slug)]) {
    assert.equal(new Set(slugs).size, slugs.length);
    for (const slug of slugs) {
      assert.match(slug, /^[a-z][a-z0-9-]*$/);
    }
  }
});

test("the areas are the ones the site has an icon for, in the catalog's order", () => {
  assert.deepEqual(
    areas.map((a) => a.slug),
    [...areaSlugs],
  );
});
