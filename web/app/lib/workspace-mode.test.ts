import assert from "node:assert/strict";
import { test } from "node:test";

import { forWorkspaceMode, singleWorkspace } from "./workspace-mode.ts";

test("the install runs a single workspace only when it says so", () => {
  assert.equal(singleWorkspace({ APP_ENV: "production" }), false);
  assert.equal(singleWorkspace({ APP_ENV: "production", WORKSPACE_MODE: "multi" }), false);
  assert.equal(singleWorkspace({ APP_ENV: "production", WORKSPACE_MODE: "single" }), true);
  assert.throws(() => singleWorkspace({ APP_ENV: "production", WORKSPACE_MODE: "one" }), /WORKSPACE_MODE/);
});

test("where the install runs a single workspace, no link is about another: your workspaces, or making one", () => {
  const links = [
    { href: "/settings/workspaces", label: "Your workspaces" },
    { href: "/new", label: "Make a workspace" },
    { href: "/settings/profile", label: "Settings" },
    { label: "Soon" },
  ];
  assert.deepEqual(forWorkspaceMode(links, false), links);
  assert.deepEqual(forWorkspaceMode(links, true), [
    { href: "/settings/profile", label: "Settings" },
    { label: "Soon" },
  ]);
});
