import assert from "node:assert/strict";
import { test } from "node:test";

import { appNamed, bundleNamed } from "@harbinger/config/catalog";

import {
  bundleSlug,
  cleanAnswers,
  cleanPicks,
  MAX_DESCRIPTION,
  planItems,
  planWords,
  setupSteps,
} from "./setup-plan.ts";

test("a form's answers keep the catalog's own, each once, and nothing else", () => {
  const got = cleanAnswers({
    activities: ["on-site", "sell", "on-site", "mining", 7],
    size: "galactic",
    today: "spreadsheets",
    keeps: ["accounting", "fax"],
    description: `  ${"x".repeat(MAX_DESCRIPTION + 10)}  `,
  });
  assert.deepEqual(got.activities, ["on-site", "sell"]);
  assert.equal(got.size, "");
  assert.equal(got.today, "spreadsheets");
  assert.deepEqual(got.keeps, ["accounting"]);
  assert.equal(got.description.length, MAX_DESCRIPTION);
  assert.deepEqual(cleanAnswers("nonsense"), { activities: [], size: "", today: "", keeps: [], description: "" });
});

test("a plan's picks are the catalog's bundles and apps alone, each once", () => {
  assert.deepEqual(cleanPicks(["crm", "crm", "mining"], ["connectors", 3]), { bundles: ["crm"], apps: ["connectors"] });
  assert.deepEqual(cleanPicks(null, "x"), { bundles: [], apps: [] });
});

test("a plan reads as its bundles and apps by name, or the core alone", () => {
  assert.deepEqual(planWords({ start: "bundles", bundles: ["field-service"], apps: ["connectors"] }), [
    "Field service bundle",
    "Connectors",
  ]);
  assert.deepEqual(planWords({ start: "core", bundles: [], apps: [] }), ["The core alone"]);
});

test("a plan's confirmation says what each bundle brings and what each app does, and the core adds nothing", () => {
  const bundle = bundleNamed("field-service");
  const app = appNamed("connectors");
  assert.ok(bundle && app, "the catalog has the field service bundle and connectors");
  const items = planItems({ start: "bundles", bundles: ["field-service", "nope"], apps: ["connectors", "nope"] });
  assert.deepEqual(
    items.map((i) => i.slug),
    ["field-service", "connectors"],
    "only the catalog's",
  );
  assert.equal(items[0].summary, bundle.for);
  assert.deepEqual(
    items[0].apps.map((a) => a.name),
    bundle.apps.map((a) => appNamed(a)?.name),
  );
  assert.ok(
    items[0].apps.every((a) => a.summary !== ""),
    "every app says what it does",
  );
  assert.deepEqual(items[1], { slug: "connectors", name: app.name, summary: app.summary, apps: [] });
  assert.deepEqual(planItems({ start: "core", bundles: ["field-service"], apps: [] }), []);
});

// The workspace's list as the overview reads it: Harbinger's own apps and bundles, installed or not.
const listed = (slug: string, installed = false, extra: { included?: boolean; by_harbinger?: boolean } = {}) => ({
  slug,
  by_harbinger: extra.by_harbinger ?? true,
  installation_id: installed ? "inst_1" : null,
  included: extra.included ?? false,
});

test("without a plan, the one step is making one, for owners and admins alone", () => {
  const steps = setupSteps("acme", null, [], { manages: true });
  assert.deepEqual(
    steps.map((s) => [s.id, s.label, s.href]),
    [["plan", "Make a setup plan", "/new/acme"]],
  );
  assert.deepEqual(setupSteps("acme", null, [], { manages: false }), []);
});

test("with a plan, each bundle and app it starts with that isn't installed yet is a step, to its screen", () => {
  const plan = { start: "bundles" as const, bundles: ["field-service"], apps: ["connectors", "contacts"] };
  const apps = [listed(bundleSlug("field-service")), listed("connectors"), listed("contacts", true)];
  const steps = setupSteps("acme", plan, apps, { manages: false });
  const bundle = bundleNamed("field-service")!;
  const app = appNamed("connectors")!;
  assert.deepEqual(steps, [
    {
      id: "field-service-bundle",
      label: `Add the ${bundle.name} bundle`,
      detail: bundle.for,
      href: "/acme/apps/field-service-bundle",
    },
    { id: "connectors", label: `Add ${app.name}`, detail: app.summary, href: "/acme/apps/connectors" },
  ]);
});

test("what's installed, included, someone else's or not offered isn't a step; the core alone has none", () => {
  const plan = { start: "bundles" as const, bundles: ["field-service"], apps: ["connectors", "contacts"] };
  const apps = [
    listed(bundleSlug("field-service"), true),
    listed("connectors", false, { by_harbinger: false }),
    listed("contacts", false, { included: true }),
  ];
  assert.deepEqual(setupSteps("acme", plan, apps, { manages: true }), []);
  assert.deepEqual(setupSteps("acme", plan, [], { manages: true }), []);
  assert.deepEqual(setupSteps("acme", plan, null, { manages: true }), [], "apps that can't be read: no steps");
  assert.deepEqual(setupSteps("acme", { start: "core", bundles: [], apps: [] }, apps, { manages: true }), []);
});
