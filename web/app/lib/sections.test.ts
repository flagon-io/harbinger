import assert from "node:assert/strict";
import { test } from "node:test";

import { currentSection, type SectionGroup } from "./sections.ts";

const groups: SectionGroup[] = [
  {
    sections: [
      { label: "Profile", icon: null, href: "/settings" },
      { label: "Account", icon: null },
    ],
  },
  {
    title: "Access",
    sections: [
      { label: "Sessions", icon: null, href: "/settings/sessions" },
      { label: "Session keys", icon: null, href: "/settings/sessions-keys" },
    ],
  },
  {
    title: "Workspaces",
    sections: [{ label: "Your workspaces", icon: null, href: "/settings/workspaces", also: ["/new"] }],
  },
];

const current = (pathname: string) => currentSection(groups, "/settings", pathname)?.label;

test("a section is current on its own page and those under it", () => {
  assert.equal(current("/settings/sessions"), "Sessions");
  assert.equal(current("/settings/sessions/"), "Sessions");
  assert.equal(current("/settings/sessions/019b0a4e"), "Sessions");
});

test("whole segments only: one section's address starting another's is no match", () => {
  assert.equal(current("/settings/sessions-keys"), "Session keys");
});

test("the area's root is only itself, never everything under it", () => {
  assert.equal(current("/settings"), "Profile");
  assert.equal(current("/settings/tokens"), undefined);
});

test("a section still to be built is never current", () => {
  assert.equal(current("/settings/account"), undefined);
});

test("a page reached from a section, outside its address, is that section's when it names it", () => {
  assert.equal(current("/new"), "Your workspaces");
  assert.equal(current("/new/"), "Your workspaces");
  assert.equal(current("/new/other"), undefined);
});
