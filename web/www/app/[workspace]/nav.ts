import {
  AppWindowIcon,
  BotIcon,
  BracesIcon,
  FolderSyncIcon,
  HistoryIcon,
  KeyRoundIcon,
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
// apps.md say what each will be).
export const workspaceGroups: readonly NavGroup<LucideIcon>[] = [
  {
    id: "workspace",
    entries: [{ id: "overview", label: "Overview", icon: LayoutDashboardIcon, to: { path: "" } }],
  },
  // Who's in the workspace: its members and how they join, then teams of them (later).
  {
    id: "people",
    label: "People",
    entries: [
      { id: "members", label: "Members", icon: UsersIcon, to: { path: "settings/members" } },
      { id: "invitations", label: "Invitations", icon: MailPlusIcon, to: { path: "settings/invitations" } },
      { id: "teams", label: "Teams", icon: UsersRoundIcon },
    ],
  },
  // What else reaches it, and how you build on it: apps members have let in, AI agents over MCP, the events it sends,
  // your tokens for its API, and the API's reference in the docs.
  {
    id: "build",
    label: "Apps and API",
    entries: [
      { id: "apps", label: "Apps", icon: AppWindowIcon },
      { id: "agents", label: "Agents and MCP", icon: BotIcon },
      { id: "webhooks", label: "Webhooks", icon: WebhookIcon },
      { id: "tokens", label: "Personal access tokens", icon: KeyRoundIcon, to: { app: "/settings/tokens" } },
      { id: "api", label: "API reference", icon: BracesIcon, to: { docs: "/api/reference" } },
    ],
  },
  // Who did what in it, and who may sign in to it: free on every plan.
  {
    id: "security",
    label: "Security",
    entries: [
      { id: "security-log", label: "Security log", icon: HistoryIcon },
      { id: "sso", label: "Single sign-on", icon: ShieldCheckIcon },
      { id: "directory-sync", label: "Directory sync", icon: FolderSyncIcon },
    ],
  },
];

// The workspace's pages under its own address: what the header's breadcrumb names, and what can be the page you're on.
export const workspaceNav: readonly NavItem<LucideIcon>[] = workspacePages(workspaceGroups);

// The way into the workspace's settings, below its pages: settings have a sidebar of their own (settings/layout.tsx).
export const settingsNav: NavItem<LucideIcon> = {
  id: "settings",
  label: "Settings",
  path: "settings",
  icon: SettingsIcon,
};
