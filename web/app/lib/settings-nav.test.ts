import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

import { currentSection, type SectionGroup } from "./sections.ts";
import {
  accessGroup,
  personalSettings,
  personalSettingsGroups,
  SETTINGS_HOME,
  settingsLanding,
  workspaceSettingsGroups,
  workspaceSettingsHome,
} from "./settings-nav.ts";

// Each group as its heading and its pages' labels, the shape the sidebar draws.
const shape = (groups: readonly SectionGroup<unknown>[]) =>
  groups.map((g) => [g.title ?? "", g.sections.map((s) => s.label)]);

test("a workspace's settings are grouped, in order, as an organization's settings are", () => {
  assert.deepEqual(shape(workspaceSettingsGroups("acme", { billing: true })), [
    ["", ["General", "AI"]],
    ["Access", ["Billing and plans", "Roles"]],
    ["Communication", ["Messaging"]],
    ["Automation", ["Webhooks"]],
    ["Integrations", ["Integrations"]],
    ["Payments", ["Payment provider", "Invoicing"]],
    ["Security", ["Authentication security", "Verified domains", "Directory sync"]],
    ["Third-party access", ["Authorized apps", "Installed apps", "Access tokens", "Token lifetime", "Agents and MCP"]],
    ["Archive", ["Security log", "Import and export"]],
    ["Developer settings", ["Registered apps"]],
  ]);
});

test("Access lists Billing and plans only where the install bills, and is the same group the sidebar streams in", () => {
  const access = workspaceSettingsGroups("acme", { billing: false })[1];
  assert.deepEqual(shape([access]), [["Access", ["Roles"]]]);
  assert.deepEqual(access, accessGroup("acme", { billing: false }));
  assert.deepEqual(workspaceSettingsGroups("acme", { billing: true })[1], accessGroup("acme", { billing: true }));
});

test("a workspace's settings are all under its settings' address, and its people never are", () => {
  const groups = workspaceSettingsGroups("acme", { billing: true });
  const hrefs = groups.flatMap((g) => g.sections.flatMap((s) => (s.href ? [s.href] : [])));
  assert.deepEqual(hrefs, [
    "/acme/settings/profile",
    "/acme/settings/ai",
    "/acme/settings/billing",
    "/acme/settings/roles",
    "/acme/settings/messaging",
    "/acme/settings/webhooks",
    "/acme/settings/integrations",
    "/acme/settings/payments",
    "/acme/settings/invoicing",
    "/acme/settings/security",
    "/acme/settings/domains",
    "/acme/settings/directory-sync",
    "/acme/settings/installations",
    "/acme/settings/installed-apps",
    "/acme/settings/access-tokens",
    "/acme/settings/token-lifetime",
    "/acme/settings/agents",
    "/acme/settings/security-log",
    "/acme/settings/export",
    "/acme/settings/apps",
  ]);
  const labels = groups.flatMap((g) => g.sections.map((s) => s.label));
  for (const people of ["Members", "Invitations", "Teams"]) {
    assert.ok(!labels.includes(people), `${people} is a workspace page, not a setting`);
  }
});

test("your settings are grouped, in order, as an account's settings are", () => {
  assert.deepEqual(shape(personalSettingsGroups), [
    ["", ["Profile", "Account", "Appearance", "Notifications"]],
    ["Access", ["Emails", "Password and authentication", "Sessions", "Workspaces"]],
    ["Integrations", ["Connected accounts", "Applications"]],
    ["Archives", ["Security log"]],
    ["Developer settings", ["Personal access tokens"]],
  ]);
  for (const s of personalSettingsGroups.flatMap((g) => g.sections)) {
    assert.ok(s.href === undefined || s.href.startsWith("/settings/"), `${s.label} is yours, under /settings`);
  }
});

test("where the install runs a single workspace, your settings list no Workspaces, and are otherwise the same", () => {
  assert.equal(personalSettings({ single: false }), personalSettingsGroups);
  assert.deepEqual(shape(personalSettings({ single: true })), [
    ["", ["Profile", "Account", "Appearance", "Notifications"]],
    ["Access", ["Emails", "Password and authentication", "Sessions"]],
    ["Integrations", ["Connected accounts", "Applications"]],
    ["Archives", ["Security log"]],
    ["Developer settings", ["Personal access tokens"]],
  ]);
});

test("a page under a setting, however deep, is that setting's in the sidebar", () => {
  const groups = workspaceSettingsGroups("acme", { billing: true });
  const current = (path: string) => currentSection(groups, "/acme/settings", path)?.label;
  assert.equal(current("/acme/settings/profile"), "General");
  assert.equal(current("/acme/settings/ai"), "AI");
  assert.equal(current("/acme/settings/domains"), "Verified domains");
  assert.equal(current("/acme/settings/installations"), "Authorized apps");
  assert.equal(current("/acme/settings/installed-apps"), "Installed apps");
  assert.equal(current("/acme/settings/access-tokens/new"), "Access tokens");
  assert.equal(current("/acme/settings/access-tokens/019b0a4e"), "Access tokens");
  assert.equal(current("/acme/settings/token-lifetime"), "Token lifetime");
  assert.equal(current("/acme/settings/directory-sync"), "Directory sync");
  assert.equal(current("/acme/settings/agents"), "Agents and MCP");
  // A registered app and registering one are Developer settings' Apps.
  assert.equal(current("/acme/settings/apps/new"), "Registered apps");
  assert.equal(current("/acme/settings/apps/019b0a4e"), "Registered apps");
  // A list's new and its items, and an item's own pages, are the list's.
  assert.equal(current("/acme/settings/webhooks/new"), "Webhooks");
  assert.equal(current("/acme/settings/webhooks/019b0a4e"), "Webhooks");
  // Whole segments only: Security log isn't Authentication security's (security).
  assert.equal(current("/acme/settings/security-log"), "Security log");
  assert.equal(current("/acme/settings/security-log/export"), "Security log");
  // The workspace's archives, and a ready one's download, are Import and export's.
  assert.equal(current("/acme/settings/export"), "Import and export");
  assert.equal(current("/acme/settings/export/export_01kc54x3swfmn9p7jcbnq7z2mv/download"), "Import and export");
  assert.equal(current("/acme/settings/security"), "Authentication security");
  assert.equal(current("/acme/settings"), undefined);
  const yours = (path: string) => currentSection(personalSettingsGroups, "/settings", path)?.label;
  assert.equal(yours("/settings/tokens/new"), "Personal access tokens");
  assert.equal(yours("/settings/tokens/019b0a4e"), "Personal access tokens");
  assert.equal(yours("/settings/applications/019b0a4e"), "Applications");
  assert.equal(yours("/settings/sessions/019b0a4e"), "Sessions");
});

test("settings' own addresses land on their first page", () => {
  assert.equal(settingsLanding("/settings"), SETTINGS_HOME);
  assert.equal(SETTINGS_HOME, "/settings/profile");
  assert.equal(settingsLanding("/acme/settings"), workspaceSettingsHome("acme"));
  assert.equal(workspaceSettingsHome("acme"), "/acme/settings/profile");
  for (const path of ["/settings/profile", "/acme/settings/billing", "/acme", "/", "/acme/settingsx"]) {
    assert.equal(settingsLanding(path), null, path);
  }
});

// Every listed page is a page: the sidebar never links to an address that isn't one.
test("every listed setting is a page in the app", () => {
  const app = join(import.meta.dirname, "..", "app");
  const page = (href: string) => {
    const [, first, ...rest] = href.split("/");
    const dir = first === "settings" ? join(app, "(account)", "settings", ...rest) : join(app, "[workspace]", ...rest);
    return join(dir, "page.tsx");
  };
  const hrefs = [...workspaceSettingsGroups("acme", { billing: true }), ...personalSettingsGroups].flatMap((g) =>
    g.sections.flatMap((s) => (s.href ? [s.href] : [])),
  );
  for (const href of hrefs) {
    assert.ok(existsSync(page(href)), `${href} has no page`);
  }
});

// Each settings page's audience (who) is what the page itself decides: owners and admins where it tells anyone else who
// to ask by their permissions, owners where it tells everyone but owners, everyone where it tells no one. Read from the
// pages' source, so the command palette never offers a page that only says who to ask. A page that shows everyone
// something before it tells them who to ask is for everyone: those are named, with what they show.
const forEveryoneFirst: Record<string, string> = {
  "Agents and MCP": "the MCP server's address, and how to connect a client to it",
  Messaging: "its sending settings, senders and templates, which owners and admins change",
};

test("each workspace settings page's audience is the one its page decides", () => {
  const app = join(import.meta.dirname, "..", "app", "[workspace]", "settings");
  const gates = {
    managers: /can\(role, "(manageMembers|seeDomains|manageAccessTokens|managePayments)"\)|ForAppManagers/,
    owners: /if \(role !== "owner"\)/,
  };
  for (const s of workspaceSettingsGroups("acme", { billing: true }).flatMap((g) => g.sections)) {
    if (!s.href || s.label === "Billing and plans") continue;
    if (s.label in forEveryoneFirst) {
      assert.equal(s.who, undefined, `${s.label} shows everyone ${forEveryoneFirst[s.label]}`);
      continue;
    }
    const page = readFileSync(join(app, s.href.replace("/acme/settings/", ""), "page.tsx"), "utf8");
    const who = s.who ?? "everyone";
    for (const [audience, gate] of Object.entries(gates)) {
      assert.equal(gate.test(page), who === audience, `${s.label} (${s.href}) is for ${who}`);
    }
  }
});
