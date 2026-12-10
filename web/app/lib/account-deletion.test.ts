import assert from "node:assert/strict";
import { test } from "node:test";

import {
  byOutcome,
  confirmsAddress,
  type DeletionWorkspace,
  exportFileName,
  outcomeDescription,
} from "./account-deletion.ts";

const workspace = (outcome: DeletionWorkspace["outcome"], members: number): DeletionWorkspace => ({
  id: outcome,
  slug: outcome,
  name: outcome,
  role: "owner",
  members,
  outcome,
});

test("workspaces are grouped by what deleting the account does to them", () => {
  const groups = byOutcome([
    workspace("left", 3),
    workspace("blocks", 2),
    workspace("held", 1),
    workspace("deleted", 1),
  ]);
  assert.deepEqual(
    groups.blocks.map((w) => w.id),
    ["blocks"],
  );
  assert.deepEqual(
    groups.held.map((w) => w.id),
    ["held"],
  );
  assert.deepEqual(
    groups.deleted.map((w) => w.id),
    ["deleted"],
  );
  assert.deepEqual(
    groups.left.map((w) => w.id),
    ["left"],
  );
});

test("each outcome says what happens, counting the others", () => {
  assert.match(outcomeDescription(workspace("blocks", 2)), /1 other member\b/);
  assert.match(outcomeDescription(workspace("blocks", 3)), /2 other members/);
  assert.match(outcomeDescription(workspace("deleted", 1)), /deleted with your account/);
  assert.match(outcomeDescription(workspace("held", 1)), /legal hold/);
  assert.match(outcomeDescription(workspace("left", 4)), /3 other members/);
});

test("an export is saved under the day's date, in UTC", () => {
  assert.equal(exportFileName(new Date("2026-12-09T23:30:00-05:00")), "harbinger-account-2026-12-10.json");
});

test("the address is confirmed as the API compares it", () => {
  assert.ok(confirmsAddress("  Ada@Example.com ", "ada@example.com"));
  assert.ok(!confirmsAddress("ada@example.co", "ada@example.com"));
});
