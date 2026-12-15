import assert from "node:assert/strict";
import { test } from "node:test";

import {
  MAX_TEAM_DEPTH,
  maintains,
  managesTeams,
  memberCount,
  parentChoices,
  teamFilter,
  teamRoleLabel,
  teamsAbove,
  teamsBelow,
  teamsQuery,
  teamTree,
} from "./teams.ts";

test("owners and admins manage every team; members manage none", () => {
  assert.equal(managesTeams("owner"), true);
  assert.equal(managesTeams("admin"), true);
  assert.equal(managesTeams("member"), false);
  assert.equal(managesTeams("someday"), false);
});

test("a team's maintainers change it too, whatever their role in the workspace; its members don't", () => {
  assert.equal(maintains("member", "maintainer"), true);
  assert.equal(maintains("member", "member"), false);
  assert.equal(maintains("member", null), false);
  assert.equal(maintains("admin", null), true);
  assert.equal(maintains("owner", "member"), true);
});

test("a role in a team reads as a word, and one the app doesn't know as the API wrote it", () => {
  assert.equal(teamRoleLabel("maintainer"), "Maintainer");
  assert.equal(teamRoleLabel("member"), "Member");
  assert.equal(teamRoleLabel("lead"), "lead");
  assert.equal(teamRoleLabel("constructor"), "constructor");
});

test("how many are in a team, in words", () => {
  assert.equal(memberCount(0), "No members");
  assert.equal(memberCount(1), "1 member");
  assert.equal(memberCount(4), "4 members");
  assert.equal(memberCount(1200), "1,200 members");
});

test("the list's query carries the filter and the cursor, each only when it's there", () => {
  assert.equal(teamsQuery(undefined), "");
  assert.equal(teamsQuery("des"), "?q=des");
  assert.equal(teamsQuery(undefined, "abc"), "?cursor=abc");
  assert.equal(teamsQuery("a b&c", "x/y"), "?q=a+b%26c&cursor=x%2Fy");
});

test("a page's filter is one value, trimmed, at most 100 characters, or none", () => {
  assert.equal(teamFilter(undefined), undefined);
  assert.equal(teamFilter("   "), undefined);
  assert.equal(teamFilter(["a", "b"]), undefined);
  assert.equal(teamFilter("  design "), "design");
  assert.equal(teamFilter("x".repeat(150))?.length, 100);
});

const tree = [
  { id: "sales", name: "Sales", parent_id: null },
  { id: "west", name: "West", parent_id: "sales" },
  { id: "east", name: "East", parent_id: "sales" },
  { id: "east-1", name: "East one", parent_id: "east" },
  { id: "design", name: "Design", parent_id: null },
  { id: "orphan", name: "Orphan", parent_id: "elsewhere" },
];

test("the teams read as a tree, top down, by name at each level", () => {
  assert.deepEqual(
    teamTree(tree).map((r) => `${"-".repeat(r.depth)}${r.team.id}`),
    ["design", "orphan", "sales", "-east", "--east-1", "-west"],
  );
});

test("the teams above and below a team", () => {
  assert.deepEqual(
    teamsAbove(tree, "east-1").map((t) => t.id),
    ["sales", "east"],
  );
  assert.deepEqual(teamsAbove(tree, "sales"), []);
  assert.deepEqual(
    teamsBelow(tree, "sales").map((t) => t.id),
    ["west", "east", "east-1"],
  );
});

test("a team is never offered itself or a team in it as its parent", () => {
  const allowed = (id: string) =>
    parentChoices(tree, id)
      .filter((r) => r.allowed)
      .map((r) => r.team.id);
  assert.deepEqual(allowed("east"), ["design", "orphan", "sales", "west"]);
  assert.deepEqual(allowed("sales"), ["design", "orphan"]);
});

test("nor a parent that would put a team more than 8 teams deep", () => {
  // A chain of nine teams, t0 at the top and t8 eight deep, and a team with one team in it.
  const chain = Array.from({ length: 9 }, (_, i) => ({
    id: `t${i}`,
    name: `T${i}`,
    parent_id: i ? `t${i - 1}` : null,
  }));
  const teams = [...chain, { id: "a", name: "A", parent_id: null }, { id: "b", name: "B", parent_id: "a" }];
  const choices = parentChoices(teams, "a");
  const ok = (id: string) => choices.find((r) => r.team.id === id)?.allowed;
  assert.equal(ok("t6"), true, "a at 7, b at 8");
  assert.equal(ok("t7"), false, "b would be 9 deep");
  assert.equal(MAX_TEAM_DEPTH, 8);
});
