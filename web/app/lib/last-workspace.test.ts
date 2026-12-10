import assert from "node:assert/strict";
import { test } from "node:test";

import { LAST_WORKSPACE_COOKIE, lastFirst, lastWorkspaceCookie, lastWorkspaceFrom, wayBack } from "./last-workspace.ts";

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

test("without a workspace you're in, the way back is choosing one of your workspaces", () => {
  const picker = { href: "/workspaces", label: "Back to workspaces" };
  assert.deepEqual(wayBack(workspaces, undefined), picker);
  assert.deepEqual(wayBack(workspaces, ""), picker);
  // One you've left, or never were in: the cookie is trusted for nothing.
  assert.deepEqual(wayBack(workspaces, "someone-elses"), picker);
  assert.deepEqual(wayBack(workspaces, "%E0%A4%A"), picker);
  // Your workspaces unknown, the API unable to list them: the picker, which lists them again.
  assert.deepEqual(wayBack(null, undefined), picker);
  assert.deepEqual(wayBack(null, "northwind-supply"), picker);
});

test("the picker offers the workspace you were last in first, and marks it", () => {
  const three = [...workspaces, { slug: "kestrel-labs", name: "Kestrel Labs" }];
  assert.deepEqual(lastFirst(three, "kestrel-labs"), {
    workspaces: [three[2], three[0], three[1]],
    last: "kestrel-labs",
  });
  assert.deepEqual(lastFirst(three, "northwind-supply"), { workspaces: three, last: "northwind-supply" });
  // Without one you're still in, as they came, none marked: the cookie is trusted for nothing.
  for (const cookie of [undefined, "", "someone-elses", "%E0%A4%A"]) {
    assert.deepEqual(lastFirst(three, cookie), { workspaces: three }, String(cookie));
  }
  // What the cookie holds is read as it was written.
  const odd = [workspaces[0], { slug: "a b", name: "Odd" }];
  assert.deepEqual(lastFirst(odd, encodeURIComponent("a b")).last, "a b");
});

test("in no workspace, the way back is making one, never home, which would only send you there", () => {
  const make = { href: "/new", label: "Make a workspace", make: true };
  assert.deepEqual(wayBack([], undefined), make);
  // One you've left, removed from your only workspace: the cookie still names it.
  assert.deepEqual(wayBack([], "northwind-supply"), make);
  assert.deepEqual(wayBack([], "%E0%A4%A"), make);
});

test("where the install runs a single workspace, the way back is to it, whatever the cookie says", () => {
  const one = [workspaces[0]];
  const back = { href: "/northwind-supply", label: "Back to Northwind Supply" };
  assert.deepEqual(wayBack(one, undefined, true), back);
  assert.deepEqual(wayBack(one, "someone-elses", true), back);
  assert.deepEqual(wayBack(one, "northwind-supply", true), back);
  // Before its first person makes it, making it; with the API unable to say, home, as ever.
  assert.deepEqual(wayBack([], undefined, true), { href: "/new", label: "Make a workspace", make: true });
  assert.deepEqual(wayBack(null, undefined, true), { href: "/", label: "Back to workspaces" });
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
