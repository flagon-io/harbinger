import assert from "node:assert/strict";
import { test } from "node:test";

import { appNamed, bundleNamed, catalog } from "./catalog.ts";

test("the catalog's copy has what its type says", () => {
  for (const a of catalog.apps) {
    assert.equal(typeof a.slug, "string");
    assert.ok(["planned", "in-development", "available"].includes(a.status), a.slug);
    assert.ok(["core", "foundation", "app"].includes(a.tier), a.slug);
    assert.ok(
      catalog.areas.some((area) => area.slug === a.area),
      a.slug,
    );
  }
  for (const b of catalog.bundles) {
    assert.ok(b.apps.length > 0 && b.apps.every((slug) => appNamed(slug)), b.slug);
    for (const [activity, reason] of Object.entries(b.activities)) {
      assert.ok(
        catalog.questions.activities.some((c) => c.slug === activity),
        `${b.slug}: ${activity}`,
      );
      assert.equal(typeof reason, "string");
    }
  }
  for (const k of catalog.questions.keeps) {
    assert.ok(
      k.apps.every((slug) => appNamed(slug)),
      k.slug,
    );
  }
  for (const list of [catalog.questions.activities, catalog.questions.sizes, catalog.questions.today]) {
    assert.ok(list.length > 0 && list.every((c) => c.slug && c.label));
  }
});

test("bundles and apps are found by slug, and nothing else is", () => {
  assert.equal(bundleNamed("field-service")?.name, "Field service");
  assert.equal(appNamed("connectors")?.name, "Connectors");
  assert.equal(bundleNamed("mining"), undefined);
  assert.equal(appNamed("teleporter"), undefined);
});
