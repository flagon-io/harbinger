import {
  BlocksIcon,
  CalendarClockIcon,
  CalendarRangeIcon,
  ClipboardListIcon,
  LayoutDashboardIcon,
  type LucideIcon,
  MailPlusIcon,
  PackageIcon,
  SettingsIcon,
  UsersIcon,
  UsersRoundIcon,
} from "lucide-react";

import { type NavGroup, type NavItem, workspacePages } from "@/lib/nav";

// What every workspace's sidebar lists with no app installed: the core's, which every business has, in the
// platform's own words: the workspace's own page and the way to add apps (the marketplace), then its operations (what
// it does and sells, in its catalog, and when, on its schedule), then its people. An installed app adds a group of its own, in its words, before
// it does and sells, in its catalog), then its people. An installed app adds a group of its own, in its words, before
// its people. An entry with somewhere to go links there; one without isn't built yet, and is listed with Soon. Only what members work with is here: what configures the workspace
// (its billing, security, apps, webhooks and log) is in its settings (lib/settings-nav.ts), the way in below these.
// Every entry is the workspace's own, under its address: never a person's own settings, which aren't one workspace's
// (lib/nav's NavDestination has no way to say one), nor the docs, which the sidebar's resources link to.
export const workspaceGroups: readonly NavGroup<LucideIcon>[] = [
  {
    id: "workspace",
    entries: [
      { id: "overview", label: "Overview", icon: LayoutDashboardIcon, to: { path: "" } },
      { id: "add-apps", label: "Add apps", icon: BlocksIcon, to: { path: "apps" } },
    ],
  },
  // What the business does and sells: its catalog of services and products, each with its price, and its schedule:
  // who and what it books, and when.
  {
    id: "operations",
    label: "Operations",
    entries: [
      { id: "catalog", label: "Catalog", icon: PackageIcon, to: { path: "catalog" } },
      { id: "schedule", label: "Schedule", icon: CalendarClockIcon, to: { path: "schedule" } },
    ],
  },
  // The Field service app's own, listed where it's installed: its jobs, the work done for customers at their places,
  // and its dispatch board, the technicians' day to put the jobs on.
  {
    id: "field-service",
    label: "Field service",
    app: "field-service",
    entries: [
      { id: "jobs", label: "Jobs", icon: ClipboardListIcon, to: { path: "jobs" } },
      { id: "dispatch", label: "Dispatch", icon: CalendarRangeIcon, to: { path: "dispatch" } },
    ],
  // What the business does and sells: its catalog of services and products, each with its price.
  {
    id: "operations",
    label: "Operations",
    entries: [{ id: "catalog", label: "Catalog", icon: PackageIcon, to: { path: "catalog" } }],
  },
  // Who's in the workspace: its members and how they join, then teams of them.
  {
    id: "people",
    label: "People",
    entries: [
      { id: "members", label: "Members", icon: UsersIcon, to: { path: "members" } },
      {
        id: "invitations",
        label: "Invitations",
        icon: MailPlusIcon,
        to: { path: "members/invitations" },
        who: "managers",
      },
      { id: "teams", label: "Teams", icon: UsersRoundIcon, to: { path: "teams" } },
    ],
  },
];

// The workspace's pages under its own address: what the header's breadcrumb names, and what can be the page you're on.
export const workspaceNav: readonly NavItem<LucideIcon>[] = workspacePages(workspaceGroups);

// The way into the workspace's settings, below its pages: everything under path is the settings, where the sidebar
// lists their pages instead; the link lands on their first page, home (lib/settings-nav.ts's workspaceSettingsHome).
export const settingsNav: NavItem<LucideIcon> & { home: string } = {
  id: "settings",
  label: "Settings",
  path: "settings",
  home: "settings/profile",
  icon: SettingsIcon,
};
