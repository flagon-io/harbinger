import assert from "node:assert/strict";
import { test } from "node:test";

import { LAST_WORKSPACE_COOKIE, lastWorkspaceCookie, lastWorkspaceFrom, wayBack } from "./last-workspace.ts";

const workspaces = [
  { slug: "northwind-supply", name: "Northwind Supply" },
  { slug: "bluebird-services", name: "Bluebird Services" },
];

test("the way back is to the workspace you were last in", () => {
  assert.deepEqual(wayBack(workspaces, "bluebird-services"), {
    href: "/bluebird-services",
    label: "Back to Bluebird Services",
  });
});

test("without a workspace you're in, the way back is home", () => {
  const home = { href: "/", label: "Back to workspaces" };
  assert.deepEqual(wayBack(workspaces, undefined), home);
  assert.deepEqual(wayBack(workspaces, ""), home);
  // One you've left, or never were in: the cookie is trusted for nothing.
  assert.deepEqual(wayBack(workspaces, "someone-elses"), home);
  assert.deepEqual(wayBack([], "northwind-supply"), home);
  assert.deepEqual(wayBack(workspaces, "%E0%A4%A"), home);
});

test("the cookie names the workspace, across the whole app, for a year", () => {
  const cookie = lastWorkspaceCookie("northwind-supply", true);
  assert.match(cookie, new RegExp(`^${LAST_WORKSPACE_COOKIE}=northwind-supply; `));
  assert.match(cookie, /; Path=\/;/);
  assert.match(cookie, /; Max-Age=31536000;/);
  assert.match(cookie, /; SameSite=Lax; Secure$/);
  assert.doesNotMatch(lastWorkspaceCookie("northwind-supply", false), /Secure/);
});

test("what the cookie holds reads back as it was written", () => {
  const written = lastWorkspaceCookie("a b;c=d", false).split("; Path")[0];
  const value = lastWorkspaceFrom(`theme=dark; ${written}; other=1`);
  assert.deepEqual(wayBack([{ slug: "a b;c=d", name: "Odd" }], value), { href: "/a b;c=d", label: "Back to Odd" });
});

test("the cookie is found among the others, by its whole name", () => {
  assert.equal(lastWorkspaceFrom("a=1; last_workspace=northwind-supply; b=2"), "northwind-supply");
  assert.equal(lastWorkspaceFrom("last_workspace=bluebird-services"), "bluebird-services");
  assert.equal(lastWorkspaceFrom("not_last_workspace=x; a=1"), undefined);
  assert.equal(lastWorkspaceFrom(""), undefined);
});
