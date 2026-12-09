import assert from "node:assert/strict";
import { test } from "node:test";

import {
  activeNavItem,
  entryHref,
  navHref,
  sidebarOpen,
  workspacePages,
  type NavDestination,
  type NavGroup,
  type NavItem,
} from "./nav.ts";

const overview: NavItem = { id: "overview", label: "Overview", path: "", icon: null };
const reports: NavItem = { id: "reports", label: "Reports", path: "reports", icon: null };
const yearly: NavItem = { id: "yearly", label: "Yearly", path: "reports/yearly", icon: null };
const items = [overview, reports, yearly];

test("an item's address is under its workspace's", () => {
  assert.equal(navHref("acme", ""), "/acme");
  assert.equal(navHref("acme", "reports"), "/acme/reports");
});

test("the workspace's own page is only itself", () => {
  assert.equal(activeNavItem(items, "acme", "/acme"), overview);
  assert.equal(activeNavItem(items, "acme", "/acme/"), overview);
  assert.equal(activeNavItem([overview], "acme", "/acme/anything"), undefined);
});

test("a page under an item is that item's, the longest match winning, by whole segments", () => {
  assert.equal(activeNavItem(items, "acme", "/acme/reports"), reports);
  assert.equal(activeNavItem(items, "acme", "/acme/reports/2026"), reports);
  assert.equal(activeNavItem(items, "acme", "/acme/reports/yearly/2026"), yearly);
  assert.equal(activeNavItem(items, "acme", "/acme/reportsx"), undefined);
});

test("nothing is current in another workspace, or outside any", () => {
  assert.equal(activeNavItem(items, "acme", "/acme-two"), undefined);
  assert.equal(activeNavItem(items, "acme", "/acme-two/reports"), undefined);
  assert.equal(activeNavItem(items, "acme", "/new"), undefined);
});

test("the sidebar starts open until someone collapses it", () => {
  assert.equal(sidebarOpen(undefined), true);
  assert.equal(sidebarOpen("true"), true);
  assert.equal(sidebarOpen("false"), false);
});

test("an entry goes under its workspace, or to the docs", () => {
  const docs = "https://docs.example.test";
  assert.equal(entryHref({ path: "" }, "acme", docs), "/acme");
  assert.equal(entryHref({ path: "members" }, "acme", docs), "/acme/members");
  assert.equal(entryHref({ docs: "/api/reference" }, "acme", `${docs}/`), `${docs}/api/reference`);
});

test("an install without docs leaves out the entries that lead there, and only those", () => {
  assert.equal(entryHref({ docs: "/api/reference" }, "acme", null), null);
  assert.equal(entryHref({ path: "members" }, "acme", null), "/acme/members");
});

test("only entries under the workspace can be the page you're on; one not built yet is none", () => {
  const groups: NavGroup[] = [
    { id: "workspace", entries: [{ id: "overview", label: "Overview", icon: null, to: { path: "" } }] },
    {
      id: "more",
      label: "More",
      entries: [
        { id: "api", label: "API", icon: null, to: { docs: "/api/reference" } },
        { id: "later", label: "Later", icon: null },
        { id: "members", label: "Members", icon: null, to: { path: "members" } },
      ],
    },
  ];
  assert.deepEqual(
    workspacePages(groups).map((p) => [p.id, p.path]),
    [
      ["overview", ""],
      ["members", "members"],
    ],
  );
});

test("a workspace's entry can't point at anyone's own settings, or anywhere in the app outside the workspace", () => {
  // @ts-expect-error -- a person's own settings aren't the workspace's: NavDestination has no way to say them.
  const personal: NavDestination = { app: "/settings/tokens" };
  assert.ok(personal);
});
