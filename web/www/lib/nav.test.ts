import assert from "node:assert/strict";
import { test } from "node:test";

import { activeNavItem, navHref, sidebarOpen, type NavItem } from "./nav.ts";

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
