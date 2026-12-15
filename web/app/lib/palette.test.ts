import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import type { NavGroup } from "./nav.ts";
import {
  ASK_VALUE,
  askState,
  fold,
  isApple,
  isPaletteShortcut,
  type KeyPress,
  matchPages,
  matchRecords,
  MAX_RECORDS,
  pageDescriptions,
  pageLine,
  pageScore,
  palettePages,
  paletteView,
  type PaletteRecord,
  recordLine,
  trailOf,
  typedCharacter,
} from "./palette.ts";
import { MAX_RECENTS } from "./recents.ts";
import { workspaceSettingsGroups } from "./settings-nav.ts";

// The workspace's own groups as the sidebar has them (app/[workspace]/nav.ts), icons aside: Overview and Add apps,
// then People, Invitations for owners and admins alone, and one still to be built.
const groups: NavGroup<string>[] = [
  {
    id: "workspace",
    entries: [
      { id: "overview", label: "Overview", icon: "overview", to: { path: "" } },
      { id: "add-apps", label: "Add apps", icon: "add-apps", to: { path: "apps" } },
    ],
  },
  {
    id: "people",
    label: "People",
    entries: [
      { id: "members", label: "Members", icon: "members", to: { path: "members" } },
      {
        id: "invitations",
        label: "Invitations",
        icon: "invitations",
        to: { path: "members/invitations" },
        who: "managers",
      },
      { id: "teams", label: "Teams", icon: "teams", to: { path: "teams" } },
      { id: "reports", label: "Reports", icon: "reports" },
    ],
  },
];

const pagesFor = (role: string, plan = false) => palettePages("acme", { role, plan }, groups, (name) => `icon:${name}`);
const paths = (role: string, plan = false) => pagesFor(role, plan).map((p) => p.path);

test("an owner is offered every page that's built, the workspace's then its settings', in the sidebars' order", () => {
  assert.deepEqual(paths("owner"), [
    "",
    "apps",
    "members",
    "members/invitations",
    "teams",
    "settings/profile",
    "settings/ai",
    "settings/billing",
    "settings/roles",
    "settings/messaging",
    "settings/webhooks",
    "settings/integrations",
    "settings/payments",
    "settings/invoicing",
    "settings/security",
    "settings/domains",
    "settings/directory-sync",
    "settings/installations",
    "settings/installed-apps",
    "settings/access-tokens",
    "settings/token-lifetime",
    "settings/agents",
    "settings/security-log",
    "settings/export",
    "settings/apps",
  ]);
});

test("a page someone's role has nothing on, where they'd only be told who to ask, isn't offered", () => {
  const admin = paths("admin");
  for (const path of ["settings/security-log", "settings/export", "settings/billing"]) {
    assert.ok(!admin.includes(path), `an admin isn't offered ${path}`);
  }
  assert.ok(admin.includes("settings/webhooks"));
  assert.ok(admin.includes("members/invitations"));
  assert.deepEqual(paths("member"), [
    "",
    "apps",
    "members",
    "teams",
    "settings/profile",
    "settings/ai",
    "settings/roles",
    "settings/messaging",
    "settings/integrations",
    "settings/invoicing",
    "settings/installed-apps",
    "settings/token-lifetime",
    "settings/agents",
  ]);
});

test("a role the app doesn't know is offered nothing", () => {
  assert.deepEqual(paths("guest"), []);
});

// The settings' sidebar lists Billing and plans where the workspace has a plan, and for its owners anywhere; the page
// is a 404 to anyone else.
test("Billing and plans is offered by the settings' own rule: a plan, or an owner", () => {
  assert.ok(paths("member", true).includes("settings/billing"));
  assert.ok(!paths("member", false).includes("settings/billing"));
  assert.ok(paths("owner", false).includes("settings/billing"));
});

test("nothing still to be built is offered, and every page is the workspace's own, never a person's", () => {
  const all = pagesFor("owner", true);
  assert.ok(!all.some((p) => p.label === "Reports"));
  const settingsPages = workspaceSettingsGroups("acme", { billing: true }).flatMap((g) => g.sections);
  for (const page of all) {
    assert.ok(!page.path.startsWith("/"), page.path);
    const section = settingsPages.find((s) => s.href === `/acme/${page.path}`);
    if (page.path.startsWith("settings/")) {
      assert.ok(section, `${page.path} is a settings page`);
    }
  }
});

test("each page says where it sits, a settings page's group only where its name is another's too", () => {
  const all = pagesFor("owner", true);
  const trail = (path: string) => trailOf(all.find((p) => p.path === path)!);
  assert.equal(trail("settings/webhooks"), "Settings / Webhooks");
  assert.equal(trail("members"), "People / Members");
  assert.equal(trail(""), "Overview");
  assert.equal(trail("settings/installations"), "Settings / Authorized apps");
  assert.equal(trail("settings/apps"), "Settings / Registered apps");
  assert.equal(all.find((p) => p.path === "settings/webhooks")?.icon, "icon:webhooks");
  assert.equal(all.find((p) => p.path === "teams")?.icon, "teams");
});

// The line under each row says where the page sits and what it's for, so no row's second line is a bare group's name.
test("each page's line says where it sits, then what it's for", () => {
  const all = pagesFor("owner", true);
  const line = (path: string) => pageLine(all.find((p) => p.path === path)!);
  assert.equal(line("settings/webhooks"), "Settings · Tell other systems when something happens here");
  assert.equal(line("members"), "People · Who's in the workspace, and their roles");
  assert.equal(line(""), "What's happening in the workspace, and where to start");
  assert.equal(
    line("settings/installations"),
    "Settings · The apps that can reach the workspace, and what each may do",
  );
  assert.equal(pageLine({ path: "nowhere", trail: ["People"] }), "People");
  assert.equal(pageLine({ path: "nowhere", trail: [] }), "");
});

// Read from the sidebars themselves: the workspace's (its nav.ts, as text, since it draws with icons node can't load)
// and its settings'. A page added to either gets its line in the same change.
test("every page the palette can offer says what it's for", () => {
  const nav = readFileSync(new URL("../app/[workspace]/nav.ts", import.meta.url), "utf8");
  const workspace = [...nav.matchAll(/to: \{ path: "([^"]*)" \}/g)].map((m) => m[1]);
  assert.ok(workspace.length > 5, "nav.ts's paths aren't where this test looks: have they moved?");
  const settings = workspaceSettingsGroups("acme", { billing: true })
    .flatMap((g) => g.sections)
    .flatMap((s) => (s.href?.startsWith("/acme/") ? [s.href.slice("/acme/".length)] : []));
  const missing = [...workspace, ...settings].filter((path) => !pageDescriptions[path]);
  assert.deepEqual(missing, []);
  const offered = new Set([...workspace, ...settings]);
  assert.deepEqual(
    Object.keys(pageDescriptions).filter((path) => !offered.has(path)),
    [],
    "a description for a page that isn't there",
  );
});

test("a record's line says what kind it is and what choosing it does", () => {
  assert.equal(recordLine({ kind: "app" }), "App in use · Open its screen");
  assert.equal(recordLine({ kind: "team" }), "Team · Open its page");
});

test("folding drops case, accents and runs of space", () => {
  assert.equal(fold("  Café   Ops "), "cafe ops");
});

test("a page matches when every word is in its name, trail or group, its name best", () => {
  const page = { label: "Verified domains", trail: ["Settings"], keywords: ["Security"] };
  assert.equal(pageScore(page, "verified domains"), 5);
  assert.equal(pageScore(page, "verif"), 4);
  assert.equal(pageScore(page, "dom"), 3);
  assert.equal(pageScore(page, "ied dom"), 2);
  assert.equal(pageScore(page, "security"), 1);
  assert.equal(pageScore(page, "settings domains"), 1);
  assert.equal(pageScore(page, "webhooks"), 0);
  assert.equal(pageScore(page, "   "), 0);
});

test("matching pages are best first, keeping the sidebars' order between equals", () => {
  const all = pagesFor("owner", true);
  assert.deepEqual(matchPages(all, "apps").map(trailOf), [
    "Add apps",
    "Settings / Authorized apps",
    "Settings / Installed apps",
    "Settings / Registered apps",
  ]);
  assert.deepEqual(
    matchPages(all, "TOKEN").map((p) => p.label),
    ["Token lifetime", "Access tokens"],
  );
});

const apps: PaletteRecord[] = [
  { id: "app_1", label: "Field Service", kind: "app", href: "/acme/apps/field-service" },
  { id: "app_2", label: "Service Desk", kind: "app", href: "/acme/apps/service-desk" },
  { id: "app_3", label: "Invoicing", kind: "app", href: "/acme/apps/invoicing" },
];

test("records read whole match by name, those starting with the query first, the first few", () => {
  assert.deepEqual(
    matchRecords(apps, "service").map((r) => r.label),
    ["Service Desk", "Field Service"],
  );
  assert.deepEqual(
    matchRecords(apps, "field serv").map((r) => r.label),
    ["Field Service"],
  );
  assert.deepEqual(matchRecords(apps, ""), []);
  const many = Array.from({ length: 9 }, (_, i) => ({ ...apps[0], id: `app_${i}`, label: `App ${i}` }));
  assert.equal(matchRecords(many, "app").length, MAX_RECORDS);
});

const available = { available: true } as const;
const off = { available: false, reason: "The workspace's owners turned Ask off, in its General settings." } as const;

test("without a query: the pages opened lately, newest first, then every other page, and no Ask", () => {
  const pages = pagesFor("owner", true);
  const view = paletteView({ query: "", pages, recents: ["settings/webhooks", "teams"], records: [], ask: available });
  assert.deepEqual(
    view.groups.map((g) => g.heading),
    ["Recents", "Pages"],
  );
  assert.deepEqual(
    view.groups[0].entries.map((e) => e.value),
    ["recent:settings/webhooks", "recent:teams"],
  );
  assert.equal(view.groups[1].entries.length, pages.length - 2, "a recent page isn't listed again");
  assert.equal(view.ask, null);
  assert.equal(view.first, "recent:settings/webhooks");
});

test("recents are only the pages this person may still open, at most a handful", () => {
  const pages = pagesFor("member");
  const recents = ["settings/security-log", "teams", "nowhere", ...pages.map((p) => p.path)];
  const view = paletteView({ query: "", pages, recents, records: [], ask: available });
  const recent = view.groups.find((g) => g.id === "recents")!.entries;
  assert.equal(recent.length, MAX_RECENTS);
  assert.ok(!recent.some((e) => e.value === "recent:settings/security-log"));
  assert.equal(recent[0].value, "recent:teams");
});

test("with a query: matching recents, matching pages, records, then Ask AI, last", () => {
  const pages = pagesFor("owner", true);
  const records: PaletteRecord[] = [{ id: "team_1", label: "Web team", kind: "team", href: "/acme/teams/web" }];
  const view = paletteView({ query: " web ", pages, recents: ["settings/webhooks"], records, ask: available });
  assert.deepEqual(
    view.groups.map((g) => [g.heading, g.entries.map((e) => e.value)]),
    [
      ["Recents", ["recent:settings/webhooks"]],
      ["Records", ["record:team:team_1"]],
    ],
  );
  assert.deepEqual(view.ask, { value: ASK_VALUE, text: "web", state: available });
  assert.equal(view.first, "recent:settings/webhooks");
});

test("when nothing else matches, Ask AI is the first row, and selected", () => {
  const view = paletteView({
    query: "how do I invite my team?",
    pages: pagesFor("owner"),
    recents: [],
    records: [],
    ask: available,
  });
  assert.deepEqual(view.groups, []);
  assert.equal(view.ask?.text, "how do I invite my team?");
  assert.equal(view.first, ASK_VALUE);
});

test("Ask AI that can't ask is still listed, with why, and never selected", () => {
  const view = paletteView({ query: "zzz", pages: pagesFor("owner"), recents: [], records: [], ask: off });
  assert.deepEqual(view.ask, { value: ASK_VALUE, text: "zzz", state: off });
  assert.equal(view.first, "");
});

test("records are only listed with a query", () => {
  const view = paletteView({ query: "", pages: [], recents: [], records: apps, ask: available });
  assert.deepEqual(view.groups, []);
});

test("Ask's state says why it can't ask, before anyone chooses it", () => {
  const policy = { assistant_enabled: true, provider_configured: true, assistant_available: true };
  assert.deepEqual(askState(policy), { available: true });
  const noProvider = askState({ ...policy, provider_configured: false, assistant_available: false });
  assert.equal(noProvider.available, false);
  assert.match(!noProvider.available ? noProvider.reason : "", /no model provider/);
  const turnedOff = askState({ ...policy, assistant_enabled: false, assistant_available: false });
  assert.match(!turnedOff.available ? turnedOff.reason : "", /owners turned Ask off/);
  const unread = askState(null);
  assert.match(!unread.available ? unread.reason : "", /can't be reached/);
});

const press = (key: string, held: Partial<KeyPress> = {}): KeyPress => ({
  key,
  metaKey: false,
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  ...held,
});

test("⌘K and Ctrl K open the palette on any platform, and nothing else does", () => {
  assert.ok(isPaletteShortcut(press("k", { metaKey: true })));
  assert.ok(isPaletteShortcut(press("K", { ctrlKey: true })));
  assert.ok(!isPaletteShortcut(press("k")));
  assert.ok(!isPaletteShortcut(press("k", { ctrlKey: true, shiftKey: true })));
  assert.ok(!isPaletteShortcut(press("k", { metaKey: true, altKey: true })));
  assert.ok(!isPaletteShortcut(press("j", { ctrlKey: true })));
});

test("typing into the overview's field types a character; keys that type none, and shortcuts, don't", () => {
  assert.equal(typedCharacter(press("w")), "w");
  assert.equal(typedCharacter(press("É", { shiftKey: true })), "É");
  assert.equal(typedCharacter(press("😀")), "😀");
  for (const key of [" ", "Enter", "Tab", "ArrowDown", "Escape", "Shift"]) {
    assert.equal(typedCharacter(press(key)), null, key);
  }
  assert.equal(typedCharacter(press("c", { ctrlKey: true })), null);
  assert.equal(typedCharacter(press("v", { metaKey: true })), null);
});

test("Apple's platforms are told apart by name", () => {
  assert.ok(isApple("MacIntel"));
  assert.ok(isApple("iPhone"));
  assert.ok(!isApple("Win32"));
  assert.ok(!isApple("Linux x86_64"));
});
