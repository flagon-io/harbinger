import assert from "node:assert/strict";
import { test } from "node:test";

import { cleanAnswers, cleanPicks, MAX_DESCRIPTION, planWords } from "./setup-plan.ts";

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
