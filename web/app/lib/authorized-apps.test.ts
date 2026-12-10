import assert from "node:assert/strict";
import { test } from "node:test";

import {
  appsPage,
  appsPath,
  authorizedCount,
  byApp,
  keptWorkspaces,
  lastUsedOf,
  memberName,
  publisher,
  reachOf,
  reachWords,
  sortOf,
  type GrantedApp,
  type WorkspaceAuthorizedApp,
  workspaceAppsPath,
} from "./authorized-apps.ts";

const agent: GrantedApp = {
  id: "a1",
  name: "A coding agent",
  client_id: "https://agent.example/oauth/client-metadata",
  host: "agent.example",
  verified: false,
  source: "metadata_document",
};

const mine = [
  { id: "w1", name: "Acme Supply" },
  { id: "w2", name: "Globex" },
  { id: "w3", name: "Initech" },
];

test("a page's sort is one the API knows, or the newest authorized first", () => {
  assert.equal(sortOf("name"), "name");
  assert.equal(sortOf("last_used"), "last_used");
  assert.equal(sortOf(undefined), "granted");
  assert.equal(sortOf("everything"), "granted");
  assert.equal(sortOf(["name", "granted"]), "granted");
});

test("the list asks for a page of 100 in its order, at its cursor, and its page keeps the order", () => {
  assert.equal(appsPath("granted", undefined), "/authorized-apps?limit=100&sort=granted");
  assert.equal(appsPath("name", "abc+="), "/authorized-apps?limit=100&sort=name&cursor=abc%2B%3D");
  assert.equal(appsPage("granted"), "/settings/applications");
  assert.equal(appsPage("last_used"), "/settings/applications?sort=last_used");
});

test("how many apps is said when the list fits a page", () => {
  assert.equal(authorizedCount(0, false), "You haven't authorized any app to act as you.");
  assert.equal(authorizedCount(1, false), "You've authorized 1 app to act as you.");
  assert.equal(authorizedCount(3, false), "You've authorized 3 apps to act as you.");
  assert.equal(authorizedCount(100, true), "You've authorized more than 100 apps to act as you.");
});

test("an app's publisher is its host, or Harbinger for our own", () => {
  assert.equal(publisher(agent), "agent.example");
  assert.equal(publisher({ ...agent, source: "first_party", host: "" }), "Harbinger");
  assert.equal(publisher({ ...agent, host: "" }), agent.client_id);
});

test("an authorization's reach is named from the person's workspaces", () => {
  assert.deepEqual(reachOf({ workspace_mode: "all", workspaces: [] }, mine), {
    all: true,
    names: ["Acme Supply", "Globex", "Initech"],
    unnamed: 0,
  });
  const some = reachOf({ workspace_mode: "selected", workspaces: ["w2", "w9"] }, mine);
  assert.deepEqual(some, { all: false, names: ["Globex"], unnamed: 1 });
  assert.equal(reachWords(some), "Globex and 1 more");
  assert.equal(reachWords(reachOf({ workspace_mode: "all", workspaces: [] }, mine)), "All your workspaces");
  assert.equal(reachWords(reachOf({ workspace_mode: "selected", workspaces: ["w1"] }, mine)), "Acme Supply");
  assert.equal(reachWords(reachOf({ workspace_mode: "selected", workspaces: ["w8", "w9"] }, mine)), "2 workspaces");
  assert.equal(reachWords(reachOf({ workspace_mode: "selected", workspaces: [] }, mine)), "No workspace");
});

test("taking a workspace keeps the rest, or every other of the person's for an app reaching them all", () => {
  assert.deepEqual(keptWorkspaces({ workspace_mode: "selected", workspaces: ["w1", "w2"] }, mine, "w1"), ["w2"]);
  assert.deepEqual(keptWorkspaces({ workspace_mode: "selected", workspaces: ["w1"] }, mine, "w1"), []);
  assert.deepEqual(keptWorkspaces({ workspace_mode: "all", workspaces: [] }, mine, "w2"), ["w1", "w3"]);
});

const grant = (id: string, app: GrantedApp, member: string, used: string | null): WorkspaceAuthorizedApp => ({
  id,
  app,
  member: {
    id: member,
    name: member === "m2" ? null : `Member ${member}`,
    email: `${member}@example.com`,
    avatar_url: null,
  },
  scopes: ["user:read"],
  workspace_mode: "selected",
  created_at: "2026-12-01T00:00:00Z",
  last_used_at: used,
  resources: ["mcp"],
});

test("a workspace's authorizations are grouped by app, in the API's order, with when any was last used", () => {
  const other = { ...agent, id: "a2", name: "A hosted agent" };
  const list = [
    grant("g1", agent, "m1", "2026-12-02T00:00:00Z"),
    grant("g2", agent, "m2", "2026-12-05T00:00:00Z"),
    grant("g3", other, "m1", null),
  ];
  const groups = byApp(list);
  assert.deepEqual(
    groups.map((g) => [g.app.id, g.grants.map((x) => x.id)]),
    [
      ["a1", ["g1", "g2"]],
      ["a2", ["g3"]],
    ],
  );
  assert.equal(lastUsedOf(groups[0].grants), "2026-12-05T00:00:00Z");
  assert.equal(lastUsedOf(groups[1].grants), null);
  assert.equal(memberName(list[0].member), "Member m1");
  assert.equal(memberName(list[1].member), "m2@example.com");
});

test("a workspace's apps are asked for a page of 100, every one or those through a server, at a page's cursor", () => {
  const id = "workspace_01kc54x3swfmn9p7jcbnq7z2mw";
  assert.equal(workspaceAppsPath(id, undefined), `/workspaces/${id}/authorized-apps?limit=100`);
  assert.equal(workspaceAppsPath(id, undefined, "mcp"), `/workspaces/${id}/authorized-apps?limit=100&resource=mcp`);
  assert.equal(
    workspaceAppsPath(id, "abc+/=", "mcp"),
    `/workspaces/${id}/authorized-apps?limit=100&resource=mcp&cursor=abc%2B%2F%3D`,
  );
  assert.equal(workspaceAppsPath(id, ["a", "b"], "api"), `/workspaces/${id}/authorized-apps?limit=100&resource=api`);
  assert.equal(workspaceAppsPath(id, ""), `/workspaces/${id}/authorized-apps?limit=100`);
});
