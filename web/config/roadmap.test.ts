import assert from "node:assert/strict";
import { test } from "node:test";

import { catalog } from "./catalog.ts";
import { connectorNamed, connectors } from "./connectors.ts";
import data from "./roadmap.json" with { type: "json" };
import { appDescription, meanwhileFor, meanwhileLead, stageLabel, stageOf, stages } from "./roadmap.ts";

const named: Record<string, { meanwhile: string[] }> = data.apps;

test("every app has its paragraph, and every connector it names for meanwhile is in the registry", () => {
  assert.deepEqual(Object.keys(named).sort(), catalog.apps.map((a) => a.slug).sort());
  for (const a of catalog.apps) {
    assert.ok(appDescription(a.slug)?.endsWith("."), `${a.slug} has its paragraph`);
    for (const slug of named[a.slug].meanwhile) {
      assert.ok(connectorNamed(slug), `${a.slug} names ${slug}, which the registry has`);
    }
    assert.equal(meanwhileFor(a.slug).length, named[a.slug].meanwhile.length, a.slug);
    if (a.status === "available") {
      assert.deepEqual(named[a.slug].meanwhile, [], `${a.slug} is finished: nothing to use meanwhile`);
    }
  }
  assert.deepEqual(
    meanwhileFor("invoicing").map((c) => c.name),
    ["QuickBooks Online", "Xero", "FreshBooks", "Stripe"],
  );
  assert.ok(meanwhileFor("quotes").some((c) => c.category === "signatures"));
  assert.deepEqual(meanwhileFor("teleporter"), []);
  assert.equal(appDescription("teleporter"), undefined);
});

test("each stage has its words, and planned says it's on the roadmap and not committed", () => {
  assert.deepEqual(
    stages.map((s) => s.status),
    ["planned", "in-development", "available"],
  );
  assert.equal(stageLabel("available"), null);
  assert.equal(stageLabel("in-development"), "In development");
  assert.equal(stageLabel("planned"), "On the roadmap · not committed");
  for (const s of stages) {
    assert.ok(stageOf(s.status).note.endsWith("."), s.status);
  }
  assert.equal(meanwhileLead("planned"), "Until then, use");
  assert.equal(meanwhileLead("in-development"), "Works with");
});

test("the registry's copy lists each connector once, its owners and whether it's built", () => {
  const slugs = connectors.map((c) => c.slug);
  assert.equal(new Set(slugs).size, slugs.length);
  for (const c of connectors) {
    assert.ok(c.name && c.category && c.description, c.slug);
    assert.ok(c.owners.length > 0 && c.owners.every((o) => o === "member" || o === "workspace"), c.slug);
    assert.equal(typeof c.planned, "boolean", c.slug);
  }
  assert.equal(connectorNamed("google-calendar")?.planned, false);
  assert.equal(connectorNamed("stripe")?.planned, true);
  assert.equal(connectorNamed("teleporter"), undefined);
});
