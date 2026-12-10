import assert from "node:assert/strict";
import { test } from "node:test";

import { maintains, managesTeams, memberCount, teamFilter, teamRoleLabel, teamsQuery } from "./teams.ts";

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
