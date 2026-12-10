import {
  BlocksIcon,
  Building2Icon,
  ContactRoundIcon,
  HandshakeIcon,
  KanbanIcon,
  LayoutDashboardIcon,
  type LucideIcon,
  MailPlusIcon,
  SettingsIcon,
  UsersIcon,
  UsersRoundIcon,
} from "lucide-react";

import { type NavGroup, type NavItem, workspacePages } from "@/lib/nav";
import { SALES_APP } from "@/lib/sales-app";

// What every workspace's sidebar lists: the core's, which every business has, in the platform's own words: the
// workspace's own page and the way to add apps (the marketplace), then its people. Apps add groups of their own, in
// their words, between the two: the foundation apps every workspace has (Contacts and Customers, as Relationships),
// then Sales (its pipeline's board, and its deals), where the workspace has installed it (groupApps). An entry with
// somewhere to go links there; one without isn't built yet, and is listed with Soon. Only what members work with is
// here: what configures the workspace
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
  // Everyone the business deals with: the people and organizations it talks to, and the customers it bills.
  {
    id: "relationships",
    label: "Relationships",
    entries: [
      { id: "contacts", label: "Contacts", icon: ContactRoundIcon, to: { path: "contacts" } },
      { id: "customers", label: "Customers", icon: Building2Icon, to: { path: "customers" } },
    ],
  },
  // Selling: the pipeline's board, where deals move from stage to stage, and every deal in a list.
  {
    id: "sales",
    label: "Sales",
    entries: [
      { id: "pipeline", label: "Pipeline", icon: KanbanIcon, to: { path: "sales" } },
      { id: "deals", label: "Deals", icon: HandshakeIcon, to: { path: "sales/deals" } },
    ],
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
];

// The groups that are an app a workspace installs, by the app's slug: listed only where the workspace has it. The
// foundation apps' groups (Relationships) are every workspace's, so aren't here.
export const groupApps: Readonly<Record<string, string>> = { sales: SALES_APP };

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
