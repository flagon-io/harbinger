import {
  AppWindowIcon,
  BotIcon,
  FolderSyncIcon,
  GlobeIcon,
  HistoryIcon,
  LayoutDashboardIcon,
  type LucideIcon,
  MailPlusIcon,
  SettingsIcon,
  ShieldCheckIcon,
  UsersIcon,
  UsersRoundIcon,
  WebhookIcon,
} from "lucide-react";

import { type NavGroup, type NavItem, workspacePages } from "@/lib/nav";

// What every workspace's sidebar lists with no module installed: the core's, which every business has, in the
// platform's own words. A module adds a group of its own, in its words, between the workspace's page and its people;
// until one does, that group says so (ModulesEmpty). An entry with somewhere to go links there; one without isn't built
// yet, and is listed with Soon so the whole shape is plain before its pages (docs/engineering/workspaces.md and
// apps.md say what each will be). Every entry is the workspace's own, under its address: never a person's own settings,
// which aren't one workspace's (lib/nav's NavDestination has no way to say one), nor the docs, which the sidebar's
// resources link to.
export const workspaceGroups: readonly NavGroup<LucideIcon>[] = [
  {
    id: "workspace",
    entries: [{ id: "overview", label: "Overview", icon: LayoutDashboardIcon, to: { path: "" } }],
  },
  // Who's in the workspace: its members and how they join, then teams of them.
  {
    id: "people",
    label: "People",
    entries: [
      { id: "members", label: "Members", icon: UsersIcon, to: { path: "members" } },
      { id: "invitations", label: "Invitations", icon: MailPlusIcon, to: { path: "members/invitations" } },
      { id: "teams", label: "Teams", icon: UsersRoundIcon, to: { path: "teams" } },
    ],
  },
  // What else reaches it, and how you build on it: apps members have let in, AI agents over MCP, and the events it
  // sends.
  {
    id: "build",
    label: "Apps and API",
    entries: [
      { id: "apps", label: "Apps", icon: AppWindowIcon, to: { path: "apps" } },
      { id: "agents", label: "Agents and MCP", icon: BotIcon },
      { id: "webhooks", label: "Webhooks", icon: WebhookIcon, to: { path: "webhooks" } },
    ],
  },
  // Who did what in it, and who may sign in to it: the domains it has proven it owns, and single sign-on for addresses
  // at them. Free on every plan.
  {
    id: "security",
    label: "Security",
    entries: [
      { id: "security-log", label: "Security log", icon: HistoryIcon, to: { path: "security-log" } },
      { id: "domains", label: "Verified domains", icon: GlobeIcon, to: { path: "domains" } },
      { id: "sso", label: "Single sign-on", icon: ShieldCheckIcon, to: { path: "sso" } },
      { id: "directory-sync", label: "Directory sync", icon: FolderSyncIcon },
    ],
  },
];

// The workspace's pages under its own address: what the header's breadcrumb names, and what can be the page you're on.
export const workspaceNav: readonly NavItem<LucideIcon>[] = workspacePages(workspaceGroups);

// The way into the workspace's settings, below its pages: there, the sidebar lists the settings' pages instead.
export const settingsNav: NavItem<LucideIcon> = {
  id: "settings",
  label: "Settings",
  path: "settings",
  icon: SettingsIcon,
};
