// What the two settings' sidebars list, and where each page is: a workspace's (/<slug>/settings/...) and a person's
// own (/settings/...). Grouped and named as people already know an organization's settings and an account's to be:
// the thing itself first, then who can reach it, what it's wired to, how it's secured, what else has access, its
// records, and what developers build on it. Each page's address says where it sits: a list, its new, one of its items
// and that item's own pages are all under the list's, so the page you're on is the list's in the sidebar, however deep.
// Kept free of Next.js and React, and of the icons, which are named here and drawn by the sidebars, so node --test
// runs it as it is.

import type { SectionGroup } from "./sections.ts";
import { forWorkspaceMode } from "./workspace-mode.ts";

/** An icon a settings page is drawn with, by name: each sidebar maps the names to its own components. */
export type SettingsIcon =
  | "general"
  | "ai"
  | "billing"
  | "webhooks"
  | "messaging"
  | "authentication"
  | "domains"
  | "directory"
  | "apps"
  | "installed-apps"
  | "agents"
  | "tokens"
  | "token-lifetime"
  | "roles"
  | "log"
  | "export"
  | "developer-apps"
  | "profile"
  | "account"
  | "appearance"
  | "notifications"
  | "emails"
  | "password"
  | "sessions"
  | "workspaces"
  | "applications"
  | "integrations"
  | "payments"
  | "invoicing"
  | "connected-accounts";

/** Where a workspace's settings land: their first page, General. /<slug>/settings itself goes there. */
export function workspaceSettingsHome(slug: string): string {
  return `/${slug}/settings/profile`;
}

/** Where your settings land: their first page, Profile. /settings itself goes there. */
export const SETTINGS_HOME = "/settings/profile";

/**
 * Who may do what in the workspace, and what it pays: its roles, and its plan and its card. Billing and plans is listed
 * only where the install bills its workspaces, which only the API knows, so the sidebar streams the group in.
 */
export function accessGroup(slug: string, { billing }: { billing: boolean }): SectionGroup<SettingsIcon> {
  return {
    title: "Access",
    sections: [
      ...(billing ? [{ label: "Billing and plans", icon: "billing" as const, href: `/${slug}/settings/billing` }] : []),
      { label: "Roles", icon: "roles", href: `/${slug}/settings/roles` },
    ],
  };
}

/**
 * A workspace's settings, as groups, at its address. Only what configures the workspace: its people and teams are its
 * own pages, in its sidebar. A page gets its href when it exists; until then it's listed with Soon. billing says
 * whether the install bills, and so whether Access lists Billing and plans.
 */
export function workspaceSettingsGroups(slug: string, { billing }: { billing: boolean }): SectionGroup<SettingsIcon>[] {
  const base = `/${slug}/settings`;
  return [
    {
      sections: [
        { label: "General", icon: "general", href: `${base}/profile` },
        { label: "AI", icon: "ai", href: `${base}/ai` },
      ],
    },
    accessGroup(slug, { billing }),
    // What it says to its own contacts: the email and texts it sends them, who they're from, and their templates.
    {
      title: "Communication",
      sections: [{ label: "Messaging", icon: "messaging", href: `${base}/messaging` }],
    },
    // What the workspace tells other systems when something happens in it.
    {
      title: "Automation",
      sections: [{ label: "Webhooks", icon: "webhooks", href: `${base}/webhooks`, who: "managers" }],
    },
    // The other systems the workspace itself uses, connected: the contacts it imports. Members link their own
    // accounts (their calendars) in their settings, under Connected accounts.
    {
      title: "Integrations",
      sections: [{ label: "Integrations", icon: "integrations", href: `${base}/integrations` }],
    },
    // How it bills and is paid: the payment provider its customers pay through, and its invoices' terms and tax.
    {
      title: "Payments",
      sections: [
        { label: "Payment provider", icon: "payments", href: `${base}/payments`, who: "managers" },
        { label: "Invoicing", icon: "invoicing", href: `${base}/invoicing` },
      ],
    },
    // How its members sign in, the domains it has proven it owns, and its people kept in step with a directory.
    {
      title: "Security",
      sections: [
        { label: "Authentication security", icon: "authentication", href: `${base}/security`, who: "managers" },
        { label: "Verified domains", icon: "domains", href: `${base}/domains`, who: "managers" },
        { label: "Directory sync", icon: "directory", href: `${base}/directory-sync`, who: "managers" },
      ],
    },
    // What else reaches it: apps members have let in, apps installed on it, its own access tokens and how long any
    // token may be made to reach it, and the AI agents members connect through the MCP server.
    {
      title: "Third-party access",
      sections: [
        { label: "Authorized apps", icon: "apps", href: `${base}/installations`, who: "managers" },
        { label: "Installed apps", icon: "installed-apps", href: `${base}/installed-apps` },
        { label: "Access tokens", icon: "tokens", href: `${base}/access-tokens`, who: "managers" },
        { label: "Token lifetime", icon: "token-lifetime", href: `${base}/token-lifetime` },
        { label: "Agents and MCP", icon: "agents", href: `${base}/agents` },
      ],
    },
    // Its records: who did what in it, and everything it holds, to take out as an archive or bring one in.
    {
      title: "Archive",
      sections: [
        { label: "Security log", icon: "log", href: `${base}/security-log`, who: "owners" },
        { label: "Import and export", icon: "export", href: `${base}/export`, who: "owners" },
      ],
    },
    // What it builds on the platform: the apps it registers for others to use.
    {
      title: "Developer settings",
      sections: [{ label: "Registered apps", icon: "developer-apps", href: `${base}/apps`, who: "managers" }],
    },
  ];
}

/**
 * Your settings, as groups: you first, then who and what can reach your account, what's connected to it, your
 * records, and what you build. They're yours, across every workspace, never one workspace's.
 */
export const personalSettingsGroups: readonly SectionGroup<SettingsIcon>[] = [
  {
    sections: [
      { label: "Profile", icon: "profile", href: "/settings/profile" },
      { label: "Account", icon: "account", href: "/settings/account" },
      { label: "Appearance", icon: "appearance", href: "/settings/appearance" },
      { label: "Notifications", icon: "notifications", href: "/settings/notifications" },
    ],
  },
  {
    title: "Access",
    sections: [
      { label: "Emails", icon: "emails", href: "/settings/emails" },
      { label: "Password and authentication", icon: "password", href: "/settings/security" },
      { label: "Sessions", icon: "sessions", href: "/settings/sessions" },
      { label: "Workspaces", icon: "workspaces", href: "/settings/workspaces" },
    ],
  },
  {
    title: "Integrations",
    sections: [
      { label: "Connected accounts", icon: "connected-accounts", href: "/settings/connected-accounts" },
      { label: "Applications", icon: "applications", href: "/settings/applications" },
    ],
  },
  { title: "Archives", sections: [{ label: "Security log", icon: "log", href: "/settings/security-log" }] },
  {
    title: "Developer settings",
    sections: [{ label: "Personal access tokens", icon: "tokens", href: "/settings/tokens" }],
  },
];

/**
 * Your settings as the install shows them: where it runs a single workspace, without Workspaces, which is about every
 * workspace you're in.
 */
export function personalSettings({ single }: { single: boolean }): readonly SectionGroup<SettingsIcon>[] {
  if (!single) {
    return personalSettingsGroups;
  }
  return personalSettingsGroups.map((g) => ({ ...g, sections: forWorkspaceMode(g.sections, true) }));
}

/**
 * Where an area's root goes, or null: /settings to your Profile, /<slug>/settings to the workspace's General, as an
 * area's address lands on its first page. The query goes with it.
 */
export function settingsLanding(pathname: string): string | null {
  if (pathname === "/settings") {
    return SETTINGS_HOME;
  }
  const match = /^\/([^/]+)\/settings$/.exec(pathname);
  return match ? workspaceSettingsHome(match[1]) : null;
}
