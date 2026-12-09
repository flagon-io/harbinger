import assert from "node:assert/strict";
import { test } from "node:test";

import type { Result } from "./result.ts";
import {
  can,
  canManage,
  movedFromSettings,
  movedPath,
  roleLabel,
  rolesFor,
  workspaceFound,
  workspaceFromList,
} from "./workspaces.ts";

type W = { slug: string; name: string };
const acme: W = { slug: "acme", name: "Acme" };
const globex: W = { slug: "globex", name: "Globex" };
const list = (data: W[], next?: string): Result<W[]> =>
  next ? { ok: true, status: 200, data, next } : { ok: true, status: 200, data };

test("a workspace in your list is found there, with no call of its own", () => {
  assert.deepEqual(workspaceFromList(list([acme, globex]), "globex"), { ok: true, status: 200, data: globex });
});

test("a slug that isn't in the list is asked for by itself: on a later page, or a workspace's old slug", () => {
  assert.equal(workspaceFromList(list([acme]), "initech"), null);
  assert.equal(workspaceFromList(list([]), "acme"), null);
  assert.equal(workspaceFromList(list([acme], "http://api/workspaces?cursor=x"), "initech"), null);
  // Found on the first page, it's found, however many pages follow.
  assert.equal(workspaceFromList(list([acme], "http://api/workspaces?cursor=x"), "acme")?.ok, true);
});

test("the list's failure is the answer: signed out stays 401, an outage stays an outage", () => {
  const refused: Result<W[]> = { ok: false, status: 401, error: { message: "Sign in." } };
  assert.equal(workspaceFromList(refused, "acme"), refused);
  const down: Result<W[]> = { ok: false, status: 0, error: { message: "Down." } };
  assert.equal(workspaceFromList(down, "acme"), down);
});

test("asked for by its slug: the workspace whose slug it is, then one that had it, else 404", () => {
  assert.deepEqual(workspaceFound(list([globex]), "globex"), { ok: true, status: 200, data: globex });
  // Acme had "globex" once, and Globex has taken it since: it's Globex's now.
  assert.deepEqual(workspaceFound(list([acme, globex]), "globex"), { ok: true, status: 200, data: globex });
  assert.deepEqual(workspaceFound(list([acme]), "globex"), { ok: true, status: 200, data: acme });
  assert.deepEqual(workspaceFound(list([]), "initech"), {
    ok: false,
    status: 404,
    error: { message: "There's nothing here." },
  });
  const down: Result<W[]> = { ok: false, status: 0, error: { message: "Down." } };
  assert.equal(workspaceFound(down, "acme"), down);
});

test("a moved workspace's page is the same page at its new slug", () => {
  assert.equal(movedPath("/acme", "acme", "acme-supply"), "/acme-supply");
  assert.equal(movedPath("/acme/members", "acme", "acme-supply"), "/acme-supply/members");
  assert.equal(movedPath("/acme?tab=1", "acme", "acme-supply"), "/acme-supply?tab=1");
  assert.equal(movedPath("/acmes/settings", "acme", "acme-supply"), null);
  assert.equal(movedPath("/settings", "acme", "acme-supply"), null);
});

test("a role reads as a word, and one www does not know yet as the API wrote it", () => {
  assert.equal(roleLabel("owner"), "Owner");
  assert.equal(roleLabel("admin"), "Admin");
  assert.equal(roleLabel("member"), "Member");
  assert.equal(roleLabel("billing"), "billing");
  assert.equal(roleLabel("constructor"), "constructor");
});

test("roles have what the API gives them: owners everything, admins people and the name, members nothing", () => {
  assert.equal(can("owner", "administer"), true);
  assert.equal(can("admin", "rename"), true);
  assert.equal(can("admin", "administer"), false);
  assert.equal(can("member", "manageMembers"), false);
  assert.equal(can("constructor", "rename"), false);
});

test("only owners touch owners; admins manage admins and members; members manage nobody", () => {
  assert.equal(canManage("owner", "owner", "member"), true);
  assert.equal(canManage("admin", "member", "admin"), true);
  assert.equal(canManage("admin", "admin"), true);
  assert.equal(canManage("admin", "owner"), false);
  assert.equal(canManage("admin", "member", "owner"), false);
  assert.equal(canManage("member", "member"), false);
});

test("the roles a menu offers: what you may give, and for yourself any below your own", () => {
  assert.deepEqual(rolesFor("owner", "member", false), ["owner", "admin", "member"]);
  assert.deepEqual(rolesFor("admin", "member", false), ["admin", "member"]);
  assert.deepEqual(rolesFor("admin", "admin", true), ["admin", "member"]);
  assert.deepEqual(rolesFor("member", "member", true), ["member"]);
  assert.deepEqual(rolesFor("admin", "owner", false), ["owner"]);
});

test("a workspace's members and invitations moved out of its settings, and their old addresses follow", () => {
  assert.equal(movedFromSettings("/acme/settings/members"), "/acme/members");
  assert.equal(movedFromSettings("/acme/settings/invitations"), "/acme/members/invitations");
  assert.equal(movedFromSettings("/acme/settings/members/more"), "/acme/members/more");
  assert.equal(movedFromSettings("/acme/settings"), null);
  assert.equal(movedFromSettings("/acme/settings/membersx"), null);
  assert.equal(movedFromSettings("/acme/members"), null);
  assert.equal(movedFromSettings("/settings/tokens"), null);
});
