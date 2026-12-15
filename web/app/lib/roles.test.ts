import assert from "node:assert/strict";
import { test } from "node:test";

import {
  changeCount,
  explainAccess,
  grantCount,
  grantChanges,
  grantErrors,
  grantList,
  grantMap,
  groupCount,
  holds,
  type Permission,
  permissionGroups,
  reachLabel,
  roleKeyFrom,
  roleState,
  sameGrants,
  withReach,
} from "./roles.ts";

const perm = (name: string, object: string | null): Permission => ({
  name,
  description: `Lets someone ${name}.`,
  scope: "records:write",
  object,
  action: name.split(":")[1],
  reaches: object ? ["own", "team", "all"] : ["all"],
  admins: "all",
  members: "none",
});

const catalog = [
  perm("crm.deal:read", "crm.deal"),
  perm("crm.deal:approve-discount", "crm.deal"),
  perm("members:manage", null),
  perm("billing.bill:approve", "billing.bill"),
  perm("access-tokens:manage", null),
];

test("the catalog is grouped by object, the workspace's own first, then each app's", () => {
  const groups = permissionGroups(catalog);
  assert.deepEqual(
    groups.map((g) => [g.key, g.title, g.app]),
    [
      ["access-tokens", "Access tokens", null],
      ["members", "Members", null],
      ["billing.bill", "Bill", "billing"],
      ["crm.deal", "Deal", "crm"],
    ],
  );
  const deal = groups.find((g) => g.key === "crm.deal")!;
  assert.deepEqual(
    deal.rows.map((r) => [r.label, r.onRecords, r.reaches]),
    [
      ["Read", true, ["none", "own", "team", "all"]],
      ["Approve discount", true, ["none", "own", "team", "all"]],
    ],
  );
  assert.deepEqual(groups[1].rows[0].reaches, ["none", "all"]);
});

test("a granted permission the catalog doesn't list is shown in its object's group, never dropped", () => {
  const groups = permissionGroups(catalog, ["crm.deal.cost_price:read", "crm.deal:read", "gone.thing:do"]);
  const deal = groups.find((g) => g.key === "crm.deal")!;
  const field = deal.rows.find((r) => r.name === "crm.deal.cost_price:read")!;
  assert.equal(field.unlisted, true);
  assert.equal(field.label, "Read cost price");
  assert.deepEqual(field.reaches, ["none", "all"]);
  assert.equal(deal.rows.filter((r) => r.name === "crm.deal:read").length, 1);
  assert.ok(groups.some((g) => g.key === "gone.thing" && g.rows[0].unlisted));
});

test("a reach reads as how many records, or whether, for a permission on none", () => {
  assert.equal(reachLabel("none", true), "No access");
  assert.equal(reachLabel("own", true), "Their own");
  assert.equal(reachLabel("team", true), "Their teams'");
  assert.equal(reachLabel("all", true), "All");
  assert.equal(reachLabel("none", false), "Not granted");
  assert.equal(reachLabel("all", false), "Granted");
});

test("grants go to a map and back in the API's order; none takes one out", () => {
  const map = grantMap([
    { permission: "members:manage", reach: "all" },
    { permission: "crm.deal:read", reach: "team" },
  ]);
  assert.deepEqual(grantList(map), [
    { permission: "crm.deal:read", reach: "team" },
    { permission: "members:manage", reach: "all" },
  ]);
  const next = withReach(withReach(map, "crm.deal:read", "none"), "billing.bill:approve", "own");
  assert.deepEqual(next, { "members:manage": "all", "billing.bill:approve": "own" });
  assert.deepEqual(map, { "members:manage": "all", "crm.deal:read": "team" }, "the map it came from is unchanged");
});

test("what changed between two sets of grants, and how many changes, in words", () => {
  const before = grantMap([
    { permission: "a:x", reach: "all" },
    { permission: "b.c:read", reach: "own" },
    { permission: "d:y", reach: "all" },
  ]);
  const after = grantMap([
    { permission: "b.c:read", reach: "all" },
    { permission: "d:y", reach: "all" },
    { permission: "e:z", reach: "all" },
  ]);
  assert.deepEqual(grantChanges(before, after), { added: ["e:z"], removed: ["a:x"], changed: ["b.c:read"] });
  assert.equal(changeCount(before, after), "3 changes");
  assert.equal(changeCount(before, withReach(before, "a:x", "none")), "1 change");
  assert.equal(changeCount(before, { ...before }), "No changes");
  assert.equal(sameGrants(before, { ...before }), true);
  assert.equal(sameGrants(before, after), false);
});

test("a group says how many of its permissions are granted", () => {
  const deal = permissionGroups(catalog).find((g) => g.key === "crm.deal")!;
  assert.equal(groupCount(deal, { "crm.deal:read": "all" }), "1 of 2");
});

test("the API's refusals land on the rows they're about", () => {
  const sent = [
    { permission: "crm.deal:read", reach: "all" as const },
    { permission: "members:manage", reach: "own" as const },
  ];
  // Huma's own check, by the grant's place in what was sent.
  assert.deepEqual(
    grantErrors(
      { message: "The given data was invalid.", errors: { "grants.1.reach": "expected value to be one of" } },
      sent,
    ),
    { rows: { "members:manage": "expected value to be one of" }, message: undefined },
  );
  // The catalog's check, of the field, naming the permission.
  assert.deepEqual(
    grantErrors(
      {
        message: "The given data was invalid.",
        errors: { grants: "The grants members:manage: acts on no records, so its reach is all." },
      },
      sent,
    ),
    { rows: { "members:manage": "Acts on no records, so its reach is all." }, message: undefined },
  );
  // Anything else is the form's.
  assert.deepEqual(grantErrors({ message: "The given data was invalid.", errors: { name: "is required" } }, sent), {
    rows: {},
    message: "is required",
  });
  // A 403 naming a permission held too narrowly marks its row, and keeps its message.
  const refused = grantErrors(
    { message: "This would grant crm.deal:read wider than you hold it: nobody grants what they don't hold." },
    sent,
  );
  assert.deepEqual(Object.keys(refused.rows), ["crm.deal:read"]);
  assert.match(refused.message ?? "", /wider than you hold it/);
});

test("a member's access is each permission at its widest reach, their role's grant first, then each team's", () => {
  const held = explainAccess({
    role: "member",
    grants: [
      { permission: "crm.deal:read", reach: "team", from: "team", team_id: "team_1" },
      { permission: "crm.deal:read", reach: "own", from: "role", team_id: null },
      { permission: "crm.deal:read", reach: "all", from: "team", team_id: "team_2" },
      { permission: "members:manage", reach: "all", from: "team", team_id: "team_1" },
    ],
  });
  assert.deepEqual(
    held.map((h) => [h.permission, h.reach, h.sources.map((s) => s.team_id ?? s.from)]),
    [
      ["crm.deal:read", "all", ["role", "team_1", "team_2"]],
      ["members:manage", "all", ["team_1"]],
    ],
  );
  assert.equal(
    holds(
      held.map((h) => ({ permission: h.permission })),
      "members:manage",
    ),
    true,
  );
  assert.equal(holds(undefined, "members:manage"), false);
});

test("a role's key is made from its name as the API takes one", () => {
  assert.equal(roleKeyFrom("Dispatcher"), "dispatcher");
  assert.equal(roleKeyFrom("  Sales  Lead (East) "), "sales-lead-east");
  assert.equal(roleKeyFrom("Café manager"), "cafe-manager");
  assert.equal(roleKeyFrom("2nd line"), "nd-line");
  assert.equal(roleKeyFrom("!!!"), "");
  assert.ok(roleKeyFrom("a".repeat(60)).length <= 40);
  assert.match(roleKeyFrom("x ".repeat(30)), /^[a-z][a-z0-9]*(-[a-z0-9]+)*$/);
});

test("where a role stands", () => {
  assert.equal(roleState({ built_in: true, published_version: null, draft: null }), "built-in");
  const draft = { version: 1, grants: [], created_at: "2026-12-15T09:30:00Z" };
  assert.equal(roleState({ built_in: false, published_version: null, draft }), "draft");
  assert.equal(roleState({ built_in: false, published_version: 1, draft }), "changed");
  assert.equal(roleState({ built_in: false, published_version: 1, draft: null }), "published");
});

test("how many permissions something grants, in words", () => {
  assert.equal(grantCount(0), "Grants nothing.");
  assert.equal(grantCount(1), "Grants 1 permission.");
  assert.equal(grantCount(4), "Grants 4 permissions.");
});
